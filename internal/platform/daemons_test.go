package platform

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSuperviseRestartsAndWaitsForReady(t *testing.T) {
	dir := t.TempDir()
	ready, out := filepath.Join(dir, "ready"), filepath.Join(dir, "runs")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		Supervise(ctx, Daemon{Name: "t", Args: []string{"sh", "-c", "echo x >>" + out}, Ready: exists(ready)},
			10*time.Millisecond)
		close(done)
	}()

	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(out); err == nil {
		t.Fatal("started before Ready")
	}
	os.WriteFile(ready, nil, 0644)
	deadline := time.Now().Add(2 * time.Second)
	for {
		b, _ := os.ReadFile(out)
		if len(b) >= 6 { // three runs: it restarts after each exit
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("runs: %q", b)
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Supervise did not return after cancel")
	}
}
