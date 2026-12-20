package handlers

import (
	"net/http"
	"os/exec"
	"syscall"
	"time"

	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/logger"
	"github.com/ulm0/argus/internal/platform"
)

// SystemPowerHandler exposes reboot/poweroff endpoints. The argus service runs
// as root, so it can invoke `systemctl` directly without sudo. On the LinuxKit
// image Argus signals init itself (it shares the host's PID namespace there);
// init stops the services and unmounts before the reset.
type SystemPowerHandler struct {
	cfg *config.Config
}

func NewSystemPowerHandler(cfg *config.Config) *SystemPowerHandler {
	return &SystemPowerHandler{cfg: cfg}
}

// Reboot schedules a reboot. We delay slightly so the HTTP response can flush
// and the client can show a "rebooting…" toast before the network drops.
func (h *SystemPowerHandler) Reboot(w http.ResponseWriter, r *http.Request) {
	logger.L.Warn("system: reboot requested via API")
	go func() {
		time.Sleep(500 * time.Millisecond)
		if err := power("reboot"); err != nil {
			logger.L.WithError(err).Error("reboot failed")
		}
	}()
	writeJSON(w, http.StatusOK, map[string]string{"status": "rebooting"})
}

// PowerOff schedules a graceful shutdown.
func (h *SystemPowerHandler) PowerOff(w http.ResponseWriter, r *http.Request) {
	logger.L.Warn("system: power off requested via API")
	go func() {
		time.Sleep(500 * time.Millisecond)
		if err := power("poweroff"); err != nil {
			logger.L.WithError(err).Error("poweroff failed")
		}
	}()
	writeJSON(w, http.StatusOK, map[string]string{"status": "powering off"})
}

// power reboots or powers off. LinuxKit's init is busybox init: SIGTERM means
// reboot and SIGUSR2 means power off, as busybox's own reboot/poweroff send.
func power(action string) error {
	if platform.LinuxKit() {
		sig := syscall.SIGTERM
		if action == "poweroff" {
			sig = syscall.SIGUSR2
		}
		return syscall.Kill(1, sig)
	}
	return exec.Command("systemctl", action).Run()
}
