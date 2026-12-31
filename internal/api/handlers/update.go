package handlers

import (
	"context"
	"errors"
	"net/http"
	"os/exec"
	"sync"
	"time"

	"github.com/ulm0/argus/internal/logger"
	"github.com/ulm0/argus/internal/platform"
	"github.com/ulm0/argus/internal/slots"
	"github.com/ulm0/argus/internal/updater"
)

// UpdateHandler handles update-related API endpoints.
type UpdateHandler struct {
	slots *slots.Updater // the LinuxKit image's; nil elsewhere, and when unavailable says why
	// unavailable is why this image cannot update in place, or nil
	unavailable error

	// Raspberry Pi OS: the binary is replaced
	mu     sync.Mutex
	binary slots.Status
}

// NewUpdateHandler takes the image's updater, or why there is none.
func NewUpdateHandler(u *slots.Updater, unavailable error) *UpdateHandler {
	return &UpdateHandler{slots: u, unavailable: unavailable}
}

type updateStatusResponse struct {
	Current         string       `json:"current"`
	Latest          string       `json:"latest,omitempty"`
	UpdateAvailable bool         `json:"update_available"`
	PublishedAt     string       `json:"published_at,omitempty"`
	CheckedAt       string       `json:"checked_at,omitempty"` // when GitHub was last asked
	Install         installState `json:"install"`
	// CardImage is the LinuxKit image, which installs only when asked: the restart interrupts the recording.
	CardImage bool `json:"card_image"`
}

type installState struct {
	Unavailable string `json:"unavailable,omitempty"`
	slots.Status
}

// Status returns the current and latest known version, and how an install is going.
func (h *UpdateHandler) Status(w http.ResponseWriter, r *http.Request) {
	resp := updateStatusResponse{Current: currentVersion()}
	if release := updater.GetPendingRelease(); release != nil {
		resp.Latest = release.Version
		resp.UpdateAvailable = true
		resp.PublishedAt = release.PublishedAt.Format("2006-01-02")
	}
	if t := updater.CheckedAt(); !t.IsZero() {
		resp.CheckedAt = t.UTC().Format(time.RFC3339)
	}
	resp.CardImage = platform.LinuxKit()
	switch {
	case h.slots != nil:
		resp.Install.Status = h.slots.Status()
	case h.unavailable != nil:
		resp.Install.Unavailable = h.unavailable.Error()
	default:
		h.mu.Lock()
		resp.Install.Status = h.binary
		h.mu.Unlock()
	}
	writeJSON(w, http.StatusOK, resp)
}

// Check asks GitHub for a newer release now, and answers as Status does.
func (h *UpdateHandler) Check(w http.ResponseWriter, r *http.Request) {
	if _, err := updater.Check(currentVersion()); err != nil {
		writeJSONError(w, http.StatusBadGateway, "Argus could not check for updates: "+err.Error())
		return
	}
	h.Status(w, r)
}

// Install starts installing the latest release, or the one named by ?tag= (a test version). Argus restarts when it is
// there; Status follows it.
func (h *UpdateHandler) Install(w http.ResponseWriter, r *http.Request) {
	if h.unavailable != nil {
		writeJSONError(w, http.StatusConflict, h.unavailable.Error())
		return
	}
	var release *updater.Release
	var err error
	if tag := r.URL.Query().Get("tag"); tag != "" {
		release, err = updater.ByTag(tag, currentVersion())
	} else {
		release, err = updater.CheckLatest(currentVersion())
	}
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	if release == nil {
		writeJSONError(w, http.StatusConflict, "Argus is already up to date")
		return
	}
	if h.slots == nil {
		if !h.replaceBinary(release) {
			writeJSONError(w, http.StatusConflict, slots.ErrBusy.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "ok", "version": release.Version})
		return
	}
	// not the request's context: the install goes on after the answer
	if err := h.slots.Install(context.WithoutCancel(r.Context()), release.Version, release.DownloadURL); err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, slots.ErrBusy) {
			code = http.StatusConflict
		}
		writeJSONError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "ok", "version": release.Version})
}

// replaceBinary installs a release on Raspberry Pi OS as argus upgrade does, in the background.
func (h *UpdateHandler) replaceBinary(release *updater.Release) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.binary.Phase != "" {
		return false
	}
	h.binary = slots.Status{Phase: "download"}
	set := func(s slots.Status) {
		h.mu.Lock()
		h.binary = s
		h.mu.Unlock()
	}
	go func() {
		if err := updater.Replace(release); err != nil {
			logger.L.WithError(err).Error("update not installed")
			set(slots.Status{Error: err.Error()})
			return
		}
		set(slots.Status{Phase: "restart"})
		// the new binary brings its own service file
		if out, err := exec.Command("/usr/local/bin/argus", "refresh-service").CombinedOutput(); err != nil {
			logger.L.WithError(err).WithField("output", string(out)).Warn("service file not refreshed")
		}
		// systemd does the restart: this process ends in the middle of it
		if err := exec.Command("systemctl", "restart", "--no-block", "argus.service").Run(); err != nil {
			set(slots.Status{Error: "installed, but Argus did not restart: " + err.Error()})
		}
	}()
	return true
}

// currentVersion reads the version from the cmd package at runtime.
// It falls back to "dev" if not set.
var currentVersionFn func() string

func currentVersion() string {
	if currentVersionFn != nil {
		return currentVersionFn()
	}
	return "dev"
}

// SetVersionProvider wires the version string from the cmd package into this handler.
func SetVersionProvider(fn func() string) {
	currentVersionFn = fn
}
