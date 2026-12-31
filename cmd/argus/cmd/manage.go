package cmd

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/ulm0/argus/internal/api/handlers"
	"github.com/ulm0/argus/internal/auth"
	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/platform"
)

// The commands that manage a running Argus from a terminal, over SSH for example. They use its own API, so they do what
// the web UI does, on both systems. Whoever can read config.yaml may use them: it holds the key that signs the logins.

// settingsPath is the running Argus's config.yaml. With sudo it is still the one of the user who ran it.
func settingsPath() string {
	if os.Getenv("ARGUS_CONFIG") == "" {
		if path := filepath.Join(setupDefaultDir(), "config.yaml"); exists(path) {
			return path
		}
	}
	return resolveCfgPath("", nil)
}

type localAPI struct {
	base, cookie string
}

func newLocalAPI() (*localAPI, error) {
	path := settingsPath()
	cfg, err := config.Parse(path)
	if errors.Is(err, os.ErrPermission) {
		return nil, fmt.Errorf("%w: use sudo", err)
	} else if err != nil {
		return nil, err
	}
	port, user := cfg.Network.WebPort, cfg.Web.AuthUsername
	if port == 0 {
		port = 80
	}
	if user == "" {
		user = config.DefaultAuthUsername
	}
	return &localAPI{base: fmt.Sprintf("http://127.0.0.1:%d", port), cookie: auth.SignSession(cfg.Web.SecretKey, user, time.Now())}, nil
}

func (a *localAPI) open(method, path string, body any) (*http.Response, error) {
	var b bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&b).Encode(body); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequest(method, a.base+path, &b)
	if err != nil {
		return nil, err
	}
	req.AddCookie(&http.Cookie{Name: handlers.SessionCookie, Value: a.cookie})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Argus does not answer, is it running? %w", err)
	}
	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&e)
		if resp.StatusCode == http.StatusUnauthorized {
			return nil, errors.New("Argus did not accept the login: open the web UI once and choose a password")
		}
		return nil, fmt.Errorf("%s (HTTP %d)", e.Error, resp.StatusCode)
	}
	return resp, nil
}

func (a *localAPI) call(method, path string, body, into any) error {
	resp, err := a.open(method, path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if into == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(into)
}

type installStatus struct {
	Current         string `json:"current"`
	Latest          string `json:"latest"`
	UpdateAvailable bool   `json:"update_available"`
	Install         struct {
		Phase string `json:"phase"`
		Done  int64  `json:"done"`
		Total int64  `json:"total"`
		Error string `json:"error"`
	} `json:"install"`
}

// ManageCmds are status, logs, mode, config and restart.
func ManageCmds() []*cobra.Command {
	return []*cobra.Command{statusCmd(), logsCmd(), modeCmd(), configCmd(), restartCmd(), welcomeCmd()}
}

func statusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show how Argus is doing",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			return printStatus(os.Stdout)
		},
	}
}

func printStatus(w io.Writer) error {
	a, err := newLocalAPI()
	if err != nil {
		return err
	}
	var st struct {
		Mode     string `json:"mode"`
		Hostname string `json:"hostname"`
	}
	if err := a.call("GET", "/api/status", nil, &st); err != nil {
		return err
	}
	t := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	line := func(name, value string) { fmt.Fprintf(t, "  %s\t%s\n", name, value) }

	// each of these is a detail: one that does not answer is left out
	var up installStatus
	if a.call("GET", "/api/update/status", nil, &up) == nil {
		v := up.Current
		if up.UpdateAvailable {
			v += " (" + up.Latest + " is out: argus upgrade)"
		}
		line("Version", v)
	}
	mode := map[string]string{"present": "present: the car has its drives", "edit": "edit: you have the drives, the car does not"}[st.Mode]
	if mode == "" {
		mode = st.Mode
	}
	line("Mode", mode)
	line("Web UI", "http://"+st.Hostname+".local")
	var wifi struct {
		Connection struct {
			Connected bool   `json:"connected"`
			SSID      string `json:"ssid"`
			IP        string `json:"ip"`
		} `json:"connection"`
	}
	if a.call("GET", "/api/wifi/status", nil, &wifi) == nil {
		if c := wifi.Connection; c.Connected {
			line("Wi-Fi", strings.TrimSpace(c.SSID+" "+c.IP))
		} else {
			line("Wi-Fi", "not connected")
		}
	}
	var d struct {
		Cam    int64 `json:"cam_bytes"`
		Show   int64 `json:"show_bytes"`
		Music  int64 `json:"music_bytes"`
		Differ bool  `json:"differ"`
	}
	if a.call("GET", "/api/drives", nil, &d) == nil {
		v := "TeslaCam " + driveSize(d.Cam) + ", light shows " + driveSize(d.Show) + ", music " + driveSize(d.Music)
		if d.Differ {
			v += " (config.yaml asks for others: apply them in the web UI)"
		}
		line("Drives", v)
	}
	line("Settings", settingsPath()+" (argus config edit)")
	return t.Flush()
}

