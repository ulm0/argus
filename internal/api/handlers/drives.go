package handlers

import (
	"encoding/json"
	"net/http"
	"os"
	"sync"

	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/logger"
)

// Drives is what cmd knows about making the drive images.
type Drives struct {
	Check    func() error // the sizes in the config are valid and fit
	Differ   func() bool  // the drives are not what the config asks for
	Recreate func() error // makes them again, erasing them
}

// DrivesHandler shows the drives' sizes and changes them. A change erases every drive, so it only happens on request.
type DrivesHandler struct {
	cfg    *config.Config
	drives Drives

	mu   sync.Mutex
	busy bool
	err  string
}

func NewDrivesHandler(cfg *config.Config, d Drives) *DrivesHandler {
	return &DrivesHandler{cfg: cfg, drives: d}
}

type driveSettings struct {
	ShowSize     string `json:"show_size"`  // setup.part2_size; empty: Argus chooses
	MusicSize    string `json:"music_size"` // setup.part3_size
	ShowEnabled  bool   `json:"show_enabled"`
	MusicEnabled bool   `json:"music_enabled"`
}

// Status is the sizes in the config, the drives as they are, and whether they differ.
func (h *DrivesHandler) Status(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	busy, failed := h.busy, h.err
	h.mu.Unlock()
	size := func(path string) int64 {
		if fi, err := os.Stat(path); err == nil {
			return fi.Size()
		}
		return 0
	}
	resp := map[string]any{
		"settings":   h.settings(),
		"cam_bytes":  size(h.cfg.ImgCamPath),
		"show_bytes": size(h.cfg.ImgLightshow), "music_bytes": size(h.cfg.ImgMusicPath),
		"differ": !busy && h.drives.Differ(), "busy": busy, "error": failed,
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *DrivesHandler) settings() driveSettings {
	return driveSettings{h.cfg.Setup.Part2Size, h.cfg.Setup.Part3Size, h.cfg.DiskImages.Part2Enabled, h.cfg.DiskImages.MusicEnabled}
}

func (h *DrivesHandler) apply(s driveSettings) {
	h.cfg.Setup.Part2Size, h.cfg.Setup.Part3Size = s.ShowSize, s.MusicSize
	h.cfg.DiskImages.Part2Enabled, h.cfg.DiskImages.MusicEnabled = s.ShowEnabled, s.MusicEnabled
}

// Recreate saves the settings and makes every drive again. The body must say "erase": true.
func (h *DrivesHandler) Recreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		driveSettings
		Erase bool `json:"erase"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !req.Erase {
		writeJSONError(w, http.StatusBadRequest, "changing the drives erases them: confirm it with erase")
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.busy {
		writeJSONError(w, http.StatusConflict, "the drives are being made already")
		return
	}
	old := h.settings()
	h.apply(req.driveSettings)
	if err := h.drives.Check(); err != nil {
		h.apply(old)
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.cfg.Save(); err != nil {
		h.apply(old)
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.busy, h.err = true, ""
	go func() {
		err := h.drives.Recreate()
		h.mu.Lock()
		defer h.mu.Unlock()
		h.busy = false
		if err != nil {
			h.err = err.Error()
			logger.L.WithError(err).Error("drives not made again")
		}
	}()
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "ok"})
}
