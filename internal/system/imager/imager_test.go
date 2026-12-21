package imager

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What Imager 2.x writes (rpi-imager src/customization_generator.cpp).
const imagerUserData = `#cloud-config
hostname: "argus-garage"
manage_etc_hosts: true
user:
  name: "pi"
  shell: /bin/bash
  lock_passwd: true
  ssh_authorized_keys:
    - "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDgGI0m4EQbuzGLRRo74zpIg6pfz0T64ZRiVbCVcfjHl me@laptop"
    - "sk-ssh-ed25519@openssh.com AAAAGnNrLXNzaC1lZDI1NTE5QG9wZW5zc2guY29t ssh:"
ssh_pwauth: false
`

const imagerNetworkConfig = `network:
  version: 2
  ethernets:
    eth0:
      dhcp4: true
      dhcp6: true
      optional: true
  wifis:
    wlan0:
      dhcp4: true
      regulatory-domain: "cl"
      access-points:
        "Casa \"5G\"":
          password: "correct horse"
        "Hidden":
          hidden: true
          auth:
            key-management: sae
            password: "wpa3 \"only\""
        "Cafe":
          auth:
            key-management: none
      optional: true
`

func write(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestReadImagerFiles(t *testing.T) {
	s, err := Read(write(t, map[string]string{"user-data": imagerUserData, "network-config": imagerNetworkConfig}))
	if err != nil {
		t.Fatal(err)
	}
	if s.Hostname != "argus-garage" {
		t.Errorf("Hostname = %q", s.Hostname)
	}
	if len(s.AuthorizedKeys) != 2 || !strings.HasSuffix(s.AuthorizedKeys[1], " ssh:") {
		t.Errorf("AuthorizedKeys = %q", s.AuthorizedKeys)
	}
	if s.Country != "CL" {
		t.Errorf("Country = %q", s.Country)
	}
	want := []Network{
		{SSID: "Cafe", Open: true},
		{SSID: `Casa "5G"`, Password: "correct horse"},
		{SSID: "Hidden", Password: `wpa3 "only"`, SAE: true, Hidden: true},
	}
	if len(s.Networks) != len(want) {
		t.Fatalf("Networks = %+v", s.Networks)
	}
	for i := range want {
		if s.Networks[i] != want[i] {
			t.Errorf("Networks[%d] = %+v, want %+v", i, s.Networks[i], want[i])
		}
	}
}

func TestReadNothingAndOtherShapes(t *testing.T) {
	s, err := Read(t.TempDir())
	if err != nil || s.Hostname != "" || s.AuthorizedKeys != nil || s.Networks != nil {
		t.Fatalf("empty dir: %+v, %v", s, err)
	}
	// cloud-init's own shapes: top-level keys, a users list with "default", network-config without network:
	s, err = Read(write(t, map[string]string{
		"user-data":      "#cloud-config\nssh_authorized_keys: [\"ssh-rsa AAA one\"]\nusers:\n  - default\n  - name: x\n    ssh_authorized_keys: [\"ssh-rsa BBB two\"]\n",
		"network-config": "version: 2\nwifis:\n  wlan0:\n    access-points:\n      open: {password: \"\"}\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(s.AuthorizedKeys, "|") != "ssh-rsa AAA one|ssh-rsa BBB two" {
		t.Errorf("AuthorizedKeys = %q", s.AuthorizedKeys)
	}
	if len(s.Networks) != 1 || !s.Networks[0].Open {
		t.Errorf("Networks = %+v", s.Networks)
	}
	if _, err := Read(write(t, map[string]string{"user-data": "hostname: [unclosed"})); err == nil {
		t.Error("bad YAML: no error")
	}
}

func TestWPAConfig(t *testing.T) {
	s, _ := Read(write(t, map[string]string{"network-config": imagerNetworkConfig}))
	got, err := WPAConfig(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		"ctrl_interface=/var/run/wpa_supplicant", "update_config=1", "country=CL",
		"ssid=43616665", "key_mgmt=NONE", // "Cafe"
		"ssid=436173612022354722\n", // `Casa "5G"`
		"scan_ssid=1", "key_mgmt=SAE", `sae_password="wpa3 "only""`,
	} {
		if !strings.Contains(got, line) {
			t.Errorf("missing %q in\n%s", line, got)
		}
	}
	// the WPA2 passphrase is written as its PSK, never in clear: IEEE 802.11i's test vector
	got, err = WPAConfig(Settings{Networks: []Network{{SSID: "IEEE", Password: "password"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "psk=f42c6fc52df0ebef9ebb4b90b38a5f902e83fe1b135a70e23aed762e9710a12e\n") || strings.Contains(got, `"password"`) {
		t.Errorf("PSK:\n%s", got)
	}
	raw := strings.Repeat("ab", 32)
	if got, _ := WPAConfig(Settings{Networks: []Network{{SSID: "x", Password: raw}}}); !strings.Contains(got, "psk="+raw+"\n") {
		t.Errorf("raw PSK:\n%s", got)
	}
	for _, n := range []Network{{SSID: "x", Password: "short"}, {SSID: "", Password: "longenough"}, {SSID: "x", SAE: true, Password: "a\nb"}} {
		if _, err := WPAConfig(Settings{Networks: []Network{n}}); err == nil {
			t.Errorf("%+v: no error", n)
		}
	}
}
