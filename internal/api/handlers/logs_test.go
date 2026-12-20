package handlers

import (
	"bufio"
	"fmt"
	"net"
	"path/filepath"
	"testing"
)

func TestParseJournalEntry(t *testing.T) {
	tests := []struct {
		name     string
		line     string
		wantPrio string
		wantMsg  string
		wantOK   bool
	}{
		{
			name:     "priority wins over keywords",
			line:     `{"__REALTIME_TIMESTAMP":"1700000000000000","PRIORITY":"6","MESSAGE":"retrying after transient failure (recovered)"}`,
			wantPrio: "info",
			wantMsg:  "retrying after transient failure (recovered)",
			wantOK:   true,
		},
		{
			name:     "err priority without keywords",
			line:     `{"__REALTIME_TIMESTAMP":"1700000000000000","PRIORITY":"3","MESSAGE":"gadget disconnected"}`,
			wantPrio: "error",
			wantMsg:  "gadget disconnected",
			wantOK:   true,
		},
		{
			name:     "warn",
			line:     `{"__REALTIME_TIMESTAMP":"1700000000000000","PRIORITY":"4","MESSAGE":"low space"}`,
			wantPrio: "warn",
			wantMsg:  "low space",
			wantOK:   true,
		},
		{
			name:     "debug",
			line:     `{"__REALTIME_TIMESTAMP":"1700000000000000","PRIORITY":"7","MESSAGE":"tick"}`,
			wantPrio: "debug",
			wantMsg:  "tick",
			wantOK:   true,
		},
		{
			name:     "missing priority falls back to the logrus level token",
			line:     `{"__REALTIME_TIMESTAMP":"1700000000000000","MESSAGE":"time=\"2024-01-01T00:00:00Z\" level=error msg=\"mount failed\""}`,
			wantPrio: "error",
			wantMsg:  `time="2024-01-01T00:00:00Z" level=error msg="mount failed"`,
			wantOK:   true,
		},
		{
			// A word in the text is not a level: this used to land in the Error filter.
			name:     "keyword in an info message does not promote",
			line:     `{"__REALTIME_TIMESTAMP":"1700000000000000","PRIORITY":"6","MESSAGE":"time=\"2024-01-01T00:00:00Z\" level=info msg=\"cleanup finished, 0 failed\""}`,
			wantPrio: "info",
			wantMsg:  `time="2024-01-01T00:00:00Z" level=info msg="cleanup finished, 0 failed"`,
			wantOK:   true,
		},
		{
			// PRIORITY is uniform for argus's own output, so the level token is the
			// only thing that can surface an application error in the Error filter.
			name:     "level token promotes over a uniform journald priority",
			line:     `{"__REALTIME_TIMESTAMP":"1700000000000000","PRIORITY":"6","MESSAGE":"time=\"2024-01-01T00:00:00Z\" level=error msg=\"clip export failed\""}`,
			wantPrio: "error",
			wantMsg:  `time="2024-01-01T00:00:00Z" level=error msg="clip export failed"`,
			wantOK:   true,
		},
		{
			name:   "non-string MESSAGE is dropped",
			line:   `{"__REALTIME_TIMESTAMP":"1700000000000000","MESSAGE":[104,105]}`,
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseJournalEntry([]byte(tt.line))
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if got.Priority != tt.wantPrio {
				t.Errorf("priority = %q, want %q", got.Priority, tt.wantPrio)
			}
			if got.Message != tt.wantMsg {
				t.Errorf("message = %q, want %q", got.Message, tt.wantMsg)
			}
			if got.Timestamp == "" {
				t.Error("timestamp is empty")
			}
		})
	}
}

func TestParseJournalEntryBadTimestamp(t *testing.T) {
	got, ok := parseJournalEntry([]byte(`{"PRIORITY":"6","MESSAGE":"no timestamp"}`))
	if !ok {
		t.Fatal("entry was dropped")
	}
	if got.Timestamp != "" {
		t.Errorf("timestamp = %q, want empty", got.Timestamp)
	}
}

// fakeMemlogd answers each query like memlogd: dump writes the held entries and
// closes; follow writes one later entry and stays open.
func fakeMemlogd(t *testing.T, held []string, later string) {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "q.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	old := memlogdSocket
	memlogdSocket = sock
	t.Cleanup(func() { memlogdSocket = old })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			mode := make([]byte, 1)
			if _, err := c.Read(mode); err != nil {
				c.Close()
				continue
			}
			if mode[0] == memlogdFollow {
				fmt.Fprintln(c, later)
				continue // left open, as memlogd does
			}
			for _, e := range held {
				fmt.Fprintln(c, e)
			}
			c.Close()
		}
	}()
}

func TestMemlogdStream(t *testing.T) {
	entry := func(src, msg string) string {
		return fmt.Sprintf(`{"time":"2026-12-20T03:40:13Z","source":%q,"msg":%q}`, src, msg)
	}
	fakeMemlogd(t, []string{
		entry("argus", "one"),
		entry("smbd", "other service"),
		entry("argus", `time="x" level=error msg="two"`),
		entry("argus", "three"),
		entry("kmsg", "dwc2: gadget"),
	}, entry("argus", "live"))

	read := func(unit string, n int, follow bool, want int) []logLine {
		t.Helper()
		rc, err := memlogdStream(unit, n, follow)
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		parse := memlogdParser(unit)
		sc := bufio.NewScanner(rc)
		var got []logLine
		for len(got) < want && sc.Scan() {
			if l, ok := parse(sc.Bytes()); ok {
				got = append(got, l)
			}
		}
		return got
	}

	got := read("argus", 2, false, 3)
	if len(got) != 2 || got[0].Priority != "error" || got[1].Message != "three" {
		t.Fatalf("tail 2 = %+v", got)
	}
	if got := read("kernel", 10, false, 2); len(got) != 1 || got[0].Message != "dwc2: gadget" {
		t.Fatalf("kernel = %+v", got)
	}
	if got := read("argus", 1, true, 2); len(got) != 2 || got[0].Message != "three" || got[1].Message != "live" {
		t.Fatalf("follow = %+v", got)
	}
}
