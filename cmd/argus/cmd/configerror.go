package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	argus "github.com/ulm0/argus"
	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/logger"
	"github.com/ulm0/argus/internal/platform"
	"github.com/ulm0/argus/internal/services/mode"
)

// waitForConfig runs while config.yaml has an error. Argus uses no other settings: the web UI shows only the error, and
// the car keeps the drives that exist, so a typo does not cost a recording. It returns once the file loads.
func waitForConfig(path string, bad error, webFS fs.FS) error {
	logger.L.WithError(bad).Error("config.yaml has an error: Argus waits until it is fixed")
	if err := keepDrives(path); err != nil {
		logger.L.WithError(err).Warn("drives not presented to the car")
	}
	message := safeError(bad)
	files := http.FileServer(http.FS(webFS))
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Content-Type", "application/json")
			code := http.StatusServiceUnavailable
			if r.URL.Path == "/api/auth/status" {
				code = http.StatusOK
			}
			w.WriteHeader(code)
			_ = json.NewEncoder(w).Encode(map[string]any{"enabled": true, "authenticated": false, "using_default": false,
				"config_error": message, "error": "config.yaml has an error"})
			return
		}
		files.ServeHTTP(w, r)
	})}
	l, err := net.Listen("tcp", ":80")
	if err != nil {
		return fmt.Errorf("%w (and the web UI could not show it: %v)", bad, err)
	}
	go func() { _ = srv.Serve(l) }()
	for {
		time.Sleep(3 * time.Second)
		if _, err := config.Parse(path); err == nil {
			break
		} else if m := safeError(err); m != message {
			// the handler reads message without a lock: hand the new one over with a new server instead
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = srv.Shutdown(ctx)
			cancel()
			return waitForConfig(path, err, webFS)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	logger.L.Info("config.yaml is fixed")
	return nil
}

var (
	quoted = regexp.MustCompile("`[^`]*`")
	kind   = regexp.MustCompile(`cannot unmarshal !!\w+ this value into (\S+)`)
)

// safeError is the error without the file's own text: anyone on the network sees it, and the line may hold a password.
func safeError(err error) string {
	s := quoted.ReplaceAllString(strings.TrimPrefix(strings.TrimPrefix(err.Error(), "config.yaml: "), "yaml: "), "this value")
	s = strings.ReplaceAll(s, "unmarshal errors:\n  ", "")
	return kind.ReplaceAllString(s, "this value is not a $1")
}

// keepDrives presents the drives that exist, with the template's settings for everything else.
func keepDrives(path string) error {
	cfg := &config.Config{ConfigFilePath: path}
	if err := yaml.Unmarshal([]byte(argus.ConfigTemplate), cfg); err != nil {
		return err
	}
	if platform.LinuxKit() {
		cfg.Installation.TargetUser, cfg.Installation.MountDir = imageUser, imageMountDir
	}
	cfg.ComputePaths()
	if !exists(cfg.ImgCamPath) {
		return os.ErrNotExist
	}
	cfg.DiskImages.Part2Enabled = exists(filepath.Join(cfg.GadgetDir, "usb_lightshow.img"))
	cfg.DiskImages.MusicEnabled = exists(filepath.Join(cfg.GadgetDir, "usb_music.img"))
	return mode.NewService(cfg).SwitchToPresent()
}
