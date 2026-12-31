package updater

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChannelsAndForce(t *testing.T) {
	rel := func(tag string, more string) string {
		return fmt.Sprintf(`{"tag_name":%q%s,"assets":[{"name":%q,"browser_download_url":"http://x/%s"}]}`, tag, more, assetNameForArch(tag), tag)
	}
	stable, old, beta := rel("v0.9.0", ""), rel("v0.10.0", `,"prerelease":true`), rel("v0.10.1", `,"prerelease":true`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := strings.TrimPrefix(r.URL.Path, "/repos/ulm0/argus/releases"); p {
		case "/latest":
			fmt.Fprint(w, stable)
		case "/tags/v0.10.0":
			fmt.Fprint(w, old)
		case "":
			fmt.Fprintf(w, "[%s,%s,%s,%s,%s]", rel("zero2w-test-99", ""), rel("v0.99.0", `,"draft":true`), old, beta, stable)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	apiBase = srv.URL
	defer func() { apiBase = githubAPI }()

	for _, tc := range []struct{ current, channel, latest, forced string }{
		{"0.8.0", "stable", "v0.9.0", "v0.9.0"},
		{"0.8.0", "beta", "v0.10.1", "v0.10.1"},
		{"0.10.0", "beta", "v0.10.1", "v0.10.1"},
		{"0.10.0", "stable", "", "v0.10.0"}, // never back to an older one
	} {
		r, err := CheckLatest(tc.current, tc.channel)
		if got := version(r); err != nil || got != tc.latest {
			t.Errorf("%s on %s: %q, %v; want %q", tc.current, tc.channel, got, err, tc.latest)
		}
		r, err = Force(tc.current, tc.channel)
		if got := version(r); err != nil || got != tc.forced {
			t.Errorf("%s on %s, forced: %q, %v; want %q", tc.current, tc.channel, got, err, tc.forced)
		}
	}
}

func version(r *Release) string {
	if r == nil {
		return ""
	}
	return r.Version
}
