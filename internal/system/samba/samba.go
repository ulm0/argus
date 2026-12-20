package samba

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"text/template"
	"time"

	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/logger"
	"github.com/ulm0/argus/internal/platform"
)

type Manager struct {
	cfg *config.Config
}

func NewManager(cfg *config.Config) *Manager {
	return &Manager{cfg: cfg}
}

// CloseSambaShare forces Samba to close and reload a specific share for immediate file visibility.
func (m *Manager) CloseSambaShare(shareName string) error {
	cmds := [][]string{
		{"smbcontrol", "all", "close-share", shareName},
		{"smbcontrol", "all", "reload-config"},
	}
	for _, args := range cmds {
		if err := asRoot(args...).Run(); err != nil {
			logger.L.WithError(err).WithField("cmd", strings.Join(args, " ")).Warn("smbcontrol failed")
		}
	}
	return nil
}

// RestartSambaServices restarts smbd and nmbd.
func (m *Manager) RestartSambaServices() error {
	if platform.LinuxKit() {
		StopDaemons()
		return startDaemons()
	}
	for _, svc := range []string{"smbd", "nmbd"} {
		if err := exec.Command("sudo", "-n", "systemctl", "restart", svc).Run(); err != nil {
			return fmt.Errorf("restart %s: %w", svc, err)
		}
	}
	return nil
}

// EnableServices enables and starts smbd/nmbd via systemd.
func (m *Manager) EnableServices() error {
	if platform.LinuxKit() {
		return startDaemons()
	}
	for _, svc := range []string{"smbd", "nmbd"} {
		if err := exec.Command("sudo", "-n", "systemctl", "enable", "--now", svc).Run(); err != nil {
			return fmt.Errorf("enable %s: %w", svc, err)
		}
	}
	return nil
}

// DisableServices stops smbd/nmbd and removes their auto-start links.
// Best-effort across both units; the first encountered error is returned
// after attempting both so a missing unit doesn't block the other.
func (m *Manager) DisableServices() error {
	if platform.LinuxKit() {
		StopDaemons()
		return nil
	}
	var firstErr error
	for _, svc := range []string{"smbd", "nmbd"} {
		if err := exec.Command("sudo", "-n", "systemctl", "disable", "--now", svc).Run(); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("disable %s: %w", svc, err)
		}
	}
	return firstErr
}

// GenerateConfig writes a Samba configuration file with the USB partition shares.
func (m *Manager) GenerateConfig() error {
	const smbTmpl = `[global]
   workgroup = WORKGROUP
   server string = Argus
   security = user
   map to guest = never
   server role = standalone server
   log file = /var/log/samba/log.%m
   max log size = 50
   dns proxy = no
   server min protocol = SMB2

[{{.Part1Label}}]
   comment = TeslaCam Drive
   path = {{.MountDir}}/part1
   browseable = yes
   read only = no
   valid users = {{.User}}
   create mask = 0644
   directory mask = 0755

[{{.Part2Label}}]
   comment = LightShow Drive
   path = {{.MountDir}}/part2
   browseable = yes
   read only = no
   valid users = {{.User}}
   create mask = 0644
   directory mask = 0755
{{if .MusicEnabled}}
[{{.Part3Label}}]
   comment = Music Drive
   path = {{.MountDir}}/part3
   browseable = yes
   read only = no
   valid users = {{.User}}
   create mask = 0644
   directory mask = 0755
{{end}}`

	tmpl, err := template.New("smb").Parse(smbTmpl)
	if err != nil {
		return fmt.Errorf("parse smb template: %w", err)
	}

	// Render to a temp file and rename over the target so a mid-write
	// failure (crash, power loss, ENOSPC) can't leave a truncated live
	// smb.conf that breaks the next smbd start.
	tmp := m.cfg.System.SambaConf + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("create smb.conf: %w", err)
	}

	if err := tmpl.Execute(f, map[string]any{
		"User":         m.cfg.Installation.TargetUser,
		"MountDir":     m.cfg.Installation.MountDir,
		"Part1Label":   "gadget_part1",
		"Part2Label":   "gadget_part2",
		"Part3Label":   "gadget_part3",
		"MusicEnabled": m.cfg.DiskImages.MusicEnabled,
	}); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("write smb.conf: %w", err)
	}

	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("sync smb.conf: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("close smb.conf: %w", err)
	}

	if err := os.Rename(tmp, m.cfg.System.SambaConf); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("rename smb.conf: %w", err)
	}
	return nil
}

// SetPassword sets the Samba password for the target user.
func (m *Manager) SetPassword(password string) error {
	cmd := asRoot("smbpasswd", "-s", "-a", m.cfg.Installation.TargetUser)
	cmd.Stdin = strings.NewReader(password + "\n" + password + "\n")
	return cmd.Run()
}

// ShareNameForPartition returns the Samba share name for a partition key.
func ShareNameForPartition(partition string) string {
	return "gadget_" + partition
}

// asRoot runs a Samba tool through sudo on Raspberry Pi OS. The LinuxKit image
// has no sudo, and Argus runs as root there.
func asRoot(args ...string) *exec.Cmd {
	if platform.LinuxKit() {
		return exec.Command(args[0], args[1:]...)
	}
	return exec.Command("sudo", append([]string{"-n"}, args...)...)
}

// On the LinuxKit image there is no service manager: Argus runs smbd and nmbd
// itself, inside its own container, from the config GenerateConfig writes.
func startDaemons() error {
	for _, d := range []string{"smbd", "nmbd"} {
		if exec.Command("pidof", d).Run() == nil {
			continue
		}
		if out, err := exec.Command(d, "-D").CombinedOutput(); err != nil {
			return fmt.Errorf("start %s: %w: %s", d, err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

// StopDaemons stops smbd and nmbd on the LinuxKit image and waits up to 5 s
// for them to exit, so a restart does not race the old pid file.
func StopDaemons() {
	for _, d := range []string{"smbd", "nmbd"} {
		_ = exec.Command("pkill", "-x", d).Run()
	}
	for i := 0; i < 50; i++ {
		if exec.Command("pidof", "smbd").Run() != nil && exec.Command("pidof", "nmbd").Run() != nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	logger.L.Warn("samba: smbd/nmbd still running 5 s after stop")
}
