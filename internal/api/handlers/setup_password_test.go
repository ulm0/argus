package handlers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ulm0/argus/internal/api/middleware"
	"github.com/ulm0/argus/internal/auth"
	"github.com/ulm0/argus/internal/config"
)

func post(h http.HandlerFunc, body, site string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/", strings.NewReader(body))
	if site != "" {
		r.Header.Set("Sec-Fetch-Site", site)
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func TestFirstPassword(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("web:\n  auth_password: \"\" # blank: asked on the first visit\n  secret_key: old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	h := NewAuthHandler(cfg)
	gate := middleware.RequireAuth(cfg, SessionCookie)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	get := func(cookie string) int {
		r := httptest.NewRequest("GET", "/api/config", nil)
		r.AddCookie(&http.Cookie{Name: SessionCookie, Value: cookie})
		w := httptest.NewRecorder()
		gate.ServeHTTP(w, r)
		return w.Code
	}
	stale := auth.SignSession(cfg.SessionKey(), "admin", time.Now())

	if c := post(h.Login, `{"username":"admin","password":""}`, "").Code; c != http.StatusUnauthorized {
		t.Fatalf("a blank password logged in: %d", c)
	}
	if c := get(stale); c != http.StatusUnauthorized {
		t.Fatalf("an old session works with no password set: %d", c)
	}
	if c := post(h.Setup, `{"password":"short"}`, "").Code; c != http.StatusBadRequest {
		t.Fatalf("short password: %d", c)
	}
	if c := post(h.Setup, `{"password":"long enough"}`, "cross-site").Code; c != http.StatusForbidden {
		t.Fatalf("another site set the password: %d", c)
	}
	w := post(h.Setup, `{"username":"pierre","password":"long enough"}`, "same-origin")
	if w.Code != http.StatusOK || len(w.Result().Cookies()) != 1 {
		t.Fatalf("setup: %d %s", w.Code, w.Body)
	}
	if c := get(w.Result().Cookies()[0].Value); c != http.StatusOK {
		t.Fatalf("not logged in after setting the password: %d", c)
	}
	if c := get(stale); c != http.StatusUnauthorized {
		t.Fatalf("a session from before the reset still works: %d", c)
	}
	if c := post(h.Setup, `{"password":"someone else"}`, "").Code; c != http.StatusConflict {
		t.Fatalf("the password was set twice: %d", c)
	}
	if c := post(h.Login, `{"username":"pierre","password":"long enough"}`, "").Code; c != http.StatusOK {
		t.Fatalf("login: %d", c)
	}
	if b, _ := os.ReadFile(path); !strings.Contains(string(b), "auth_password: long enough # blank") {
		t.Fatalf("the file:\n%s", b)
	}
}
