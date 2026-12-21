package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ulm0/argus/internal/system/imager"
)

func TestImageConfig(t *testing.T) {
	c := imageConfig(buildGenerateContent(imageUser, newCredentials()))
	if !strings.Contains(c, "mount_dir: /run/argus/mnt") || strings.Contains(c, "/mnt/gadget #") {
		t.Error("mount_dir not moved to tmpfs")
	}
	if !strings.Contains(c, "target_user: argus") {
		t.Error("target_user is not argus")
	}
}

func TestImportSSHKeys(t *testing.T) {
	boot, data := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(data, "ssh"), 0700)
	keys := filepath.Join(data, "ssh", "authorized_keys")

	// nothing to import: no file, so sshd accepts no login
	if err := importSSHKeys(boot, data, nil); err != nil || exists(keys) {
		t.Fatalf("no keys: err %v, file %v", err, exists(keys))
	}
	// a plain authorized_keys on the boot partition
	os.WriteFile(filepath.Join(boot, "authorized_keys"), []byte("ssh-ed25519 AAA boot\n"), 0644)
	if err := importSSHKeys(boot, data, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(keys); string(b) != "ssh-ed25519 AAA boot\n" {
		t.Errorf("authorized_keys = %q", b)
	}
	if st, _ := os.Stat(keys); st.Mode().Perm() != 0600 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
	// imported once: Imager's keys on a later boot do not replace it
	if err := importSSHKeys(boot, data, []string{"ssh-ed25519 BBB imager"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(keys); !strings.Contains(string(b), "boot") {
		t.Errorf("overwritten: %q", b)
	}
	// Imager's keys win over the plain file on a fresh data partition
	data2 := t.TempDir()
	os.MkdirAll(filepath.Join(data2, "ssh"), 0700)
	importSSHKeys(boot, data2, []string{"ssh-ed25519 BBB imager", "ssh-rsa CCC two"})
	if b, _ := os.ReadFile(filepath.Join(data2, "ssh", "authorized_keys")); string(b) != "ssh-ed25519 BBB imager\nssh-rsa CCC two\n" {
		t.Errorf("Imager keys = %q", b)
	}
}

func TestImportWifi(t *testing.T) {
	data := t.TempDir()
	os.MkdirAll(filepath.Join(data, "wpa"), 0700)
	conf := filepath.Join(data, "wpa", "wpa_supplicant.conf")

	// a bad network still leaves a file wpa_supplicant can start with
	if err := importWifi(data, imager.Settings{Networks: []imager.Network{{SSID: "x", Password: "short"}}}); err == nil {
		t.Error("bad passphrase: no error")
	}
	if b, _ := os.ReadFile(conf); !strings.HasPrefix(string(b), "ctrl_interface=") {
		t.Fatalf("fallback file = %q", b)
	}
	os.Remove(conf)
	s := imager.Settings{Country: "CL", Networks: []imager.Network{{SSID: "Casa", Password: "longenough"}}}
	if err := importWifi(data, s); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(conf)
	if !strings.Contains(string(b), "country=CL") || !strings.Contains(string(b), "ssid=43617361") {
		t.Errorf("wpa_supplicant.conf = %q", b)
	}
	// kept: networks added later in the UI are not lost on the next boot
	os.WriteFile(conf, []byte("edited"), 0600)
	importWifi(data, s)
	if b, _ := os.ReadFile(conf); string(b) != "edited" {
		t.Errorf("overwritten: %q", b)
	}
}

func TestValidHostname(t *testing.T) {
	for s, want := range map[string]bool{"argus": true, "argus-garage2": true, "": false, "-a": false, "a b": false, "a.b": false, strings.Repeat("a", 64): false} {
		if validHostname(s) != want {
			t.Errorf("validHostname(%q) != %v", s, want)
		}
	}
}

func TestSSHHostKey(t *testing.T) {
	data := t.TempDir()
	os.MkdirAll(filepath.Join(data, "ssh"), 0700)
	if err := sshHostKey(data); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(data, "ssh", "ssh_host_ecdsa_key")
	b, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(b), "-----BEGIN EC PRIVATE KEY-----") {
		t.Fatalf("not a PEM EC key: %.40q", b)
	}
	// kept on later boots: clients would see a new host key otherwise
	if err := sshHostKey(data); err != nil {
		t.Fatal(err)
	}
	if b2, _ := os.ReadFile(path); string(b2) != string(b) {
		t.Error("host key rewritten")
	}
}

// A config.yaml copied from the annotated reference onto the boot partition keeps its settings but never the
// sample credentials.
func TestImageConfigFromReference(t *testing.T) {
	ref, err := os.ReadFile("../../../config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	creds := newCredentials()
	c := imageConfig(withCredentials(string(ref), imageUser, creds))
	for _, want := range []string{
		"samba_password: " + creds.Samba, "passphrase: " + creds.APPassphrase, "auth_password: " + creds.WebPassword,
		"mount_dir: /run/argus/mnt", "target_user: argus",
	} {
		if !strings.Contains(c, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestCreateSparseFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.img")
	if err := createSparseFile(p, "3M"); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(p); err != nil || fi.Size() != 3<<20 {
		t.Fatalf("size %v, %v", fi, err)
	}
	if createSparseFile(p, "1M") == nil {
		t.Error("an existing image was overwritten")
	}
}
