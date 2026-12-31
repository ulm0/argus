package telegram

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/logger"
)

// maxConcurrentEvents limits how many sentry event goroutines run simultaneously.
// On a single-core Pi Zero, more than a few concurrent goroutines just cause context switching overhead.
const maxConcurrentEvents = 3

// SentryWatcher watches for new Sentry Mode and Saved Clip events using polling.
// On Linux with inotify (via fsnotify), this would be event-driven.
// For portability, we use a polling approach that checks for new directories.
type SentryWatcher struct {
	cfg        *config.Config
	callback   func(SentryEvent)
	wanted     func() bool     // nil: always; while it says no, the drive is not read
	seenSentry map[string]bool // nil until SentryClips is first read
	seenSaved  map[string]bool
	stopCh     chan struct{}
	stopOnce   sync.Once
	sem        chan struct{}
}

func NewSentryWatcher(cfg *config.Config, callback func(SentryEvent)) *SentryWatcher {
	return &SentryWatcher{
		cfg:      cfg,
		callback: callback,
		stopCh:   make(chan struct{}),
		sem:      make(chan struct{}, maxConcurrentEvents),
	}
}

// Start begins polling for new Sentry and Saved Clip events.
func (w *SentryWatcher) Start(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-w.stopCh:
			return
		case <-ticker.C:
			if w.wanted != nil && !w.wanted() {
				w.seenSentry, w.seenSaved = nil, nil // what happens meanwhile is old when it is on again
				continue
			}
			w.seenSentry = w.checkDir(ctx, w.sentryPath(), w.seenSentry, "sentry")
			w.seenSaved = w.checkDir(ctx, w.savedPath(), w.seenSaved, "saved")
		}
	}
}

// Stop halts the watcher. Safe to call multiple times.
func (w *SentryWatcher) Stop() {
	w.stopOnce.Do(func() { close(w.stopCh) })
}

func (w *SentryWatcher) clipPath(folder string) string {
	for _, ro := range []bool{true, false} {
		base := w.cfg.MountPath("part1", ro)
		p := filepath.Join(base, "TeslaCam", folder)
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			return p
		}
	}
	return ""
}

func (w *SentryWatcher) sentryPath() string { return w.clipPath("SentryClips") }
func (w *SentryWatcher) savedPath() string  { return w.clipPath("SavedClips") }

// checkDir calls back for each event in dir that is not in seen, and returns the updated seen. The first time dir can be
// read (seen is nil) its events are old: they are only recorded. That is not at start: the drive is mounted later in
// the boot, and recording none then would alert for every old event on each boot.
func (w *SentryWatcher) checkDir(ctx context.Context, dir string, seen map[string]bool, eventType string) map[string]bool {
	if dir == "" {
		return seen
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return seen
	}
	first := seen == nil
	if first {
		seen = make(map[string]bool)
	}

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}

		name := e.Name()
		if seen[name] {
			continue
		}

		seen[name] = true
		if first {
			continue
		}

		// Process each new event concurrently but bounded by the semaphore so we
		// never flood the single-core Pi Zero with unbounded goroutines.
		go func(eventName string) {
			// Acquire semaphore slot, honouring shutdown signals.
			select {
			case w.sem <- struct{}{}:
			case <-ctx.Done():
				return
			case <-w.stopCh:
				return
			}
			defer func() { <-w.sem }()

			// Wait for the event to be fully written.
			select {
			case <-time.After(5 * time.Second):
			case <-ctx.Done():
				return
			case <-w.stopCh:
				return
			}

			// Tesla creates the event directory (event.json) first and copies the
			// .mp4 clips in afterwards; they may not exist yet at the 5s mark. The
			// dir is already marked seen, so the poll loop won't respawn us — retry
			// here until videos appear or a deadline passes, otherwise the alert is
			// lost forever. (seen[] stays owned by the poll goroutine → no race.)
			eventDir := filepath.Join(dir, eventName)
			deadline := time.Now().Add(3 * time.Minute)
			for {
				videos := w.findVideos(eventDir)
				if len(videos) > 0 {
					w.callback(SentryEvent{
						EventDir:  eventDir,
						EventName: eventName,
						Timestamp: time.Now(),
						Videos:    videos,
						Type:      eventType,
					})
					return
				}
				if time.Now().After(deadline) {
					logger.L.WithField("event", eventName).Warn("Telegram: no videos found for event before deadline, dropping")
					return
				}
				select {
				case <-time.After(10 * time.Second):
				case <-ctx.Done():
					return
				case <-w.stopCh:
					return
				}
			}
		}(name)
	}
	return seen
}

func (w *SentryWatcher) findVideos(eventDir string) []string {
	entries, err := os.ReadDir(eventDir)
	if err != nil {
		return nil
	}

	var videos []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext == ".mp4" {
			videos = append(videos, filepath.Join(eventDir, e.Name()))
		}
	}
	return videos
}
