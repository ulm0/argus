package handlers

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/logger"
	"github.com/ulm0/argus/internal/platform"
)

// unitNameRe matches valid systemd unit names (without the ".service" suffix
// this handler appends). Rejects spaces, control characters, and anything that
// could be parsed as a separate journalctl argument.
var unitNameRe = regexp.MustCompile(`^[a-zA-Z0-9_.@:-]{1,128}$`)

func validUnitName(s string) bool {
	return unitNameRe.MatchString(s)
}

// LogsHandler streams systemd journal entries for the argus service.
type LogsHandler struct {
	cfg *config.Config
}

func NewLogsHandler(cfg *config.Config) *LogsHandler {
	return &LogsHandler{cfg: cfg}
}

// logLine is the JSON shape of each SSE data payload.
type logLine struct {
	Timestamp string `json:"timestamp"`
	Priority  string `json:"priority"`
	Message   string `json:"message"`
}

// Stream handles GET /api/logs as a Server-Sent Events endpoint.
// Query params:
//   - n     (int, default 200): number of historical lines to send on connect
//   - unit  (string, default "argus"): systemd unit name to follow
//   - follow (bool, default true): keep the connection open and tail new entries
func (h *LogsHandler) Stream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	q := r.URL.Query()

	unit := q.Get("unit")
	if unit == "" {
		unit = "argus"
	}
	// Constrain to the systemd unit-name charset so a stray value can't turn into
	// extra journalctl arguments or anything other than a single unit selector.
	if !validUnitName(unit) {
		writeJSONError(w, http.StatusBadRequest, "invalid unit name")
		return
	}

	lines := 200
	if nStr := q.Get("n"); nStr != "" {
		if n, err := strconv.Atoi(nStr); err == nil && n > 0 && n <= 5000 {
			lines = n
		}
	}

	follow := true
	if f := q.Get("follow"); f == "false" || f == "0" {
		follow = false
	}

	var (
		stream io.Reader
		parse  func([]byte) (logLine, bool)
	)
	if platform.LinuxKit() {
		var rc io.ReadCloser
		var err error
		if unit == "kernel" {
			rc, err = kmsgStream(lines, follow)
			parse = kmsgParser(bootTime())
		} else {
			rc, err = memlogdStream(unit, lines, follow)
			parse = memlogdParser(unit)
		}
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "failed to read the log: "+err.Error())
			return
		}
		defer rc.Close()
		// Close the socket when the client disconnects so Scan unblocks.
		go func() {
			<-r.Context().Done()
			_ = rc.Close()
		}()
		stream = rc
	} else {
		name, args, p := journalSource(unit, lines, follow)
		cmd := exec.CommandContext(r.Context(), name, args...)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "failed to open journalctl: "+err.Error())
			return
		}
		if err := cmd.Start(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "failed to start journalctl: "+err.Error())
			return
		}
		defer func() { _ = cmd.Wait() }()

		// Kill the process when the client disconnects so the goroutine unblocks
		// from scanner.Scan() promptly rather than waiting for the next log line.
		go func() {
			<-r.Context().Done()
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
		}()
		stream, parse = stdout, p
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	scanner := bufio.NewScanner(stream)
	// A single journal entry (long stack trace, embedded blob) can exceed the
	// default 64 KiB limit; without a bigger bound Scan stops and the UI just
	// freezes with no indication why.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		if r.Context().Err() != nil {
			return
		}

		parsed, ok := parse(scanner.Bytes())
		if !ok {
			continue
		}
		data, err := json.Marshal(parsed)
		if err != nil {
			continue
		}
		fmt.Fprintf(w, "data: %s\n\n", data)
		flusher.Flush()
	}

	// A read error ends the stream while the connection stays open, which is
	// indistinguishable from an idle journal in the UI. Report it as a normal
	// log line so the user sees why the tail stopped.
	if err := scanner.Err(); err != nil && r.Context().Err() == nil {
		logger.L.WithError(err).Warn("logs: journal stream read failed")
		if data, mErr := json.Marshal(logLine{
			Timestamp: time.Now().Format("2006-01-02T15:04:05-0700"),
			Priority:  "error",
			Message:   "log stream ended: " + err.Error(),
		}); mErr == nil {
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		}
	}
}