func driveSize(n int64) string {
	switch {
	case n == 0:
		return "off"
	case n < 1<<30:
		return fmt.Sprintf("%d MB", n>>20)
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/(1<<30)), ".0") + " GB"
}

func logsCmd() *cobra.Command {
	var follow bool
	var lines int
	var unit string
	c := &cobra.Command{
		Use:   "logs",
		Short: "Show Argus's log",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			a, err := newLocalAPI()
			if err != nil {
				return err
			}
			resp, err := a.open("GET", fmt.Sprintf("/api/logs?n=%d&follow=%t&unit=%s", lines, follow, url.QueryEscape(unit)), nil)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			return printLogs(resp.Body, os.Stdout)
		},
	}
	c.Flags().BoolVarP(&follow, "follow", "f", false, "keep showing new lines")
	c.Flags().IntVarP(&lines, "lines", "n", 100, "how many lines, at most 5000")
	c.Flags().StringVar(&unit, "unit", "argus", "another service's log, or kernel")
	return c
}

// printLogs turns the API's event stream into plain lines.
func printLogs(r io.Reader, w io.Writer) error {
	s := bufio.NewScanner(r)
	s.Buffer(nil, 2<<20)
	for s.Scan() {
		data, ok := strings.CutPrefix(s.Text(), "data: ")
		if !ok {
			continue
		}
		var l struct{ Timestamp, Message string }
		if json.Unmarshal([]byte(data), &l) != nil {
			continue
		}
		if _, err := fmt.Fprintln(w, l.Timestamp, l.Message); err != nil {
			return err
		}
	}
	return s.Err()
}

func modeCmd() *cobra.Command {
	return &cobra.Command{
		Use:       "mode present|edit",
		Short:     "Give the drives to the car (present) or to you (edit)",
		Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		ValidArgs: []string{"present", "edit"},
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			a, err := newLocalAPI()
			if err != nil {
				return err
			}
			if err := a.call("POST", "/api/"+args[0], nil, nil); err != nil {
				return err
			}
			fmt.Println("Argus is in", args[0], "mode.")
			return nil
		},
	}
}

func configCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "config",
		Short: "Show where the settings are",
		Args:  cobra.NoArgs,
		Run:   func(cmd *cobra.Command, args []string) { fmt.Println(settingsPath()) },
	}
	c.AddCommand(&cobra.Command{
		Use:   "edit",
		Short: "Edit the settings, and check them before saving",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			if platform.LinuxKit() {
				config.Replace = newBootVolume().replace
			}
			return editConfig(settingsPath(), runEditor, os.Stdin, os.Stdout)
		},
	})
	return c
}

func runEditor(path string) error {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
	}
	// EDITOR may have options in it
	parts := strings.Fields(editor)
	c := exec.Command(parts[0], append(parts[1:], path)...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}

