package slots

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ulm0/argus/internal/logger"
)

const (
	healthWindow = 10 * time.Minute // from the updater's start in the trial boot
	healthEvery  = 10 * time.Second
	// maxTryBoots bounds the reboots out of the try slot: past it the firmware keeps booting it whatever is asked, and
	// Argus stays up on it instead of rebooting for ever.
	maxTryBoots = 3
	// freeMargin stays free on ARGUSDATA after the download.
	freeMargin = 200 << 20
)

// Updater installs updates and finishes them after the reboot.
type Updater struct {
	Disk    Disk
	Dir     string // its state and the download, on ARGUSDATA
	Version string // the running Argus
	Root    ed25519.PublicKey
	Running Span   // the slot this boot runs
	Release string // argus.release on the kernel's command line: the slot whose kernel runs
	BootID  string

	Healthy func(ctx context.Context) error // the web UI answers, the car has its drives
	Online  func() bool
	Prepare func() error          // before the reboot: takes the drives away from the car
	Reboot  func(entry int) error // 0: a plain reboot
	Free    func(dir string) (uint64, error)
	Client  *http.Client

	mu     sync.Mutex
	busy   bool
	status Status
}

// Status is what the web UI shows.
type Status struct {
	Phase string `json:"phase,omitempty"` // download, write, verify, restart, trial; empty: nothing is running
	Done  int64  `json:"done,omitempty"`
	Total int64  `json:"total,omitempty"`
	Error string `json:"error,omitempty"` // why the last install stopped
	Last  *Last  `json:"last,omitempty"`  // the last update that was tried
}

// Last is how the last update ended.
type Last struct {
	Version string    `json:"version"`
	OK      bool      `json:"ok"`
	Cause   string    `json:"cause,omitempty"` // why the device went back
	At      time.Time `json:"at"`
}

type state struct {
	Epoch int64  `json:"epoch,omitempty"` // the highest release key epoch accepted
	Trial *trial `json:"trial,omitempty"`
	Last  *Last  `json:"last,omitempty"`
	Stray int    `json:"stray,omitempty"` // reboots out of the try slot with no trial armed
}

type trial struct {
	Version string `json:"version"`
	Slot    Span   `json:"slot"`
	Online  bool   `json:"online"` // it reached the internet before: the update must too
	Epoch   int64  `json:"epoch"`
	BootID  string `json:"boot_id,omitempty"` // the trial boot
	Boots   int    `json:"boots,omitempty"`
	Failure string `json:"failure,omitempty"`
}

// Status returns what the updater is doing.
func (u *Updater) Status() Status {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status
}

func (u *Updater) set(f func(*Status)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	f(&u.status)
}

func (u *Updater) begin() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.busy {
		return false
	}
	u.busy, u.status.Error = true, ""
	return true
}

func (u *Updater) end(err error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.busy = false
	u.status.Phase, u.status.Done, u.status.Total = "", 0, 0
	if err != nil {
		u.status.Error = err.Error()
		logger.L.WithError(err).Warn("update stopped")
	}
}

// ErrBusy is an install asked for while another one, or a trial, runs.
var ErrBusy = errors.New("an update is already running")

// Install downloads the release whose signed manifest is at manifestURL, writes it to the other slot and reboots into
// it once. It returns when that has started; Status follows it. The image is next to the manifest.
func (u *Updater) Install(ctx context.Context, version, manifestURL string) error {
	if !u.begin() {
		return ErrBusy
	}
	go func() { u.end(u.install(ctx, version, manifestURL)) }()
	return nil
}