// Units handles GET /api/logs/units: the logs there are on this system, for ?unit=.
func (h *LogsHandler) Units(w http.ResponseWriter, r *http.Request) {
	// on the image Argus runs the access point, Samba and Bluetooth as its children: what they say is in its own log
	units := []string{"argus", "dhcpcd", "sshd", "kernel"}
	if !platform.LinuxKit() {
		out, _ := exec.CommandContext(r.Context(), "systemctl", "list-unit-files", "--no-legend", "--type=service").Output()
		units = systemdUnits(string(out))
	}
	writeJSON(w, http.StatusOK, map[string]any{"units": units})
}

// systemdUnits picks the services that matter to Argus from what systemctl list-unit-files says.
func systemdUnits(list string) []string {
	there := map[string]bool{}
	for _, l := range strings.Split(list, "\n") {
		// ssh.service is sshd.service too on Debian: an alias has no log of its own
		if f := strings.Fields(l); len(f) >= 2 && f[1] != "masked" && f[1] != "alias" {
			there[strings.TrimSuffix(f[0], ".service")] = true
		}
	}
	units := []string{"argus"}
	for _, u := range []string{"NetworkManager", "hostapd", "smbd", "ssh", "sshd"} {
		if there[u] {
			units = append(units, u)
		}
	}
	return append(units, "kernel")
}

// journalSource follows systemd's journal (Raspberry Pi OS).
func journalSource(unit string, lines int, follow bool) (string, []string, func([]byte) (logLine, bool)) {
	// "kernel" is not a unit: kernel messages (USB gadget, filesystem errors)
	// only come out of the journal via -k.
	selector := []string{"-u", unit + ".service"}
	if unit == "kernel" {
		selector = []string{"-k"}
	}
	args := append(selector,
		"--output=json",
		"--no-pager",
		fmt.Sprintf("-n%d", lines),
	)
	if follow {
		args = append(args, "-f")
	}
	return "journalctl", args, parseJournalEntry
}

// memlogdSocket is where LinuxKit's memlogd answers log queries; the image
// mounts it into Argus's container.
var memlogdSocket = "/var/run/memlogdq.sock"

// memlogd query modes, from linuxkit/pkg/memlogd.
const (
	memlogdDump   byte = 0
	memlogdFollow byte = 1
)

func memlogdQuery(mode byte) (net.Conn, error) {
	c, err := net.Dial("unix", memlogdSocket)
	if err != nil {
		return nil, err
	}
	if _, err := c.Write([]byte{mode}); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// memlogdStream returns the last lines entries memlogd holds for a service, one
// JSON object per line, then, with follow, the entries that arrive after. The
// follow query opens first so nothing logged during the dump is lost.
func memlogdStream(unit string, lines int, follow bool) (io.ReadCloser, error) {
	var live net.Conn
	if follow {
		c, err := memlogdQuery(memlogdFollow)
		if err != nil {
			return nil, err
		}
		live = c
	}
	dump, err := memlogdQuery(memlogdDump)
	if err != nil {
		if live != nil {
			live.Close()
		}
		return nil, err
	}
	defer dump.Close()

	parse := memlogdParser(unit)
	var tail [][]byte
	sc := bufio.NewScanner(dump)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		if _, ok := parse(sc.Bytes()); !ok {
			continue
		}
		tail = append(tail, append([]byte(nil), sc.Bytes()...))
		if len(tail) > lines {
			tail = tail[1:]
		}
	}
	var backlog bytes.Buffer
	for _, l := range tail {
		backlog.Write(l)
		backlog.WriteByte('\n')
	}
	if live == nil {
		return io.NopCloser(&backlog), nil
	}
	return struct {
		io.Reader
		io.Closer
	}{io.MultiReader(&backlog, live), live}, nil
}

