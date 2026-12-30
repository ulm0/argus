package telegram

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The drive is mounted after the watcher starts: what is on it then is old, and only later events alert.
func TestOldEventsDoNotAlert(t *testing.T) {
	got := make(chan string, 2)
	w := NewSentryWatcher(nil, func(e SentryEvent) { got <- e.EventName })
	event := func(dir, name string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name, "2026-01-01_00-00-00-front.mp4"), []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(t.TempDir(), "SentryClips")

	seen := w.checkDir(context.Background(), dir, nil, "sentry") // not mounted yet
	event(dir, "old")
	seen = w.checkDir(context.Background(), dir, seen, "sentry")
	event(dir, "new")
	w.checkDir(context.Background(), dir, seen, "sentry")

	select {
	case name := <-got:
		if name != "new" {
			t.Fatalf("alerted for %q", name)
		}
	case <-time.After(10 * time.Second): // checkDir waits 5 s for the event to be written
		t.Fatal("no alert for the new event")
	}
	select {
	case name := <-got:
		t.Fatalf("also alerted for %q", name)
	case <-time.After(500 * time.Millisecond):
	}
}
