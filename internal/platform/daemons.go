package platform

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/ulm0/argus/internal/logger"
)

// Daemon is a helper Argus runs as its own child on the LinuxKit image. LinuxKit starts its services once, in
// alphabetical order, and never restarts them: a helper that needs another (bluetoothd needs dbus, wpa_supplicant
// needs brcmfmac's wlan0), that can exit, or that Argus turns on and off (Samba, by mode) is Argus's to run.
type Daemon struct {
	Name   string
	Args   []string
	Ready  func() bool // nil: no precondition
	Manual bool        // off until Service("start", Name)
}

// Daemons are the helpers on the image. Their state is on the data partition (deploy/zero2w/os/zero2w.yml binds it).
var Daemons = []Daemon{
	{Name: "dbus", Args: []string{"dbus-daemon", "--system", "--nofork", "--nopidfile"}},
	{Name: "bluetoothd", Args: []string{"/usr/lib/bluetooth/bluetoothd", "-n"},
		Ready: exists("/run/dbus/system_bus_socket")},
	{Name: "wpa_supplicant", Args: []string{"wpa_supplicant", "-i", "wlan0", "-D", "nl80211",
		"-c", "/var/argus/wpa/wpa_supplicant.conf"}, Ready: exists("/sys/class/net/wlan0")},
	{Name: "smbd", Args: []string{"smbd", "--foreground", "--no-process-group", "--debug-stdout"}, Manual: true},
	{Name: "nmbd", Args: []string{"nmbd", "--foreground", "--no-process-group", "--debug-stdout"}, Manual: true},
}

func exists(path string) func() bool {
	return func() bool { _, err := os.Stat(path); return err == nil }
}

type daemon struct {
	Daemon
	mu   sync.Mutex
	on   bool
	cmd  *exec.Cmd
	done chan struct{} // closed when cmd exits
	wake chan struct{}
}

var (
	daemonsMu sync.Mutex
	daemons   = map[string]*daemon{}
)

// StartDaemons supervises every daemon in ds until ctx ends: each waits for its Ready, runs, and runs again every
// interval after it exits, while it is on. Children die with Argus (Pdeathsig); the watchdog resets the board then.
func StartDaemons(ctx context.Context, ds []Daemon, interval time.Duration) {
	daemonsMu.Lock()
	defer daemonsMu.Unlock()
	for _, d := range ds {
		s := &daemon{Daemon: d, on: !d.Manual, wake: make(chan struct{}, 1)}
		daemons[d.Name] = s
		go s.supervise(ctx, interval)
	}
}

func (s *daemon) supervise(ctx context.Context, interval time.Duration) {
	log := logger.L.WithField("daemon", s.Name)
	for {
		s.mu.Lock()
		run := s.on && (s.Ready == nil || s.Ready())
		var cmd *exec.Cmd
		var done chan struct{}
		if run {
			cmd = exec.Command(s.Args[0], s.Args[1:]...)
			// its own process group: Samba signals its whole group when it stops, which would stop Argus too
			cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL, Setpgid: true}
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Start(); err != nil {
				log.WithError(err).Warn("daemon did not start")
			} else {
				s.cmd, done = cmd, make(chan struct{})
				s.done = done
			}
		}
		s.mu.Unlock()

		if done != nil {
			err := cmd.Wait()
			s.mu.Lock()
			s.cmd = nil
			close(done)
			on := s.on
			s.mu.Unlock()
			if on && ctx.Err() == nil {
				log.WithError(err).Warn("daemon exited, restarting")
			}
		}
		select {
		case <-ctx.Done():
			_ = Service("stop", s.Name)
			return
		case <-s.wake:
		case <-time.After(interval):
		}
	}
}

// Service turns a daemon on or off: on starts it now, off stops it (SIGTERM, then SIGKILL after 10 s) and keeps it
// stopped. Turning on a running daemon or off a stopped one is not an error.
func Service(action, name string) error {
	daemonsMu.Lock()
	s := daemons[name]
	daemonsMu.Unlock()
	if s == nil {
		return fmt.Errorf("%s %s: no such daemon", action, name)
	}
	s.mu.Lock()
	switch action {
	case "start":
		s.on = true
		s.mu.Unlock()
		select {
		case s.wake <- struct{}{}:
		default:
		}
		return nil
	case "stop":
		s.on = false
		cmd, done := s.cmd, s.done
		s.mu.Unlock()
		if cmd == nil {
			return nil
		}
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
		return nil
	}
	s.mu.Unlock()
	return fmt.Errorf("%s %s: unknown action", action, name)
}
