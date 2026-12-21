package cmd

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/platform"
	"github.com/ulm0/argus/internal/system/imager"
	"github.com/ulm0/argus/internal/system/samba"
)

// The image's paths (deploy/zero2w/os/zero2w.yml binds them).
const (
	imageBootDir  = "/var/argus-boot" // ARGUSBOOT, read-only
	imageDataDir  = "/var/argus"      // ARGUSDATA
	imageMountDir = "/run/argus/mnt"  // the drive images' partitions: tmpfs, shared with smbd
	imageUser     = "argus"           // owns the images and is the Samba user (uid 1000 in the argus and samba images)
)

// NewFirstbootCmd prepares the data partition on the LinuxKit image, as an onboot step before the services: its
// directories, a config.yaml with this device's own credentials, Samba's config and password, and what Raspberry Pi
// Imager's customisation put on the boot partition (SSH keys, Wi-Fi, hostname). It runs on every boot; each part is
// written only when it is missing, so a later change made in the UI or over SSH is never undone.
func NewFirstbootCmd() *cobra.Command {
	var bootDir, dataDir string
	c := &cobra.Command{
		Use:    "firstboot",
		Short:  "Prepare the data partition (LinuxKit image, onboot)",
		Hidden: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !platform.LinuxKit() {
				return errors.New("firstboot runs on the Argus LinuxKit image only")
			}
			return firstboot(bootDir, dataDir)
		},
	}
	c.Flags().StringVar(&bootDir, "boot", imageBootDir, "the boot partition")
	c.Flags().StringVar(&dataDir, "data", imageDataDir, "the data partition")
	return c
}

func firstboot(bootDir, dataDir string) error {
	for _, d := range []struct {
		path string
		mode os.FileMode
	}{{"ssh", 0700}, {"wpa", 0700}, {"bluetooth", 0700}, {"samba/etc", 0755}, {"samba/lib", 0755}, {"samba/lib/private", 0700}, {"samba/cache", 0755}} {
		if err := os.MkdirAll(filepath.Join(dataDir, d.path), d.mode); err != nil {
			return err
		}
	}

	// a card Imager did not customise has neither file; a broken one must not stop the boot
	settings, err := imager.Read(bootDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "firstboot: Raspberry Pi Imager settings: %v\n", err)
	}

	cfgPath := filepath.Join(dataDir, "config.yaml")
	base, from := defaultConfigYAML, "the template"
	if b, err := os.ReadFile(filepath.Join(bootDir, "config.yaml")); err == nil {
		base, from = string(b), "config.yaml on the boot partition"
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("config.yaml on the boot partition: %w", err)
	}
	wrote, err := writeGenerateConfig(cfgPath, imageConfig(withCredentials(base, imageUser, newCredentials())), false)
	if err != nil {
		return fmt.Errorf("config.yaml: %w", err)
	}
	if wrote {
		fmt.Printf("firstboot: wrote %s from %s, with this device's own credentials in place of the samples\n", cfgPath, from)
	}

	if err := importSSHKeys(bootDir, dataDir, settings.AuthorizedKeys); err != nil {
		return err
	}
	if err := sshHostKey(dataDir); err != nil {
		return fmt.Errorf("SSH host key: %w", err)
	}
	if err := importWifi(dataDir, settings); err != nil {
		fmt.Fprintf(os.Stderr, "firstboot: Wi-Fi from Raspberry Pi Imager not imported: %v\n", err)
	}
	if err := applyHostname(dataDir, settings.Hostname); err != nil {
		fmt.Fprintf(os.Stderr, "firstboot: hostname: %v\n", err)
	}
	return setupSamba(cfgPath, dataDir)
}

// imageConfig adapts the config template to the image: the root is read-only, so the partitions are mounted on tmpfs.
func imageConfig(content string) string {
	return strings.Replace(content, "mount_dir: /mnt/gadget", "mount_dir: "+imageMountDir, 1)
}

// importSSHKeys writes ssh/authorized_keys once: Imager's keys, or else an authorized_keys file on the boot
// partition (a card flashed without Imager). With none, sshd accepts no login (it takes no passwords).
func importSSHKeys(bootDir, dataDir string, keys []string) error {
	path := filepath.Join(dataDir, "ssh", "authorized_keys")
	if exists(path) {
		return nil
	}
	content := strings.Join(keys, "\n")
	if content == "" {
		b, err := os.ReadFile(filepath.Join(bootDir, "authorized_keys"))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
		content = strings.TrimSpace(string(b))
	}
	if content == "" {
		return nil
	}
	fmt.Println("firstboot: SSH keys imported from the boot partition")
	return writeFile(path, content+"\n", 0600)
}

// sshHostKey writes sshd's host key once, on the data partition so it survives updates: ECDSA P-256 in PEM, which
// OpenSSH reads and Go writes with its standard library.
func sshHostKey(dataDir string) error {
	path := filepath.Join(dataDir, "ssh", "ssh_host_ecdsa_key")
	if exists(path) {
		return nil
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	der, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		return err
	}
	return writeFile(path, string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})), 0600)
}

// importWifi writes wpa/wpa_supplicant.conf once, with Imager's networks if there are any: wpa_supplicant needs the
// file to start, and Argus adds networks to it through the control socket.
func importWifi(dataDir string, s imager.Settings) error {
	path := filepath.Join(dataDir, "wpa", "wpa_supplicant.conf")
	if exists(path) {
		return nil
	}
	conf, err := imager.WPAConfig(s)
	if err != nil {
		// still write the networkless file, so wpa_supplicant starts and the UI can add one
		_ = writeFile(path, "ctrl_interface=/var/run/wpa_supplicant\nupdate_config=1\n", 0600)
		return err
	}
	if len(s.Networks) > 0 {
		fmt.Printf("firstboot: %d Wi-Fi network(s) imported from the boot partition\n", len(s.Networks))
	}
	return writeFile(path, conf, 0600)
}

// applyHostname keeps the hostname on the data partition (Imager's, or "argus") and sets it on every boot (this
// step runs in the host's UTS namespace).
func applyHostname(dataDir, fromImager string) error {
	path := filepath.Join(dataDir, "hostname")
	if !exists(path) {
		name := fromImager
		if !validHostname(name) {
			name = "argus"
		}
		if err := writeFile(path, name+"\n", 0644); err != nil {
			return err
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(string(b))
	if !validHostname(name) {
		return fmt.Errorf("%q in %s is not a hostname", name, path)
	}
	return syscall.Sethostname([]byte(name))
}

func validHostname(s string) bool {
	if s == "" || len(s) > 63 || s[0] == '-' || s[len(s)-1] == '-' {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// setupSamba writes smb.conf (smbd needs it to start) and adds the Samba user with config.yaml's password, as
// `argus setup` does on Raspberry Pi OS. The image binds samba/etc and samba/lib as /etc/samba and /var/lib/samba.
func setupSamba(cfgPath, dataDir string) error {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("load %s: %w", cfgPath, err)
	}
	m := samba.NewManager(cfg)
	if !exists(cfg.System.SambaConf) {
		if err := m.GenerateConfig(); err != nil {
			return fmt.Errorf("smb.conf: %w", err)
		}
	}
	if exists(filepath.Join(dataDir, "samba", "lib", "private", "passdb.tdb")) {
		return nil
	}
	if err := m.SetPassword(cfg.Network.SambaPassword); err != nil {
		return fmt.Errorf("smbpasswd: %w", err)
	}
	fmt.Println("firstboot: Samba user added")
	return nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// writeFile writes atomically (temp file + rename): a power cut leaves the old file or the new one.
func writeFile(path, content string, mode os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
