package platform

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/ulm0/argus/internal/logger"
)

// Daemon is a helper Argus runs as its own child on the LinuxKit image: LinuxKit starts its services once, in
// alphabetical order, and never restarts them, so a helper that needs another (bluetoothd needs dbus, wpa_supplicant
// needs brcmfmac's wlan0) or that can exit is Argus's to start and keep running.
type Daemon struct {
	Name  string
	Args  []string
	Ready func() bool // nil: start at once
}

// Daemons are the helpers on the image. Their state is on the data partition (deploy/zero2w/os/zero2w.yml binds it).
var Daemons = []Daemon{
	{Name: "dbus", Args: []string{"dbus-daemon", "--system", "--nofork", "--nopidfile"}},
	{Name: "bluetoothd", Args: []string{"/usr/lib/bluetooth/bluetoothd", "-n"},
		Ready: exists("/run/dbus/system_bus_socket")},
	{Name: "wpa_supplicant", Args: []string{"wpa_supplicant", "-i", "wlan0", "-D", "nl80211",
		"-c", "/var/argus/wpa/wpa_supplicant.conf"}, Ready: exists("/sys/class/net/wlan0")},
}

func exists(path string) func() bool {
	return func() bool { _, err := os.Stat(path); return err == nil }
}

// Supervise runs d until ctx ends: it waits for d.Ready, starts it, and starts it again every interval after it exits.
// The child dies with Argus (Pdeathsig), and the watchdog resets the board when Argus dies.
func Supervise(ctx context.Context, d Daemon, interval time.Duration) {
	log := logger.L.WithField("daemon", d.Name)
	for {
		if d.Ready == nil || d.Ready() {
			cmd := exec.CommandContext(ctx, d.Args[0], d.Args[1:]...)
			cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			err := cmd.Run()
			if ctx.Err() != nil {
				return
			}
			log.WithError(err).Warn("daemon exited, restarting")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}
