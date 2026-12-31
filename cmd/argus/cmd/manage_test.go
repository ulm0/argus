package cmd

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ulm0/argus/internal/api/handlers"
	"github.com/ulm0/argus/internal/api/middleware"
	"github.com/ulm0/argus/internal/config"
)

func TestEditConfig(t *testing.T) {
	const old = "log_level: info # mine\n"
	for name, tc := range map[string]struct {
		edits   []string // what the editor leaves, one per time it opens
		answers string
		want    string
		fails   bool
	}{
		"saved":                     {[]string{"log_level: warn\n"}, "", "log_level: warn\n", false},
		"nothing changed":           {[]string{old}, "", old, false},
		"a mistake, corrected":      {[]string{"web: [\n", "log_level: warn\n"}, "\n", "log_level: warn\n", false},
		"a mistake, given up":       {[]string{"web: [\n"}, "n\n", old, true},
		"a mistake, nobody answers": {[]string{"web: [\n"}, "", old, true},
	} {
		path := filepath.Join(t.TempDir(), "config.yaml")
		os.WriteFile(path, []byte(old), 0600)
		n := 0
		err := editConfig(path, func(tmp string) error {
			n++
			return os.WriteFile(tmp, []byte(tc.edits[n-1]), 0600)
		}, strings.NewReader(tc.answers), &strings.Builder{})
		if (err != nil) != tc.fails || n != len(tc.edits) {
			t.Errorf("%s: %v after %d edits", name, err, n)
		}
		if b, _ := os.ReadFile(path); string(b) != tc.want {
			t.Errorf("%s: %q, want %q", name, b, tc.want)
		}
	}

	path := filepath.Join(t.TempDir(), "config.yaml")
	os.WriteFile(path, []byte(old), 0600)
	err := editConfig(path, func(tmp string) error {
		os.WriteFile(path, []byte("log_level: error\n"), 0600) // saved in the web UI meanwhile
		return os.WriteFile(tmp, []byte("log_level: warn\n"), 0600)
	}, strings.NewReader(""), &strings.Builder{})
	if b, _ := os.ReadFile(path); err == nil || string(b) != "log_level: error\n" {
		t.Errorf("a change from the web UI was lost: %v, %q", err, b)
	}
}

// The commands log in with the key in config.yaml.
func TestLocalAPILogsIn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	os.WriteFile(path, []byte("web:\n  secret_key: k\n  auth_password: long enough\n"), 0600)
	t.Setenv("ARGUS_CONFIG", path)
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(middleware.RequireAuth(cfg, handlers.SessionCookie)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"mode":"edit"}`))
	})))
	defer srv.Close()
	a, err := newLocalAPI()
	if err != nil {
		t.Fatal(err)
	}
	a.base = srv.URL
	var got struct{ Mode string }
	if err := a.call("GET", "/api/status", nil, &got); err != nil || got.Mode != "edit" {
		t.Fatalf("%+v, %v", got, err)
	}
	a.cookie = "wrong"
	if err := a.call("GET", "/api/status", nil, &got); err == nil {
		t.Fatal("a wrong login was accepted")
	}
}

func TestPrintLogs(t *testing.T) {
	var out strings.Builder
	in := "data: {\"timestamp\":\"T1\",\"priority\":\"info\",\"message\":\"one\"}\n\n: ping\n\ndata: {\"timestamp\":\"T2\",\"message\":\"two\"}\n\n"
	if err := printLogs(strings.NewReader(in), &out); err != nil || out.String() != "T1 one\nT2 two\n" {
		t.Fatalf("%q, %v", out.String(), err)
	}
}
