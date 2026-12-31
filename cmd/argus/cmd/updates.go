package cmd

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ulm0/argus/internal/api/handlers"
	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/logger"
	"github.com/ulm0/argus/internal/platform"
	"github.com/ulm0/argus/internal/services/telegram"
	"github.com/ulm0/argus/internal/slots"
	"github.com/ulm0/argus/internal/updater"
)

// updateRetry is the wait after a check without an answer, or an automatic install that stopped. A new release also has
// no file for this device for some minutes, while it builds.
const updateRetry = time.Hour

// updateLoop looks for new versions, and installs them if the owner turned that on.
type updateLoop struct {
	cfg     *config.Config
	online  func() bool
	check   func() bool // whether it got an answer
	pending func() *updater.Release
	install func(*updater.Release) error
	status  func() slots.Status

	next    time.Time // of the check
	channel string    // of the last check
	tried   string    // the version it last installed by itself, and when
	triedAt time.Time
}

func startUpdateLoop(ctx context.Context, cfg *config.Config, h *handlers.UpdateHandler) {
	l := &updateLoop{cfg: cfg, online: updater.IsOnline, check: func() bool { return checkForUpdate(cfg) },
		pending: updater.GetPendingRelease, install: h.Begin, status: h.InstallStatus}
	go func() {
		for {
			l.tick(time.Now())
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Minute):
			}
		}
	}()
}

func (l *updateLoop) tick(now time.Time) {
	c := l.cfg.Update
	if l.cfg.CheckUpdateOnStartup() && (!now.Before(l.next) || c.Channel != l.channel) && l.online() {
		l.channel = c.Channel
		if l.check() {
			l.next = now.Add(time.Duration(c.CheckIntervalHours) * time.Hour)
		} else {
			l.next = now.Add(updateRetry)
		}
	}

	r := l.pending()
	if !c.AutoUpdate || r == nil || !inWindow(now, c.WindowStart, c.WindowEnd) {
		return
	}
	st := l.status()
	if st.Phase != "" {
		return
	}
	// one that did not work here is not tried again by itself: each try writes the card and restarts the Pi
	if last := st.Last; last != nil && !last.OK && strings.TrimPrefix(last.Version, "v") == strings.TrimPrefix(r.Version, "v") {
		return
	}
	if l.tried == r.Version && now.Sub(l.triedAt) < updateRetry {
		return
	}
	l.tried, l.triedAt = r.Version, now
	logger.L.WithField("version", r.Version).Info("installing the update by itself")
	if err := l.install(r); err != nil {
		logger.L.WithError(err).Warn("automatic update not started")
	}
}

// inWindow says whether t is between two times of the day ("03:00"), also across midnight. Empty is any time.
func inWindow(t time.Time, start, end string) bool {
	a, errA := time.Parse("15:04", start)
	b, errB := time.Parse("15:04", end)
	if errA != nil || errB != nil {
		return start == "" && end == ""
	}
	from, to, at := a.Hour()*60+a.Minute(), b.Hour()*60+b.Minute(), t.Hour()*60+t.Minute()
	if from < to {
		return from <= at && at < to
	}
	return at >= from || at < to
}

// checkForUpdate asks GitHub for a newer version, and tells about it once in the log and on Telegram. It says whether it
// got an answer.
func checkForUpdate(cfg *config.Config) (ok bool) {
	known := updater.GetPendingRelease()
	release, err := updater.Check(Version, cfg.Update.Channel)
	if err != nil {
		logger.L.WithError(err).Warn("update check failed")
		return false
	}
	if release == nil || known != nil && known.Version == release.Version {
		return true
	}

	how := "Install it from Settings, System, or with `argus upgrade`."
	if !platform.LinuxKit() {
		how = "Install it from Settings, System, or with `sudo argus upgrade`."
	}
	if cfg.Update.AutoUpdate {
		how = "Argus installs it by itself."
		if cfg.Update.WindowStart != "" {
			how = fmt.Sprintf("Argus installs it by itself between %s and %s.", cfg.Update.WindowStart, cfg.Update.WindowEnd)
		}
	}
	logger.L.WithField("latest", release.Version).WithField("current", Version).Info("new Argus version available. " + how)
	if cfg.Telegram.Enabled {
		msg := fmt.Sprintf("New Argus version available: %s (current: %s). %s", release.Version, Version, how)
		if err := telegram.NewService(cfg).NotifyText(msg); err != nil {
			logger.L.WithError(err).Warn("Telegram update notification failed")
		}
	}
	return true
}
