package handlers

import (
	"net/http"
	"os/exec"
	"time"

	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/logger"
	"github.com/ulm0/argus/internal/platform"
)

// SystemPowerHandler exposes reboot/poweroff endpoints. The argus service runs
// as root, so it can invoke `systemctl` directly without sudo. On the LinuxKit
// image busybox's reboot/poweroff signal init (Argus shares the host's PID
// namespace there), which stops the services and unmounts before the reset.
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
		if err := powerCmd("reboot").Run(); err != nil {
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
		if err := powerCmd("poweroff").Run(); err != nil {
			logger.L.WithError(err).Error("poweroff failed")
		}
	}()
	writeJSON(w, http.StatusOK, map[string]string{"status": "powering off"})
}

func powerCmd(action string) *exec.Cmd {
	if platform.LinuxKit() {
		return exec.Command(action)
	}
	return exec.Command("systemctl", action)
}
