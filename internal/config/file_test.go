package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const annotated = `# my car
web:
  secret_key: abc # do not share
  # the login
  auth_username: admin
  auth_password: one
my_own_key: kept
log_level: info # quiet
`

func loadText(t *testing.T, text string) (*Config, func() string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return c, func() string { b, _ := os.ReadFile(path); return string(b) }
}

func TestSaveKeepsTheFile(t *testing.T) {
	c, file := loadText(t, annotated)
	if file() != annotated {
		t.Fatalf("loading changed the file:\n%s", file())
	}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	if file() != annotated {
		t.Fatalf("saving nothing changed the file:\n%s", file())
	}
	c.Web.AuthPassword = "two"
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(annotated, "auth_password: one", "auth_password: two", 1); file() != want {
		t.Fatalf("got:\n%s\nwant:\n%s", file(), want)
	}
}

// Someone edits the file while Argus runs, then something else is saved from the web UI.
func TestSaveKeepsAHandEdit(t *testing.T) {
	c, file := loadText(t, annotated)
	edited := strings.Replace(annotated, "log_level: info", "log_level: warn", 1)
	if err := os.WriteFile(c.ConfigFilePath, []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}
	c.Telegram.Enabled = true
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	if got := file(); !strings.Contains(got, "log_level: warn # quiet") || !strings.Contains(got, "enabled: true") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestSaveDoesNotReplaceABrokenFile(t *testing.T) {
	c, file := loadText(t, annotated)
	broken := "web:\n  auth_password: [half\n"
	if err := os.WriteFile(c.ConfigFilePath, []byte(broken), 0600); err != nil {
		t.Fatal(err)
	}
	c.LogLevel = "error"
	if err := c.Save(); err == nil {
		t.Fatal("saved over a file with an error")
	}
	if file() != broken {
		t.Fatalf("the file changed:\n%s", file())
	}
}

func TestSaveListsAndRemovedSettings(t *testing.T) {
	c, file := loadText(t, annotated+"cleanup:\n  SentryClips: {enabled: true, boot_cleanup: false, keep_last: 5}\n")
	if p := c.Cleanup["SentryClips"]; !p.Enabled || p.KeepLast != 5 {
		t.Fatalf("cleanup = %+v", c.Cleanup)
	}
	c.Web.AllowedHosts = []string{"argus.example"}
	c.Cleanup = map[string]CleanupPolicy{"SavedClips": {KeepLast: 9}}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	if got := file(); !strings.Contains(got, "argus.example") || !strings.Contains(got, "SavedClips") || strings.Contains(got, "SentryClips") {
		t.Fatalf("got:\n%s", got)
	}
	c.Web.AllowedHosts = nil
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(file(), "allowed_hosts") {
		t.Fatalf("an emptied list stayed:\n%s", file())
	}
	if _, err := Load(c.ConfigFilePath); err != nil {
		t.Fatalf("the saved file does not load: %v", err)
	}
}

func TestSaveIntoAnEmptyMapping(t *testing.T) {
	c, file := loadText(t, annotated+"cleanup: {} # rules\n")
	if err := c.SetCleanupPolicies(map[string]CleanupPolicy{"SavedClips": {KeepLast: 9}}); err != nil {
		t.Fatal(err)
	}
	if got := file(); !strings.Contains(got, "\n  SavedClips:\n    enabled: false\n") {
		t.Fatalf("got:\n%s", got)
	}
}

// Settings that older versions kept in files of their own.
func TestLoadMovesTheOldFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("config.yaml", annotated)
	write("cleanup_config.json", `{"SentryClips":{"enabled":true,"boot_cleanup":true,"count_based":{"enabled":true,"max_count":7}}}`)
	write("chime_schedules.json", `[{"id":"s1","chime_filename":"a.wav","time":"08:00","type":"weekly","days":[1,2],"enabled":true,"last_run":"2026-12-01T08:00:00Z"}]`)
	write("chime_groups.json", `[{"id":"g1","name":"Fun","chimes":["a.wav"]}]`)
	write("chime_random_config.json", `{"enabled":true,"group_id":"g1","last_used":"a.wav"}`)

	for range 2 { // the second time everything comes from config.yaml
		c, err := Load(filepath.Join(dir, "config.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if p := c.Cleanup["SentryClips"]; !p.Enabled || !p.BootCleanup || p.KeepLast != 7 {
			t.Fatalf("cleanup = %+v", c.Cleanup)
		}
		if s := c.Chimes.Schedules; len(s) != 1 || s[0].ID != "s1" || len(s[0].Days) != 2 || !s[0].Enabled {
			t.Fatalf("schedules = %+v", s)
		}
		if g := c.Chimes.Groups; len(g) != 1 || g[0].Chimes[0] != "a.wav" {
			t.Fatalf("groups = %+v", g)
		}
		if !c.Chimes.Random.Enabled || c.Chimes.Random.GroupID != "g1" {
			t.Fatalf("random = %+v", c.Chimes.Random)
		}
	}
	left, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(left) != 0 {
		t.Fatalf("the old files are still there: %v", left)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "config.yaml")); !strings.Contains(string(b), "# do not share") {
		t.Fatalf("the comments are gone:\n%s", b)
	}
}
