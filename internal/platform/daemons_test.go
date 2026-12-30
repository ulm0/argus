package platform

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// waitFor polls cond for up to 3 s.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); !cond(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s", what)
		}
	}
}

func runs(path string) int {
	b, _ := os.ReadFile(path)
	return strings.Count(string(b), "x")
}

func TestDaemonWaitsForReadyAndRestarts(t *testing.T) {
	dir := t.TempDir()
	ready, out := filepath.Join(dir, "ready"), filepath.Join(dir, "runs")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	StartDaemons(ctx, []Daemon{{Name: "t-ready", Args: []string{"sh", "-c", "echo x >>" + out},
		Ready: exists(ready)}}, 10*time.Millisecond)

	time.Sleep(50 * time.Millisecond)
	if runs(out) != 0 {
		t.Fatal("started before Ready")
	}
	os.WriteFile(ready, nil, 0644)
	waitFor(t, "three runs (restarted after each exit)", func() bool { return runs(out) >= 3 })
}

func TestManualDaemonStartStop(t *testing.T) {
	out := filepath.Join(t.TempDir(), "runs")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	StartDaemons(ctx, []Daemon{{Name: "t-manual", Args: []string{"sh", "-c", "echo x >>" + out + "; exec sleep 60"},
		Manual: true}}, time.Hour)

	time.Sleep(50 * time.Millisecond)
	if runs(out) != 0 {
		t.Fatal("a manual daemon started on its own")
	}
	if err := Service("start", "t-manual"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "started", func() bool { return runs(out) == 1 })
	if err := Service("start", "t-manual"); err != nil { // already on: no second copy
		t.Fatal(err)
	}
	if err := Service("stop", "t-manual"); err != nil {
		t.Fatal(err)
	}
	daemons["t-manual"].mu.Lock()
	running := daemons["t-manual"].cmd != nil
	daemons["t-manual"].mu.Unlock()
	if running {
		t.Fatal("still running after stop")
	}
	if runs(out) != 1 {
		t.Fatalf("runs = %d, want 1", runs(out))
	}
	if err := Service("stop", "t-manual"); err != nil { // already off
		t.Fatal(err)
	}
	if err := Service("start", "nope"); err == nil {
		t.Error("an unknown daemon was accepted")
	}
}

// smbd and nmbd signal their process group when they stop: it must not be Argus's.
func TestDaemonHasItsOwnProcessGroup(t *testing.T) {
	out := filepath.Join(t.TempDir(), "runs")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	StartDaemons(ctx, []Daemon{{Name: "t-group", Args: []string{"sh", "-c", "echo x >>" + out + "; exec sleep 60"}}}, time.Hour)
	waitFor(t, "started", func() bool { return runs(out) == 1 })

	daemons["t-group"].mu.Lock()
	pid := daemons["t-group"].cmd.Process.Pid
	daemons["t-group"].mu.Unlock()
	if pgid, err := syscall.Getpgid(pid); err != nil || pgid != pid {
		t.Fatalf("process group = %d, %v, want its own (%d)", pgid, err, pid)
	}
}
