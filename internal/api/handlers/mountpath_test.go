package handlers

import (
	"os"
	"testing"

	"github.com/ulm0/argus/internal/config"
)

// In Present mode the read-write mountpoint is an empty directory with nothing mounted: an upload there would be
// reported as saved and never reach the drive.
func TestEditMountsNeedAMount(t *testing.T) {
	cfg := &config.Config{
		MountDir:   t.TempDir(),
		DiskImages: config.DiskImagesConfig{Part2Enabled: true, MusicEnabled: true},
	}
	for _, part := range []string{"part2", "part3"} {
		if err := os.MkdirAll(cfg.MountPath(part, false), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if p := (&MusicHandler{cfg: cfg}).editMusicMount(); p != "" {
		t.Errorf("music: %q, want none", p)
	}
	if p := (&WrapHandler{cfg: cfg}).editWrapMount("part2"); p != "" {
		t.Errorf("wraps: %q, want none", p)
	}
}