// memlogdParser keeps the entries of one service. memlogd names what it writes to stderr after the service, and what it
// writes to stdout (all of Argus's own log) with .out after that.
func memlogdParser(unit string) func([]byte) (logLine, bool) {
	return func(b []byte) (logLine, bool) {
		var e struct {
			Time   time.Time `json:"time"`
			Source string    `json:"source"`
			Msg    string    `json:"msg"`
		}
		if err := json.Unmarshal(b, &e); err != nil || strings.TrimSuffix(e.Source, ".out") != unit {
			return logLine{}, false
		}
		return logLine{
			Timestamp: e.Time.Format("2006-01-02T15:04:05-0700"),
			Priority:  detectPriority(e.Msg),
			Message:   e.Msg,
		}, true
	}
}

// journalEntry is the subset of journalctl --output=json we care about. Fields
// journald recorded as non-UTF-8 come back as byte arrays rather than strings;
// those entries fail to decode and are dropped.
type journalEntry struct {
	Timestamp string `json:"__REALTIME_TIMESTAMP"`
	Priority  string `json:"PRIORITY"`
	Message   string `json:"MESSAGE"`
}

// parseJournalEntry converts one journalctl JSON entry into the SSE payload.
// Reports false for entries that cannot be decoded.
func parseJournalEntry(b []byte) (logLine, bool) {
	var e journalEntry
	if err := json.Unmarshal(b, &e); err != nil {
		return logLine{}, false
	}

	ts := ""
	if us, err := strconv.ParseInt(e.Timestamp, 10, 64); err == nil {
		ts = time.UnixMicro(us).Format("2006-01-02T15:04:05-0700")
	}

	prio := priorityName(e.Priority)
	if prio == "" {
		prio = detectPriority(e.Message)
	} else if d := detectPriority(e.Message); d != "info" && prioSeverity[d] > prioSeverity[prio] {
		// Argus logs every level at the same journal PRIORITY and encodes the real
		// level in the message text, so PRIORITY alone hides application errors
		// from the Error/Warn filter. "info" is detectPriority's fallback rather
		// than a match, so it must not promote genuine debug lines.
		prio = d
	}

	return logLine{
		Timestamp: ts,
		Priority:  prio,
		Message:   e.Message,
	}, true
}

// priorityName maps a syslog severity onto the four levels the UI filters on.
// Returns "" when the field is missing or unparsable.
func priorityName(p string) string {
	n, err := strconv.Atoi(p)
	if err != nil {
		return ""
	}
	switch {
	case n <= 3:
		return "error"
	case n == 4:
		return "warn"
	case n <= 6:
		return "info"
	default:
		return "debug"
	}
}

// prioSeverity ranks the four UI levels so the more severe of the journald
// PRIORITY and the message-text heuristic can win.
var prioSeverity = map[string]int{"debug": 0, "info": 1, "warn": 2, "error": 3}

// detectPriority reads the level argus encodes in the message text. Its logrus
// TextFormatter emits `time="..." level=error msg="..."`, so the level is a
// real token, not a word to hunt for: scanning the whole message promoted any
// info line that happened to contain "failed" or "error" (a filename,
// "cleanup finished, 0 failed") into the Error filter people open to triage.
// Returns "info" when no level token is present, which is also the value that
// must not promote — see parseJournalEntry.
func detectPriority(msg string) string {
	const tok = "level="
	i := strings.Index(msg, tok)
	if i < 0 || (i > 0 && msg[i-1] != ' ') {
		return "info"
	}
	val := msg[i+len(tok):]
	if j := strings.IndexByte(val, ' '); j >= 0 {
		val = val[:j]
	}
	switch strings.ToLower(val) {
	case "error", "fatal", "panic":
		return "error"
	case "warn", "warning":
		return "warn"
	case "debug", "trace":
		return "debug"
	default:
		return "info"
	}
}
