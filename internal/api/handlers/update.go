package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/ulm0/argus/internal/platform"
	"github.com/ulm0/argus/internal/slots"
	"github.com/ulm0/argus/internal/updater"
)

// UpdateHandler handles update-related API endpoints.
type UpdateHandler struct {
	slots *slots.Updater // the LinuxKit image's; nil elsewhere, and when unavailable says why
	// unavailable is why this image cannot update in place, or nil
	unavailable error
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
	Image           *imageUpdate `json:"image,omitempty"` // only on the LinuxKit image, which installs from the web UI
}

type imageUpdate struct {
	Unavailable string `json:"unavailable,omitempty"`
	slots.Status
}

// Status returns the current and latest known version, and on the image how an install is going.
func (h *UpdateHandler) Status(w http.ResponseWriter, r *http.Request) {
	resp := updateStatusResponse{Current: currentVersion()}
	if release := updater.GetPendingRelease(); release != nil {
		resp.Latest = release.Version
		resp.UpdateAvailable = true
		resp.PublishedAt = release.PublishedAt.Format("2006-01-02")
	}
	if platform.LinuxKit() {
		resp.Image = &imageUpdate{}
		if h.slots != nil {
			resp.Image.Status = h.slots.Status()
		} else if h.unavailable != nil {
			resp.Image.Unavailable = h.unavailable.Error()
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// Install starts installing the latest release on the image, or the one named by ?tag= (a test image). The device restarts when it is written; Status follows it.
func (h *UpdateHandler) Install(w http.ResponseWriter, r *http.Request) {
	if h.slots == nil {
		msg := "updates from the web UI are only available on the Argus card image"
		if h.unavailable != nil {
			msg = h.unavailable.Error()
		}
		writeJSONError(w, http.StatusConflict, msg)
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