// editConfig edits a copy, and saves it only if Argus can read it.
func editConfig(path string, edit func(string) error, in io.Reader, out io.Writer) error {
	before, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "argus-config-") // only its owner can read it: the file holds passwords
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(tmp, before, 0600); err != nil {
		return err
	}
	answers := bufio.NewReader(in)
	for {
		if err := edit(tmp); err != nil {
			return fmt.Errorf("editor: %w", err)
		}
		after, err := os.ReadFile(tmp)
		if err != nil {
			return err
		}
		if bytes.Equal(after, before) {
			fmt.Fprintln(out, "Nothing changed.")
			return nil
		}
		if _, perr := config.Parse(tmp); perr != nil {
			fmt.Fprintf(out, "There is a mistake in it, %v\nEdit it again? [Y/n] ", perr)
			if a, err := answers.ReadString('\n'); err != nil || strings.HasPrefix(strings.ToLower(strings.TrimSpace(a)), "n") {
				return errors.New("not saved")
			}
			continue
		}
		if now, err := os.ReadFile(path); err != nil {
			return err
		} else if !bytes.Equal(now, before) {
			return errors.New("not saved: the web UI changed the settings meanwhile, so start again")
		}
		if err := config.Replace(path, after); err != nil {
			return err
		}
		fmt.Fprintln(out, "Saved. It applies when Argus restarts: argus restart")
		return nil
	}
}

func restartCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "restart",
		Short: "Restart Argus (on the card image, the whole Pi)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			if !platform.LinuxKit() {
				return runCmd("systemctl", "restart", "argus.service")
			}
			a, err := newLocalAPI()
			if err != nil {
				return err
			}
			if err := a.call("POST", "/api/system/reboot", nil, nil); err != nil {
				return err
			}
			fmt.Println("The Pi restarts now. It is back in about a minute.")
			return nil
		},
	}
}

// upgradeImage installs the latest release on the card image, as the web UI's button does.
func upgradeImage(yes, force bool) error {
	a, err := newLocalAPI()
	if err != nil {
		return err
	}
	var st installStatus
	if err := a.call("POST", "/api/update/check", nil, &st); err != nil {
		return err
	}
	path := "/api/update/install"
	switch {
	case st.UpdateAvailable:
		fmt.Printf("%s is out, this is %s. The Pi restarts, and the car stops recording meanwhile.\n", st.Latest, st.Current)
	case force:
		st.Latest, path = st.Current, path+"?force=1"
		fmt.Printf("This installs %s again. The Pi restarts, and the car stops recording meanwhile.\n", st.Current)
	default:
		fmt.Println("Argus", st.Current, "is up to date. argus upgrade --force installs it again.")
		return nil
	}
	if !yes && !promptYesNo("Install it?") {
		return nil
	}
	target := st.Latest
	if err := a.call("POST", path, nil, nil); err != nil {
		return err
	}
	phases := map[string]string{"download": "Downloading", "write": "Writing", "verify": "Checking", "restart": "Restarting"}
	last := ""
	for {
		time.Sleep(time.Second)
		if err := a.call("GET", "/api/update/status", nil, &st); err != nil {
			fmt.Println("\nThe Pi is restarting into", target+".")
			return nil
		}
		i := st.Install
		if i.Error != "" {
			return errors.New(i.Error)
		}
		text := phases[i.Phase]
		if i.Phase != "verify" && i.Total > 0 {
			text += fmt.Sprintf(" %d%%", 100*i.Done/i.Total)
		}
		if text != "" && text != last {
			fmt.Printf("\r%-24s", text)
			last = text
		}
	}
}

// welcomeCmd is what an SSH login on the card image shows (images/argus/profile.sh).
func welcomeCmd() *cobra.Command {
	return &cobra.Command{
		Use:    "welcome",
		Hidden: true,
		Args:   cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("\n  Argus: your car's footage, on your Pi, in your pocket.\n\n")
			if u := os.Getenv("USER"); u != "" {
				fmt.Printf("  Logged in as %s, with full rights on this Pi.\n\n", u)
			}
			if err := printStatus(os.Stdout); err != nil {
				fmt.Println(" ", err)
			}
			fmt.Printf("\n  argus status | logs -f | mode edit | config edit | restart | upgrade | help\n\n")
		},
	}
}