func (u *Updater) install(ctx context.Context, version, manifestURL string) error {
	t, err := readTable(u.Disk)
	if err != nil {
		return err
	}
	boot, try, err := t.slots()
	if err != nil {
		return err
	}
	if u.Running != boot {
		return errors.New("this boot does not run the card's main slot: restart first")
	}
	st, err := u.load()
	if err != nil {
		return err
	}
	raw, err := u.get(ctx, manifestURL, 64<<10)
	if err != nil {
		return fmt.Errorf("download the manifest: %w", err)
	}
	m, epoch, err := Open(raw, u.Root, st.Epoch, time.Now())
	if err != nil {
		return err
	}
	// the caller chose version as newer than this one: an older release's manifest served in its place is refused
	if !sameVersion(m.Version, version) {
		return fmt.Errorf("the manifest is for %s, not %s", m.Version, version)
	}
	file, err := u.download(ctx, manifestURL[:strings.LastIndex(manifestURL, "/")+1]+m.Image.Name, m.Image)
	if err != nil {
		return err
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	u.set(func(s *Status) { s.Phase, s.Done, s.Total = "write", 0, m.Image.RawSize })
	if err := writeSlot(u.Disk, try, f, m.Image, func(n int64) {
		u.set(func(s *Status) {
			if s.Done = n; n == m.Image.RawSize {
				s.Phase = "verify" // the card catches up, then the slot is read back: minutes on a slow card
			}
		})
	}); err != nil {
		return err
	}
	_ = os.Remove(file)

	u.set(func(s *Status) { s.Phase, s.Done, s.Total = "restart", 0, 0 })
	st.Trial = &trial{Version: m.Version, Slot: try, Online: u.Online(), Epoch: epoch}
	if err := u.save(st); err != nil {
		return err
	}
	logger.L.WithField("version", m.Version).Warn("update written: restarting into it once")
	err = u.Prepare()
	if err == nil {
		err = u.Reboot(tryEntry)
	}
	if err != nil {
		st.Trial = nil
		return errors.Join(fmt.Errorf("restart into the update: %w", err), u.save(st))
	}
	return nil
}

// Resume finishes what the last boot left. In a trial boot it waits until Argus is healthy and keeps the update, or
// goes back. In the old slot after a trial, it records why the update did not stay. Call it at every start.
func (u *Updater) Resume(ctx context.Context) error {
	t, err := readTable(u.Disk)
	if err != nil {
		return err
	}
	boot, _, err := t.slots()
	if err != nil {
		return nil // a card with one slot: nothing to resume, Install says so
	}
	st, err := u.load()
	if err != nil {
		if u.Running != boot {
			return errors.Join(err, u.Reboot(0))
		}
		return err
	}
	u.set(func(s *Status) { s.Last = st.Last })

	tr := st.Trial
	if u.Running == boot {
		st.Stray = 0
		switch {
		case tr == nil:
			return u.save(st)
		case tr.Slot == boot: // the power went after the table was written
			return u.keep(st)
		case tr.Failure == "" && tr.BootID == "":
			tr.Failure = "the device did not start the new version"
		case tr.Failure == "":
			tr.Failure = "the new version stopped before it was ready"
		}
		logger.L.WithField("version", tr.Version).WithField("cause", tr.Failure).Error("update undone: back on the previous version")
		return u.finish(st, false, tr.Failure)
	}

	// the try slot runs
	if tr == nil || tr.Slot != u.Running {
		if st.Stray++; st.Stray > maxTryBoots {
			return errors.New("the firmware keeps booting the other slot: updates are off")
		}
		if err := u.save(st); err != nil {
			return err // not counted: no reboot, it could loop
		}
		return u.Reboot(0)
	}
	if tr.Boots++; tr.Boots > maxTryBoots {
		return errors.New("the firmware keeps booting the new version's slot: it is not kept, and updates are off")
	}
	if !u.begin() {
		return ErrBusy
	}
	defer u.end(nil)
	u.set(func(s *Status) { s.Phase = "trial" })
	again := tr.BootID != "" && tr.BootID != u.BootID
	if tr.BootID == "" {
		tr.BootID = u.BootID
	}
	if err := u.save(st); err != nil {
		return err
	}
	switch {
	case tr.Failure != "":
	case again:
		tr.Failure = "the new version restarted before it was ready"
	case !sameVersion(u.Release, u.Version) || !sameVersion(tr.Version, u.Version):
		tr.Failure = fmt.Sprintf("the new version's files do not match (%s, %s, %s)", tr.Version, u.Release, u.Version)
	default:
		err := u.waitHealthy(ctx, tr.Online)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil {
			err = writeTable(u.Disk, t.swapped())
		}
		if err == nil {
			return u.keep(st)
		}
		tr.Failure = err.Error()
	}
	logger.L.WithField("version", tr.Version).WithField("cause", tr.Failure).Error("update not kept: restarting into the previous version")
	return errors.Join(u.save(st), u.Reboot(0))
}

func (u *Updater) waitHealthy(ctx context.Context, online bool) error {
	deadline := time.Now().Add(healthWindow)
	for {
		err := u.Healthy(ctx)
		if err == nil && online && !u.Online() {
			err = errors.New("no internet, and there was before the update")
		}
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("not ready after %s: %w", healthWindow, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(healthEvery):
		}
	}
}

func (u *Updater) keep(st state) error {
	st.Epoch = max(st.Epoch, st.Trial.Epoch)
	logger.L.WithField("version", st.Trial.Version).Info("update kept")
	return u.finish(st, true, "")
}

func (u *Updater) finish(st state, ok bool, cause string) error {
	st.Last = &Last{Version: st.Trial.Version, OK: ok, Cause: cause, At: time.Now().UTC()}
	st.Trial = nil
	u.set(func(s *Status) { s.Last = st.Last })
	return u.save(st)
}

func sameVersion(a, b string) bool {
	return a != "" && strings.TrimPrefix(a, "v") == strings.TrimPrefix(b, "v")
}

func (u *Updater) load() (state, error) {
	var st state
	raw, err := os.ReadFile(filepath.Join(u.Dir, "state.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &st)
	}
	if err != nil {
		return state{}, fmt.Errorf("read the update state: %w", err)
	}
	return st, nil
}

// save writes the state so that a power cut leaves the old file or the new one.
func (u *Updater) save(st state) error {
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(u.Dir, 0755); err != nil {
		return err
	}
	path := filepath.Join(u.Dir, "state.json")
	f, err := os.Create(path + ".tmp")
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return err
	}
	d, err := os.Open(u.Dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func (u *Updater) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := u.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// download fetches the image to ARGUSDATA, going on from what an earlier try left, and checks it.
func (u *Updater) download(ctx context.Context, url string, img Image) (string, error) {
	path := filepath.Join(u.Dir, "image.gz")
	// what is there may be another release's: its hash would only fail at the end
	if b, _ := os.ReadFile(path + ".sha256"); string(b) != img.Sha256 {
		_ = os.Remove(path)
	}
	if err := os.MkdirAll(u.Dir, 0755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path+".sha256", []byte(img.Sha256), 0644); err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0644)
	if err != nil {
		return "", err
	}
	defer f.Close()
	have, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return "", err
	}
	u.set(func(s *Status) { s.Phase, s.Done, s.Total = "download", have, img.Size })
	if have < img.Size {
		if free, err := u.Free(u.Dir); err != nil {
			return "", err
		} else if need := uint64(img.Size-have) + freeMargin; free < need {
			return "", fmt.Errorf("not enough space on the card: the update needs %d MB free", need>>20)
		}
		if err := u.fetch(ctx, url, f, have, img.Size); err != nil {
			return "", fmt.Errorf("download the update: %w", err)
		}
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", err
	}
	if n != img.Size || hex.EncodeToString(h.Sum(nil)) != img.Sha256 {
		_ = os.Remove(path)
		return "", errors.New("the download is damaged: try again")
	}
	return path, nil
}

func (u *Updater) fetch(ctx context.Context, url string, f *os.File, have, size int64) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	resp, err := u.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusPartialContent && have > 0:
	case resp.StatusCode == http.StatusOK:
		have = 0
		if err := f.Truncate(0); err != nil {
			return err
		}
	default:
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if _, err := f.Seek(have, io.SeekStart); err != nil {
		return err
	}
	// a connection that sends nothing for two minutes is cut; what came is kept for the next try
	stall := time.AfterFunc(2*time.Minute, cancel)
	defer stall.Stop()
	buf := make([]byte, 256<<10)
	for have < size {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			stall.Reset(2 * time.Minute)
			if _, err := f.Write(buf[:n]); err != nil {
				return err
			}
			have += int64(n)
			u.set(func(s *Status) { s.Done = have })
		}
		if rerr == io.EOF && have >= size {
			break
		}
		if rerr != nil {
			return errors.Join(rerr, f.Sync())
		}
	}
	return f.Sync()
}
