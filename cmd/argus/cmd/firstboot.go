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
	"regexp"
	"slices"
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
	imageBootDir  = "/var/argus-boot" // ARGUSBOOT, read-only but while config.yaml is saved
	imageDataDir  = "/var/argus"      // ARGUSDATA
	imageMountDir = "/run/argus/mnt"  // the drive images' partitions: tmpfs, shared with smbd
	imageUser     = "argus"           // owns the images and is the Samba user (uid 1000 in the argus and samba images)
)

// NewFirstbootCmd prepares the data partition on the LinuxKit image, as an onboot step before the services: its
// directories, config.yaml on the boot volume with this device's own credentials, Samba's config and password, and what Raspberry Pi
// Imager's customisation put on the boot partition (SSH keys, Wi-Fi, hostname). It runs on every boot; what
// the UI or a person changed later is never undone.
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
			v := newBootVolume()
			v.dataDir = dataDir
			config.Replace = v.replace
			return firstboot(v, bootDir)
		},
	}
	c.Flags().StringVar(&bootDir, "boot", imageBootDir, "the boot partition")
	c.Flags().StringVar(&dataDir, "data", imageDataDir, "the data partition")
	return c
}

func firstboot(v *bootVolume, bootDir string) error {
	dataDir := v.dataDir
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
	if err := sshUser(dataDir, settings); err != nil {
		return fmt.Errorf("SSH user: %w", err)
	}

	// last: a mistake in the file must not take the Wi-Fi or SSH away. argus run shows it in the web UI
	path, err := v.bootConfig(bootDir)
	if err != nil {
		return err
	}
	cfg, err := config.Load(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "firstboot: %v\n", err)
		return nil
	}
	fillCredentials(cfg)
	// the root is read-only, so the drives are mounted on tmpfs
	cfg.Installation.TargetUser, cfg.Installation.MountDir = imageUser, imageMountDir
	if cfg.System.TimeZone == "" {
		cfg.System.TimeZone = settings.TimeZone
	}
	if err := cfg.Save(); err != nil {
		return err
	}
	if err := v.backupConfig(path); err != nil {
		return err
	}
	return setupSamba(cfg, dataDir)
}

// importSSHKeys adds the keys on the boot volume (Imager's, and an authorized_keys file) to the ones on ARGUSDATA. It
// does so on every start: a wrong key is corrected by putting the right one on the card.
func importSSHKeys(bootDir, dataDir string, keys []string) error {
	if b, err := os.ReadFile(filepath.Join(bootDir, "authorized_keys")); err == nil {
		keys = append(keys, strings.Split(strings.ReplaceAll(string(b), "\r", "\n"), "\n")...)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	path := filepath.Join(dataDir, "ssh", "authorized_keys")
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	content, added := strings.TrimSpace(string(b)), 0
	have := strings.Split(content, "\n")
	for _, k := range keys {
		if k = strings.TrimSpace(k); k == "" || k[0] == '#' || slices.Contains(have, k) {
			continue
		}
		have = append(have, k)
		content = strings.TrimSpace(content + "\n" + k)
		added++
	}
	if added == 0 {
		return nil
	}
	fmt.Printf("firstboot: %d SSH key(s) added from the boot volume\n", added)
	return writeFile(path, content+"\n", 0600)
}

var (
	sshUserName = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
	cryptHash   = regexp.MustCompile(`^\$[56]\$[a-zA-Z0-9./=$]+$`)
)

// sshUser writes sshd's settings and accounts (os/zero2w.yml binds them into its service): root, with a key only, and
// the user of Raspberry Pi Imager's customisation, who is root under another name. A password works only if Imager was
// told to allow it.
func sshUser(dataDir string, s imager.Settings) error {
	passwd := "root:x:0:0:root:/root:/bin/sh\nsshd:x:22:22:sshd:/dev/null:/sbin/nologin\nargus:x:1000:1000:argus:/:/sbin/nologin\nnobody:x:65534:65534:nobody:/:/sbin/nologin\n"
	shadow := "root:*::0:::::\nsshd:!::0:::::\nargus:!::0:::::\nnobody:!::0:::::\n"
	password := "no"
	if n := s.Username; sshUserName.MatchString(n) && n != "root" && n != "sshd" && n != "argus" && n != "nobody" {
		hash := "*"
		if s.PasswordLogin && cryptHash.MatchString(s.PasswordHash) {
			hash, password = s.PasswordHash, "yes"
		} else if s.PasswordLogin {
			fmt.Fprintln(os.Stderr, "firstboot: SSH password not usable: sshd here reads only sha256 and sha512 hashes")
		}
		passwd += n + ":x:0:0:" + n + ":/root:/bin/sh\n"
		shadow += n + ":" + hash + "::0:::::\n"
	}
	conf := "# written by argus firstboot at every start\n" +
		"HostKey /var/argus/ssh/ssh_host_ecdsa_key\n" +
		"AuthorizedKeysFile /var/argus/ssh/authorized_keys\n" +
		"PermitRootLogin yes\n" + // the user has root's id; root itself has no password
		"KbdInteractiveAuthentication no\n" +
		"PrintMotd no\n" + // argus welcome does it (images/argus/profile.sh)
		"Subsystem sftp internal-sftp\n" +
		// a session does not get the service's environment
		"SetEnv ARGUS_PLATFORM=linuxkit ARGUS_CONFIG=" + imageBootDir + "/config.yaml ARGUS_DATA=" + dataDir +
		" PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\n" +
		"PasswordAuthentication " + password + "\n"
	return errors.Join(writeFile(filepath.Join(dataDir, "ssh", "passwd"), passwd, 0644),
		writeFile(filepath.Join(dataDir, "ssh", "shadow"), shadow, 0600),
		writeFile(filepath.Join(dataDir, "ssh", "sshd_config"), conf, 0600))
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
func setupSamba(cfg *config.Config, dataDir string) error {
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
