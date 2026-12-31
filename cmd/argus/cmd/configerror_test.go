package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ulm0/argus/internal/config"
)

// The error is shown before the login: it says where the mistake is, never what the file says there.
func TestSafeError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	for text, want := range map[string]string{
		"a: 1\nweb:\n  auth_enabled: hunter2\n": "line 3: this value is not a bool",
		"network:\n  web_port: hunter2\n":       "line 2: this value is not a int",
		"web:\n  auth_password: \"hunter2\n":    "line ",
		"web:\n\tauth_password: hunter2\n":      "line ",
	} {
		os.WriteFile(path, []byte(text), 0600)
		_, err := config.Parse(path)
		if err == nil {
			t.Fatalf("%q loaded", text)
		}
		if got := safeError(err); !strings.HasPrefix(got, want) || strings.Contains(got, "hunter2") {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}
