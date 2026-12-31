package telegram

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ulm0/argus/internal/config"
)

type received struct {
	method, chat, text, file string
	size                     int
	saved                    string // the uploaded file
}

// fakeTelegram answers as the Bot API does.
type fakeTelegram struct {
	mu   sync.Mutex
	got  []received
	fail map[string]int // method: the status to answer with
}

func (f *fakeTelegram) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	method := filepath.Base(r.URL.Path)
	if !strings.HasPrefix(r.URL.Path, "/bot123:abc/") {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"ok":false,"error_code":401,"description":"Unauthorized"}`))
		return
	}
	if code := f.fail[method]; code != 0 {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`{"ok":false,"description":"no"}`))
		return
	}
	g := received{method: method}
	if method == "sendMessage" {
		var m map[string]string
		_ = json.NewDecoder(r.Body).Decode(&m)
		g.chat, g.text = m["chat_id"], m["text"]
	} else {
		field := strings.ToLower(strings.TrimPrefix(method, "send"))
		file, h, err := r.FormFile(field)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		b, _ := io.ReadAll(file)
		tmp, _ := os.CreateTemp("", "got")
		_, _ = tmp.Write(b)
		_ = tmp.Close()
		g.chat, g.text, g.file, g.size, g.saved = r.FormValue("chat_id"), r.FormValue("caption"), h.Filename, len(b), tmp.Name()
	}
	f.got = append(f.got, g)
	_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
}

func setup(t *testing.T) (*Service, *fakeTelegram, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	mnt := t.TempDir()
	if err := os.WriteFile(path, []byte("installation:\n  mount_dir: "+mnt+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeTelegram{fail: map[string]int{}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	s := NewService(cfg)
	s.api, s.clipWait, s.tmpDir = srv.URL, 0, t.TempDir()
	if err := s.Configure("123:abc", " 42 ", "queue", "hd"); err != nil {
		t.Fatal(err)
	}
	return s, fake, filepath.Join(cfg.MountPath("part1", true), "TeslaCam", "SentryClips")
}

func needFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no ffmpeg")
	}
}

// makeEvent is an event as the car writes it: ten one-minute clips up to the trigger, at 12:09:20, seen by the left camera.
func makeEvent(t *testing.T, root string, bitrate string) SentryEvent {
	t.Helper()
	dir := filepath.Join(root, "2026-12-30_12-09-30")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "event.json"), []byte(`{"timestamp":"2026-12-30T12:09:20","city":"Santiago","est_lat":"-33.4","reason":"sentry_aware_object_detection","camera":"3"}`), 0644)
	for _, c := range []struct{ start, camera, color string }{
		{"12-00-00", "front", "red"}, {"12-00-00", "left_repeater", "red"}, {"12-08-30", "front", "white"}, {"12-08-30", "left_repeater", "blue"},
	} {
		args := []string{"-v", "error", "-y", "-f", "lavfi", "-i", "color=" + c.color + ":s=1280x960:r=24:d=60"}
		if bitrate != "" {
			args = append(args, "-vf", "noise=alls=100:allf=t", "-b:v", bitrate, "-minrate", bitrate, "-maxrate", bitrate, "-bufsize", bitrate)
		}
		args = append(args, "-c:v", "libx264", "-preset", "ultrafast", "-g", "24", filepath.Join(dir, "2026-12-30_"+c.start+"-"+c.camera+".mp4"))
		if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	return SentryEvent{EventDir: dir, EventName: filepath.Base(dir), Timestamp: time.Now(), Type: "sentry"}
}

func probe(t *testing.T, path, entry string) string {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v", "-show_entries", entry, "-of", "csv=p=0", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func TestAlertInEachQuality(t *testing.T) {
	needFFmpeg(t)
	s, fake, root := setup(t)
	e := makeEvent(t, root, "")
	for quality, want := range map[string]struct{ method, size string }{
		"hd": {"sendVideo", "1280,960"}, "sd": {"sendVideo", "640,480"}, "thumbnail": {"sendPhoto", "1280,960"},
	} {
		fake.got = nil
		_ = s.Configure("", "", "", quality)
		s.onSentryEvent(e)
		s.drainQueue(context.Background())
		if len(fake.got) != 2 {
			t.Fatalf("%s: %+v, last error %q", quality, fake.got, s.lastErr)
		}
		text, m := fake.got[0], fake.got[1]
		if text.chat != "42" || !strings.Contains(text.text, "2026-12-30 12:09:20") || !strings.Contains(text.text, "2 cameras") {
			t.Errorf("%s: message %+v", quality, text)
		}
		if m.method != want.method || m.chat != "42" || probe(t, m.saved, "stream=width,height") != want.size {
			t.Errorf("%s: %+v is %s", quality, m, probe(t, m.saved, "stream=width,height"))
		}
		if quality == "hd" && m.file != "2026-12-30_12-08-30-left_repeater.mp4" {
			t.Errorf("sent %s, not the camera and the minute of the event", m.file)
		}
		if left, _ := filepath.Glob(filepath.Join(s.tmpDir, "*")); len(left) != 0 {
			t.Errorf("%s: left behind %v", quality, left)
		}
	}
}

func TestBigClipIsCutAroundTheMoment(t *testing.T) {
	needFFmpeg(t)
	s, fake, root := setup(t)
	e := makeEvent(t, root, "10M") // 75 MB a minute
	s.onSentryEvent(e)
	s.drainQueue(context.Background())
	if len(fake.got) != 2 || fake.got[1].method != "sendVideo" {
		t.Fatalf("%+v, last error %q", fake.got, s.lastErr)
	}
	if n := fake.got[1].size; n > 50<<20 || n < 10<<20 {
		t.Errorf("sent %d MB", n>>20)
	}
	if w := probe(t, fake.got[1].saved, "stream=width"); w != "1280" {
		t.Errorf("width %s: it was made smaller", w)
	}
}

func TestWhatGoesWrong(t *testing.T) {
	needFFmpeg(t)
	s, fake, root := setup(t)
	e := makeEvent(t, root, "")

	// Telegram takes no video: a picture instead
	fake.fail["sendVideo"] = http.StatusRequestEntityTooLarge
	s.onSentryEvent(e)
	s.drainQueue(context.Background())
	if len(fake.got) != 2 || fake.got[1].method != "sendPhoto" {
		t.Fatalf("no picture: %+v", fake.got)
	}

	// the network goes after the message: the video is sent later, the message is not repeated
	fake.got, fake.fail["sendVideo"] = nil, http.StatusBadGateway
	s.onSentryEvent(e)
	s.drainQueue(context.Background())
	if len(fake.got) != 1 || s.queue.Len() != 1 || s.GetStatus()["last_error"] == "" {
		t.Fatalf("%+v, queue %d", fake.got, s.queue.Len())
	}
	again := NewService(s.cfg) // Argus restarts meanwhile
	again.api, again.clipWait, again.tmpDir = s.api, 0, s.tmpDir
	again.loadQueue()
	fake.fail = map[string]int{}
	again.drainQueue(context.Background())
	if len(fake.got) != 2 || fake.got[1].method != "sendVideo" || again.queue.Len() != 0 || again.GetStatus()["last_error"] != "" {
		t.Fatalf("after a restart: %+v, queue %d", fake.got, again.queue.Len())
	}

	// an encrypted or broken clip: the message still says so
	fake.got = nil
	clips, _ := filepath.Glob(filepath.Join(e.EventDir, "*.mp4"))
	for _, c := range clips {
		os.WriteFile(c, []byte("not a video"), 0644)
	}
	e.Timestamp = time.Now().Add(-time.Hour)
	s.queue = newEventRingBuf(5)
	s.onSentryEvent(e)
	s.drainQueue(context.Background())
	if len(fake.got) != 2 || !strings.Contains(fake.got[1].text, "no video") || s.queue.Len() != 0 {
		t.Fatalf("%+v, queue %d", fake.got, s.queue.Len())
	}
}

func TestTestMessageAndSettings(t *testing.T) {
	s, fake, _ := setup(t)
	if err := s.TestMessage(); err != nil || len(fake.got) != 1 {
		t.Fatalf("%v %+v", err, fake.got)
	}
	if err := s.NotifyText("New *version* v0.10.1_rc"); err != nil || fake.got[1].text != "New *version* v0.10.1_rc" {
		t.Fatalf("%v %+v", err, fake.got)
	}
	_ = s.Configure("999:wrong", "", "", "")
	err := s.TestMessage()
	if err == nil || !strings.Contains(err.Error(), "does not know this bot token") || strings.Contains(err.Error(), "999") {
		t.Fatalf("wrong token: %v", err)
	}
	s.api = "http://127.0.0.1:1"
	if err := s.TestMessage(); err == nil || strings.Contains(err.Error(), "999:wrong") {
		t.Fatalf("no network: %v", err)
	}

	// offline: queue keeps the event, discard drops it
	s.onlineExp = time.Time{}
	s.onSentryEvent(SentryEvent{EventName: "a"})
	if s.queue.Len() != 1 {
		t.Fatal("not queued while offline")
	}
	_ = s.Configure("", "", "discard", "")
	s.onSentryEvent(SentryEvent{EventName: "b"})
	if s.queue.Len() != 1 {
		t.Fatal("kept while offline although it is set to discard")
	}
	if err := s.ClearCredentials(); err != nil || s.cfg.Telegram.Enabled {
		t.Fatal("still on without credentials")
	}
	s.onSentryEvent(SentryEvent{EventName: "c"})
	if s.queue.Len() != 1 {
		t.Fatal("queued with alerts off")
	}
}
