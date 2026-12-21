package mode

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ulm0/argus/internal/logger"
	"github.com/ulm0/argus/internal/platform"
	"github.com/ulm0/argus/internal/system/mount"
	"github.com/ulm0/argus/internal/system/samba"
)

const (
	quickEditLockTimeout = 30 * time.Second
	lockStaleAge         = 2 * time.Minute
)

// prepareSystemForPresent mirrors TeslaUSB present_usb.sh: wait for quick-edit locks,
// close Samba, stop smbd/nmbd, stop conflicting USB gadget services, remove g_mass_storage.
func (s *Service) prepareSystemForPresent() error {
	if err := s.waitQuickEditLocks(quickEditLockTimeout); err != nil {
		return err
	}

	s.ensureTrackModeFolder()

	sm := samba.NewManager(s.cfg)
	for _, part := range s.cfg.USBPartitions() {
		_ = sm.CloseSambaShare(samba.ShareNameForPartition(part))
	}
	if platform.LinuxKit() {
		// No systemd and no other gadget service on the image; the gadget is
		// configfs-only (the kernel has no g_mass_storage).
		_ = samba.StopServices()
		return nil
	}
	_ = exec.Command("systemctl", "stop", "smbd").Run()
	_ = exec.Command("systemctl", "stop", "nmbd").Run()

	for _, svc := range []string{"rpi-usb-gadget.service", "usb-gadget.service"} {
		out, err := exec.Command("systemctl", "is-active", svc).Output()
		if err != nil {
			continue
		}
		if strings.TrimSpace(string(out)) == "active" {
			logger.L.WithField("service", svc).Info("stopping conflicting USB gadget service")
			_ = exec.Command("systemctl", "stop", svc).Run()
			time.Sleep(300 * time.Millisecond)
		}
	}

	if data, err := os.ReadFile("/proc/modules"); err == nil && strings.Contains(string(data), "g_mass_storage") {
		_ = exec.Command("rmmod", "g_mass_storage").Run()
		time.Sleep(time.Second)
	}

	return nil
}

// ensureTrackModeFolder creates the root-level TeslaTrackMode folder on the cam
// image, without which the car records no Track Mode telemetry at all. Setup
// seeds it, so this only covers installs that predate that seeding; it needs the
// RW mount, which is still up here on the way out of edit mode.
func (s *Service) ensureTrackModeFolder() {
	rwPath := s.cfg.MountPath("part1", false)
	if !mount.NewManager().IsMounted(rwPath) {
		return
	}
	if err := os.MkdirAll(filepath.Join(rwPath, "TeslaTrackMode"), 0755); err != nil {
		logger.L.WithError(err).Warn("create TeslaTrackMode folder")
	}
}

func (s *Service) waitQuickEditLocks(timeout time.Duration) error {
	locks := []string{
		filepath.Join(s.cfg.GadgetDir, ".quick_edit_part2.lock"),
		filepath.Join(s.cfg.GadgetDir, ".quick_edit_part3.lock"),
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		blocked := false
		for _, f := range locks {
			info, err := os.Stat(f)
			if err != nil {
				continue
			}
			if time.Since(info.ModTime()) > lockStaleAge {
				logger.L.WithField("lock", f).Warn("removing stale quick_edit lock")
				_ = os.Remove(f)
				continue
			}
			blocked = true
		}
		if !blocked {
			return nil
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("%w: quick edit operation still in progress after %s", errors.New("timeout"), timeout)
}
