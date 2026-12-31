package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/system/imager"
)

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

func TestCreateSparseFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.img")
	if err := createSparseFile(p, 3<<20); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(p); err != nil || fi.Size() != 3<<20 {
		t.Fatalf("size %v, %v", fi, err)
	}
	if createSparseFile(p, 1<<20) == nil {
		t.Error("an existing image was overwritten")
	}
}

func TestImportSSHKeys(t *testing.T) {
	boot, data := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(data, "ssh"), 0700)
	keys := filepath.Join(data, "ssh", "authorized_keys")
	if err := importSSHKeys(boot, data, nil); err != nil || exists(keys) {
		t.Fatalf("no keys: err %v, file %v", err, exists(keys))
	}
	card := filepath.Join(boot, "authorized_keys")
	os.WriteFile(card, []byte("ssh-ed25519 WRONG me\r\n# mine\r\n"), 0644)
	if err := importSSHKeys(boot, data, []string{"ssh-ed25519 IMAGER me"}); err != nil {
		t.Fatal(err)
	}
	// a corrected key on the card is taken on the next start, and nothing is added twice
	os.WriteFile(card, []byte("ssh-ed25519 RIGHT me\n"), 0644)
	for range 2 {
		if err := importSSHKeys(boot, data, []string{"ssh-ed25519 IMAGER me"}); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := os.ReadFile(keys); string(b) != "ssh-ed25519 IMAGER me\nssh-ed25519 WRONG me\nssh-ed25519 RIGHT me\n" {
		t.Errorf("authorized_keys = %q", b)
	}
	if st, _ := os.Stat(keys); st.Mode().Perm() != 0600 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
}

func TestSSHUser(t *testing.T) {
	data := t.TempDir()
	os.MkdirAll(filepath.Join(data, "ssh"), 0700)
	for name, tc := range map[string]struct {
		s        imager.Settings
		account  bool
		password bool
	}{
		"nothing chosen":           {imager.Settings{}, false, false},
		"a user with a password":   {imager.Settings{Username: "ulm0", PasswordHash: "$5$salt$hash", PasswordLogin: true}, true, true},
		"a user with a key":        {imager.Settings{Username: "ulm0", PasswordHash: "$5$salt$hash"}, true, false},
		"a hash sshd cannot read":  {imager.Settings{Username: "ulm0", PasswordHash: "$y$j9T$x", PasswordLogin: true}, true, false},
		"a name that breaks lines": {imager.Settings{Username: "a:b\nroot", PasswordHash: "$5$s$h", PasswordLogin: true}, false, false},
		"root by another way":      {imager.Settings{Username: "root", PasswordHash: "$5$s$h", PasswordLogin: true}, false, false},
	} {
		if err := sshUser(data, tc.s); err != nil {
			t.Fatal(err)
		}
		read := func(f string) string { b, _ := os.ReadFile(filepath.Join(data, "ssh", f)); return string(b) }
		if got := strings.Contains(read("passwd"), "\nulm0:x:0:0:"); got != tc.account {
			t.Errorf("%s: account %v", name, got)
		}
		if got := strings.Contains(read("sshd_config"), "PasswordAuthentication yes"); got != tc.password {
			t.Errorf("%s: password login %v", name, got)
		}
		if !strings.HasPrefix(read("shadow"), "root:*:") || strings.Count(read("shadow"), "root:") != 1 {
			t.Errorf("%s: shadow = %q", name, read("shadow"))
		}
	}
}

