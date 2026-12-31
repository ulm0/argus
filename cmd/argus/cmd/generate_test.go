package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ulm0/argus/internal/config"
)

func TestWriteGenerateConfig_NewFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	wrote, err := writeGenerateConfig(path, "foo", false)
	if err != nil {
		t.Fatalf("writeGenerateConfig returned error: %v", err)
	}
	if !wrote {
		t.Fatalf("expected wrote=true for a non-existing file")
	}

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed reading written file: %v", err)
	}
	if string(b) != "foo" {
		t.Fatalf("unexpected file content: %q", string(b))
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("failed stat of written file: %v", err)
	}
	if got := info.Mode().Perm(); got != 0600 {
		t.Fatalf("unexpected file permissions: got=%#o want=%#o", got, 0600)
	}
}

func TestWriteGenerateConfig_ExistingNoForce(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
		t.Fatalf("failed preparing test file: %v", err)
	}

	wrote, err := writeGenerateConfig(path, "new", false)
	if err != nil {
		t.Fatalf("writeGenerateConfig returned error: %v", err)
	}
	if wrote {
		t.Fatalf("expected wrote=false when file exists and force=false")
	}

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed reading test file: %v", err)
	}
	if string(b) != "old" {
		t.Fatalf("expected file content to remain unchanged; got %q", string(b))
	}
}

func TestWriteGenerateConfig_ExistingForce(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
		t.Fatalf("failed preparing test file: %v", err)
	}

	wrote, err := writeGenerateConfig(path, "new", true)
	if err != nil {
		t.Fatalf("writeGenerateConfig returned error: %v", err)
	}
	if !wrote {
		t.Fatalf("expected wrote=true when force=true")
	}

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed reading test file: %v", err)
	}
	if string(b) != "new" {
		t.Fatalf("expected file content to be updated; got %q", string(b))
	}
}

func TestWriteGenerateConfig_AtomicWrite(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	base := filepath.Base(path)

	pattern := filepath.Join(dir, "."+base+".tmp-*")

	wrote, err := writeGenerateConfig(path, "content", false)
	if err != nil {
		t.Fatalf("writeGenerateConfig returned error: %v", err)
	}
	if !wrote {
		t.Fatalf("expected wrote=true")
	}

	matches, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatalf("failed checking leftover temp files: %v", err)
	}
	if len(matches) != 0 {
		t.Fatalf("expected no leftover temp files after success; found %d: %v", len(matches), matches)
	}
}

func TestConfigFor(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if _, err := writeGenerateConfig(path, configFor("alice"), false); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Installation.TargetUser != "alice" || !cfg.NeedsPassword() || cfg.UsingDefaultAuth() {
		t.Fatalf("config = %+v", cfg)
	}
	fillCredentials(cfg)
	if a, b := cfg.Network.SambaPassword, cfg.OfflineAP.Passphrase; a == b || len(a) != 12 || strings.ContainsAny(a+b, "ilo01") {
		t.Fatalf("passwords %q %q", a, b)
	}
}
