package cmd

import (
	"testing"
	"time"

	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/slots"
	"github.com/ulm0/argus/internal/updater"
)

func TestInWindow(t *testing.T) {
	for _, tc := range []struct {
		start, end, at string
		want           bool
	}{
		{"", "", "12:00", true},
		{"03:00", "05:00", "02:59", false}, {"03:00", "05:00", "03:00", true}, {"03:00", "05:00", "05:00", false},
		{"23:00", "02:00", "23:30", true}, {"23:00", "02:00", "01:59", true}, {"23:00", "02:00", "12:00", false},
		{"03:00", "", "04:00", false}, {"3 am", "5 am", "04:00", false}, // a mistake in the file never means any time
	} {
		at, _ := time.Parse("15:04", tc.at)
		if got := inWindow(at, tc.start, tc.end); got != tc.want {
			t.Errorf("%s in %q-%q: %v", tc.at, tc.start, tc.end, got)
		}
	}
}

func TestUpdateLoop(t *testing.T) {
	cfg := &config.Config{Update: config.UpdateConfig{CheckIntervalHours: 24, Channel: "stable"}}
	checks, installs, answers, online := 0, 0, true, false
	var st slots.Status
	l := &updateLoop{cfg: cfg,
		online:  func() bool { return online },
		check:   func() bool { checks++; return answers },
		pending: func() *updater.Release { return &updater.Release{Version: "v2.0.0"} },
		install: func(*updater.Release) error { installs++; return nil },
		status:  func() slots.Status { return st },
	}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	run := func(d time.Duration) { // a tick a minute, as in the real loop
		for end := now.Add(d); now.Before(end); now = now.Add(time.Minute) {
			l.tick(now)
		}
	}
	expect := func(what string, c, i int) {
		t.Helper()
		if checks != c || installs != i {
			t.Fatalf("%s: %d checks and %d installs, want %d and %d", what, checks, installs, c, i)
		}
	}
	run(time.Hour)
	expect("offline", 0, 0)
	online = true
	run(23 * time.Hour)
	expect("first day", 1, 0)
	run(2 * time.Hour)
	expect("next day", 2, 0)
	cfg.Update.Channel = "beta"
	run(time.Minute)
	expect("another channel", 3, 0)
	answers, l.next = false, now
	run(2 * time.Hour)
	expect("no answer: each hour", 5, 0)

	off := false
	cfg.Update.CheckOnStartup = &off
	cfg.Update.AutoUpdate, cfg.Update.WindowStart, cfg.Update.WindowEnd = true, "03:00", "04:00"
	now = time.Date(2027, 1, 3, 5, 0, 0, 0, time.UTC)
	run(22 * time.Hour)
	expect("outside the window", 5, 0)
	run(24 * time.Hour)
	expect("in the window", 5, 1)
	st.Phase = "download"
	run(24 * time.Hour)
	expect("one is running", 5, 1)
	st = slots.Status{Last: &slots.Last{Version: "2.0.0", OK: false}}
	run(72 * time.Hour)
	expect("it did not work here", 5, 1)
}