// What the first start leaves on the boot volume, and what a card of an older version turns into.
func TestBootConfig(t *testing.T) {
	boot, data := t.TempDir(), t.TempDir()
	t.Setenv(config.DataDirEnv, data)
	v := &bootVolume{dataDir: data, remount: func(bool) error { return nil }}
	path, err := v.bootConfig(boot)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !fillCredentials(cfg) || len(cfg.OfflineAP.Passphrase) != 12 || !cfg.NeedsPassword() || cfg.GadgetDir != data {
		t.Fatalf("config = %+v", cfg)
	}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "passphrase: "+cfg.OfflineAP.Passphrase+" # At least 8") || !strings.Contains(string(b), "# Drive sizes") {
		t.Fatalf("the file lost its comments:\n%s", b)
	}
	if err := v.backupConfig(path); err != nil {
		t.Fatal(err)
	}
	os.Remove(path) // the volume lost it
	if _, err := v.bootConfig(boot); err != nil {
		t.Fatal(err)
	}
	if b2, _ := os.ReadFile(path); string(b2) != string(b) {
		t.Fatal("not restored from the copy")
	}

	// a card of version 0.10.0
	boot, data = t.TempDir(), t.TempDir()
	t.Setenv(config.DataDirEnv, data)
	os.WriteFile(filepath.Join(data, "config.yaml"), []byte("web:\n  auth_username: admin\n  auth_password: mine\n  secret_key: k\ntelegram:\n  enabled: true\noffline_ap:\n  ssid: Garage\n"), 0600)
	for range 2 { // the second start must not move it again
		v := &bootVolume{dataDir: data, remount: func(bool) error { return nil }}
		if path, err = v.bootConfig(boot); err != nil {
			t.Fatal(err)
		}
		c, err := config.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if c.Web.AuthPassword != "mine" && c.Web.AuthPassword != "changed" || !c.Telegram.Enabled || c.OfflineAP.SSID != "Garage" || c.SessionKey() != "k" {
			t.Fatalf("moved config = %+v", c)
		}
		c.Web.AuthPassword = "changed"
		if err := c.Save(); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := os.ReadFile(path); !strings.Contains(string(b), "auth_password: changed") || !strings.Contains(string(b), "# Drive sizes") {
		t.Fatalf("moved file:\n%s", b)
	}
}

func TestPlanDrives(t *testing.T) {
	const gib = 1 << 30
	cfg := &config.Config{DiskImages: config.DiskImagesConfig{Part2Enabled: true, MusicEnabled: true}}
	for card, want := range map[int64]drivePlan{ // GiB free: sizes in GiB
		21:  {Cam: 10, Show: 2, Music: 4},
		53:  {Cam: 30, Show: 6, Music: 12},
		229: {Cam: 182, Show: 10, Music: 32},
	} {
		p, err := planDrives(card*gib, cfg)
		if err != nil || p.Cam/gib != want.Cam || p.Show/gib != want.Show || p.Music/gib != want.Music {
			t.Errorf("%d GiB: %+v GiB, %v, want %+v", card, drivePlan{p.Cam / gib, p.Show / gib, p.Music / gib}, err, want)
		}
	}
	cfg.Setup = config.SetupConfig{Part2Size: "20G", Part3Size: "40G"}
	if _, err := planDrives(53*gib, cfg); err == nil {
		t.Error("drives that do not fit were accepted")
	}
	cfg.Setup.Part2Size = "lots"
	if _, err := planDrives(229*gib, cfg); err == nil || !strings.Contains(err.Error(), "part2_size") {
		t.Errorf("a size that is not one: %v", err)
	}
	cfg.Setup.Part2Size, cfg.DiskImages.MusicEnabled = "20G", false
	if p, err := planDrives(53*gib, cfg); err != nil || p.Music != 0 || p.Cam != 28*gib {
		t.Errorf("music off: %+v, %v", p, err)
	}
}

// A power cut can leave the file on the boot volume gone, damaged, old or new.
func TestInterruptedSave(t *testing.T) {
	const old, next = "log_level: info # old\n", "log_level: warn # new\n"
	for name, tc := range map[string]struct {
		left *string // on the boot volume after the cut
		want string
	}{
		"the file is gone":            {nil, next},
		"it is empty":                 {ptr(""), next},
		"it is damaged":               {ptr("log_level: [\x00\x00"), next},
		"the old one is there":        {ptr(old), next},
		"the new one is there":        {ptr(next), next},
		"it was edited on a computer": {ptr("log_level: error # mine\n"), "log_level: error # mine\n"},
	} {
		boot, data := t.TempDir(), t.TempDir()
		path := filepath.Join(boot, "config.yaml")
		os.WriteFile(path, []byte(old), 0600)
		v := &bootVolume{dataDir: data, remount: func(writable bool) error {
			if writable {
				return os.ErrPermission // the power goes before anything is written
			}
			return nil
		}}
		if err := v.replace(path, []byte(next)); err == nil {
			t.Fatal("the save did not stop")
		}
		os.Remove(path)
		if tc.left != nil {
			os.WriteFile(path, []byte(*tc.left), 0600)
		}
		v.remount = func(bool) error { return nil }
		for range 2 {
			if _, err := v.bootConfig(boot); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		if b, _ := os.ReadFile(path); string(b) != tc.want {
			t.Errorf("%s: %q, want %q", name, b, tc.want)
		}
		if exists(filepath.Join(data, configSaving)) {
			t.Errorf("%s: the save is still open", name)
		}
	}
}

func ptr(s string) *string { return &s }
