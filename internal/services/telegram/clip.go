package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	maxVideo   = 49 << 20 // a bot sends at most 50 MB
	cutVideo   = 30 << 20 // what a longer one is cut to: it is in RAM until it is sent
	clipWindow = 30.0     // seconds of a cut clip, half of them before the trigger
)

// The names Tesla's event.json numbers stand for, as they are in the clips' file names. A camera without clips of its own
// (the front has three) or with another name in newer cars has more than one.
var cameraNames = map[int][]string{
	0: {"front"},
	1: {"front"}, // fisheye
	2: {"front"}, // narrow
	3: {"left_repeater"},
	4: {"right_repeater"},
	5: {"left_pillar", "left_b_pillar"},
	6: {"right_pillar", "right_b_pillar"},
	7: {"back"},
	8: {"cabin"},
}

// eventInfo is what event.json and the event's folder name say.
type eventInfo struct {
	at      time.Time // the car's clock, which has no zone
	cameras []string  // the camera that saw it, then the ones to fall back to
}

func readEvent(dir string) eventInfo {
	var ej struct {
		Timestamp string `json:"timestamp"`
		Camera    any    `json:"camera"` // the car writes a string
	}
	if b, err := os.ReadFile(filepath.Join(dir, "event.json")); err == nil {
		_ = json.Unmarshal(b, &ej)
	}
	var info eventInfo
	for _, s := range []struct{ layout, text string }{
		{"2006-01-02T15:04:05", strings.TrimSuffix(ej.Timestamp, "Z")}, {"2006-01-02_15-04-05", filepath.Base(dir)},
	} {
		if t, err := time.Parse(s.layout, s.text); err == nil {
			info.at = t
			break
		}
	}
	if n, err := strconv.Atoi(strings.TrimSpace(fmt.Sprint(ej.Camera))); err == nil {
		info.cameras = append(info.cameras, cameraNames[n]...)
	}
	info.cameras = append(info.cameras, "front", "back")
	return info
}

var clipName = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}_\d{2}-\d{2}-\d{2})-(.+)\.mp4$`)

// clip is the recording of the moment, and how far into it the moment is.
type clip struct {
	path   string
	offset float64
}

// findClip picks the clip that was running when it happened, of the camera that saw it.
func findClip(dir string, info eventInfo) (clip, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return clip{}, err
	}
	for _, camera := range info.cameras {
		var best clip
		for _, e := range entries { // by name, so by time
			m := clipName.FindStringSubmatch(e.Name())
			if m == nil || m[2] != camera {
				continue
			}
			start, err := time.Parse("2006-01-02_15-04-05", m[1])
			if err != nil || (best.path != "" && start.After(info.at)) {
				continue
			}
			best = clip{filepath.Join(dir, e.Name()), max(0, info.at.Sub(start).Seconds())}
		}
		if best.path != "" {
			return best, nil
		}
	}
	return clip{}, errors.New("the event has no clips")
}

func countCameras(dir string) int {
	seen := map[string]bool{}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if m := clipName.FindStringSubmatch(e.Name()); m != nil {
			seen[m[2]] = true
		}
	}
	return len(seen)
}

// media is what goes with an alert.
type media struct {
	path  string
	photo bool
	temp  bool
}

func (m media) discard() {
	if m.temp {
		_ = os.Remove(m.path)
	}
}

// prepare makes what the quality asks for: hd is the clip as the car recorded it, cut around the moment if it is over
// the limit; sd is a small version of that cut; thumbnail is a picture of the moment.
func prepare(ctx context.Context, c clip, quality, tmpDir string) (media, error) {
	length, err := duration(ctx, c.path)
	if err != nil {
		return media{}, err // still being copied, or encrypted
	}
	c.offset = min(c.offset, max(0, length-1))
	start := max(0, min(c.offset-clipWindow/2, length-clipWindow))

	switch quality {
	case "thumbnail":
		out := filepath.Join(tmpDir, "telegram.jpg")
		err := ffmpeg(ctx, time.Minute, "-ss", seconds(c.offset), "-i", c.path, "-frames:v", "1", "-vf", "scale='min(1280,iw)':-2", "-q:v", "4", out)
		return media{out, true, true}, err
	case "sd":
		out := filepath.Join(tmpDir, "telegram.mp4")
		err := ffmpeg(ctx, 10*time.Minute, "-ss", seconds(start), "-i", c.path, "-t", seconds(clipWindow), "-an",
			"-vf", "scale=640:-2,fps=15", "-c:v", "libx264", "-preset", "ultrafast", "-crf", "28", "-pix_fmt", "yuv420p",
			"-threads", "2", "-movflags", "+faststart", out)
		return media{out, false, true}, err
	}
	fi, err := os.Stat(c.path)
	if err != nil {
		return media{}, err
	}
	if fi.Size() <= maxVideo {
		return media{path: c.path}, nil
	}
	window := min(clipWindow, length*float64(cutVideo)/float64(fi.Size()))
	start = max(0, min(c.offset-window/2, length-window))
	out := filepath.Join(tmpDir, "telegram.mp4")
	if err := ffmpeg(ctx, 2*time.Minute, "-ss", seconds(start), "-i", c.path, "-t", seconds(window), "-c", "copy", "-movflags", "+faststart", out); err != nil {
		return media{}, err
	}
	if fi, err := os.Stat(out); err != nil || fi.Size() > maxVideo {
		_ = os.Remove(out)
		return media{}, errors.New("the clip is too big for Telegram even when it is cut")
	}
	return media{out, false, true}, nil
}

func seconds(f float64) string { return strconv.FormatFloat(f, 'f', 2, 64) }

func duration(ctx context.Context, path string) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", path).Output()
	if err != nil {
		return 0, fmt.Errorf("the clip cannot be read (still being written, or encrypted): %w", err)
	}
	d, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || d <= 0 {
		return 0, errors.New("the clip has no length")
	}
	return d, nil
}

// ffmpeg runs at a low priority: the car is recording meanwhile. The last argument is the file it makes.
func ffmpeg(ctx context.Context, limit time.Duration, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	var stderr strings.Builder
	cmd := exec.CommandContext(ctx, "ffmpeg", append([]string{"-nostdin", "-v", "error", "-y"}, args...)...)
	cmd.Stderr = &stderr
	err := cmd.Start()
	if err == nil {
		_ = syscall.Setpriority(syscall.PRIO_PROCESS, cmd.Process.Pid, 10)
		err = cmd.Wait()
	}
	if err != nil {
		_ = os.Remove(args[len(args)-1])
		return fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}
