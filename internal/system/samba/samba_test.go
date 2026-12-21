package samba

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ulm0/argus/internal/config"
)

func TestGenerateConfig(t *testing.T) {
	for _, music := range []bool{true, false} {
		conf := filepath.Join(t.TempDir(), "smb.conf")
		cfg := &config.Config{}
		cfg.System.SambaConf = conf
		cfg.Installation.TargetUser = "pi"
		cfg.Installation.MountDir = "/mnt/gadget"
		cfg.DiskImages.MusicEnabled = music

		if err := NewManager(cfg).GenerateConfig(); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(conf)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		for _, want := range []string{"[gadget_part1]", "path = /mnt/gadget/part1", "[gadget_part2]", "valid users = pi"} {
			if !strings.Contains(s, want) {
				t.Errorf("music=%v: missing %q", music, want)
			}
		}
		if got := strings.Contains(s, "[gadget_part3]"); got != music {
			t.Errorf("music=%v: part3 share present = %v", music, got)
		}
		if _, err := os.Stat(conf + ".tmp"); !os.IsNotExist(err) {
			t.Errorf("temp file left behind")
		}
	}
}

func TestShareNameForPartition(t *testing.T) {
	if got := ShareNameForPartition("part2"); got != "gadget_part2" {
		t.Fatalf("got %q", got)
	}
}
