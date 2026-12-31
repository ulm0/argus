// Package imager reads the settings Raspberry Pi Imager 2.x writes on the boot partition when it customises an image
// whose OS entry says init_format "cloudinit": user-data (hostname, SSH keys) and network-config (Wi-Fi). The image has
// no cloud-init; argus firstboot imports these once into the data partition.
// Format: rpi-imager src/customization_generator.cpp (generateCloudInitUserData, generateCloudInitNetworkConfig).
package imager

import (
	"crypto/pbkdf2"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Settings is what Argus takes from Imager's customisation.
type Settings struct {
	Hostname       string
	AuthorizedKeys []string
	Username       string
	PasswordHash   string // crypt(3)
	PasswordLogin  bool   // SSH with the password was chosen
	TimeZone       string
	Country        string // Wi-Fi regulatory domain, e.g. "CL"
	Networks       []Network
}

// Network is one Wi-Fi access point.
type Network struct {
	SSID     string
	Password string // a passphrase, or a raw PSK of 64 hex digits
	SAE      bool   // WPA3 only
	Open     bool
	Hidden   bool
}

type keysHolder struct {
	Name   string   `yaml:"name"`
	Passwd string   `yaml:"passwd"`
	Keys   []string `yaml:"ssh_authorized_keys"`
}

type userData struct {
	Hostname string      `yaml:"hostname"`
	TimeZone string      `yaml:"timezone"`
	PWAuth   bool        `yaml:"ssh_pwauth"`
	Keys     []string    `yaml:"ssh_authorized_keys"`
	User     keysHolder  `yaml:"user"`
	Users    []yaml.Node `yaml:"users"` // entries are mappings, or the string "default"
}

type accessPoint struct {
	Password string `yaml:"password"`
	Hidden   bool   `yaml:"hidden"`
	Auth     struct {
		KeyManagement string `yaml:"key-management"`
		Password      string `yaml:"password"`
	} `yaml:"auth"`
}

type wifi struct {
	RegulatoryDomain string                 `yaml:"regulatory-domain"`
	AccessPoints     map[string]accessPoint `yaml:"access-points"`
}

type netplan struct {
	Wifis   map[string]wifi `yaml:"wifis"`
	Network *netplan        `yaml:"network"` // Imager nests everything under network:
}

// Read parses user-data and network-config in dir. A missing file is not an error: the card was not customised.
func Read(dir string) (Settings, error) {
	var s Settings
	var errs []error
	if b, err := os.ReadFile(filepath.Join(dir, "user-data")); err == nil {
		errs = append(errs, s.parseUserData(b))
	} else if !errors.Is(err, os.ErrNotExist) {
		errs = append(errs, err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "network-config")); err == nil {
		errs = append(errs, s.parseNetworkConfig(b))
	} else if !errors.Is(err, os.ErrNotExist) {
		errs = append(errs, err)
	}
	return s, errors.Join(errs...)
}

func (s *Settings) parseUserData(b []byte) error {
	var u userData
	if err := yaml.Unmarshal(b, &u); err != nil {
		return fmt.Errorf("user-data: %w", err)
	}
	s.Hostname = strings.TrimSpace(u.Hostname)
	s.TimeZone, s.PasswordLogin = strings.TrimSpace(u.TimeZone), u.PWAuth
	keys := append(u.Keys, u.User.Keys...)
	s.Username, s.PasswordHash = u.User.Name, u.User.Passwd
	for i := range u.Users {
		var h keysHolder
		if u.Users[i].Kind == yaml.MappingNode && u.Users[i].Decode(&h) == nil {
			keys = append(keys, h.Keys...)
			if s.Username == "" {
				s.Username, s.PasswordHash = h.Name, h.Passwd
			}
		}
	}
	for _, k := range keys {
		// one key per line in authorized_keys: a key with a line break in it would be two
		if k = strings.TrimSpace(k); k != "" && !strings.ContainsAny(k, "\r\n") {
			s.AuthorizedKeys = append(s.AuthorizedKeys, k)
		}
	}
	return nil
}

func (s *Settings) parseNetworkConfig(b []byte) error {
	var n netplan
	if err := yaml.Unmarshal(b, &n); err != nil {
		return fmt.Errorf("network-config: %w", err)
	}
	if n.Network != nil {
		n = *n.Network
	}
	ifaces := make([]string, 0, len(n.Wifis))
	for name := range n.Wifis {
		ifaces = append(ifaces, name)
	}
	sort.Strings(ifaces) // map order is random; the file is the same on every boot
	for _, name := range ifaces {
		w := n.Wifis[name]
		if c := strings.ToUpper(strings.TrimSpace(w.RegulatoryDomain)); c != "" {
			s.Country = c
		}
		ssids := make([]string, 0, len(w.AccessPoints))
		for ssid := range w.AccessPoints {
			ssids = append(ssids, ssid)
		}
		sort.Strings(ssids)
		for _, ssid := range ssids {
			ap := w.AccessPoints[ssid]
			net := Network{SSID: ssid, Password: ap.Password, Hidden: ap.Hidden}
			switch strings.ToLower(ap.Auth.KeyManagement) {
			case "none":
				net.Open = true
			case "sae":
				net.SAE, net.Password = true, ap.Auth.Password
			}
			if !net.Open && net.Password == "" {
				net.Open = true // Imager 2.0's open network: an empty password
			}
			s.Networks = append(s.Networks, net)
		}
	}
	return nil
}

var countryRe = regexp.MustCompile(`^[A-Z]{2}$`)
var rawPSK = regexp.MustCompile(`^[0-9A-Fa-f]{64}$`)

// WPAConfig renders a wpa_supplicant.conf for Argus's control socket (internal/system/wpa) with s's networks.
// The SSID is written in hex and a WPA2 passphrase as its derived PSK, so no value needs quoting; a WPA3-only
// network needs its passphrase as such (sae_password).
func WPAConfig(s Settings) (string, error) {
	var b strings.Builder
	b.WriteString("ctrl_interface=/var/run/wpa_supplicant\nupdate_config=1\n")
	if countryRe.MatchString(s.Country) {
		fmt.Fprintf(&b, "country=%s\n", s.Country)
	}
	for _, n := range s.Networks {
		if n.SSID == "" || len(n.SSID) > 32 {
			return "", fmt.Errorf("network %q: an SSID is 1 to 32 bytes", n.SSID)
		}
		fmt.Fprintf(&b, "\nnetwork={\n\tssid=%s\n", hex.EncodeToString([]byte(n.SSID)))
		if n.Hidden {
			b.WriteString("\tscan_ssid=1\n")
		}
		switch {
		case n.Open:
			b.WriteString("\tkey_mgmt=NONE\n")
		case n.SAE:
			if strings.ContainsAny(n.Password, "\r\n\x00") {
				return "", fmt.Errorf("network %q: the passphrase has a line break", n.SSID)
			}
			// wpa_supplicant takes a quoted string up to its last quote, with no escapes: written as is
			fmt.Fprintf(&b, "\tkey_mgmt=SAE\n\tieee80211w=2\n\tsae_password=\"%s\"\n", n.Password)
		case rawPSK.MatchString(n.Password):
			fmt.Fprintf(&b, "\tpsk=%s\n", strings.ToLower(n.Password))
		default:
			if len(n.Password) < 8 || len(n.Password) > 63 {
				return "", fmt.Errorf("network %q: a WPA passphrase is 8 to 63 characters", n.SSID)
			}
			psk, err := pbkdf2.Key(sha1.New, n.Password, []byte(n.SSID), 4096, 32)
			if err != nil {
				return "", err
			}
			fmt.Fprintf(&b, "\tpsk=%s\n", hex.EncodeToString(psk))
		}
		b.WriteString("}\n")
	}
	return b.String(), nil
}
