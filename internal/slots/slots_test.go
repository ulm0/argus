package slots

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var errCut = errors.New("power cut")

// memCard is a card in memory. After cutAfter more bytes are written the power is off.
type memCard struct {
	b        []byte
	cutAfter int // -1: never
	corrupt  bool
}

func (c *memCard) ReadAt(p []byte, off int64) (int, error) {
	return bytes.NewReader(c.b).ReadAt(p, off)
}

func (c *memCard) WriteAt(p []byte, off int64) (int, error) {
	n := len(p)
	if c.cutAfter >= 0 && n > c.cutAfter {
		n = c.cutAfter
	}
	copy(c.b[off:], p[:n])
	if c.cutAfter >= 0 {
		c.cutAfter -= n
	}
	if n < len(p) {
		return n, errCut
	}
	if c.corrupt && off > 0 {
		c.b[off] ^= 1
	}
	return n, nil
}

func (c *memCard) Sync() error                  { return nil }
func (c *memCard) DropCache(int64, int64) error { return nil }
func (c *memCard) WriteSector0(t *table) error {
	if c.cutAfter == 0 {
		return errCut
	}
	copy(c.b, t[:])
	return nil
}

const slotSize = 64 << 10

var slotA, slotB = Span{8 << 10, slotSize}, Span{128 << 10, slotSize}

func newCard() *memCard {
	c := &memCard{b: make([]byte, 256<<10), cutAfter: -1}
	c.b[510], c.b[511] = 0x55, 0xaa
	for n, s := range map[int]Span{bootEntry: slotA, tryEntry: slotB} {
		e := c.b[446+16*(n-1):]
		e[4] = 0x0c
		binary.LittleEndian.PutUint32(e[8:], uint32(s.Start/sectorSize))
		binary.LittleEndian.PutUint32(e[12:], uint32(s.Size/sectorSize))
	}
	copy(c.b[slotA.Start:], "old system")
	return c
}

func (c *memCard) boot() Span {
	t := must(readTable(c))
	return t.entry(bootEntry)
}

func must(t table, err error) table {
	if err != nil {
		panic(err)
	}
	return t
}

// box is a device: a card, its data partition and a release server. Each start is a boot.
type box struct {
	t       *testing.T
	card    *memCard
	dir     string
	root    ed25519.PublicKey
	srv     *httptest.Server
	files   map[string][]byte
	healthy error
	online  bool
	reboots []int
	boots   int
}

type keys struct {
	root, release ed25519.PrivateKey
	cert          Envelope
}

func key(seed byte) ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, ed25519.SeedSize))
}

func newKeys(t *testing.T, release byte, epoch int64, life time.Duration) keys {
	t.Helper()
	k := keys{root: key(1), release: key(release)}
	var err error
	k.cert, err = SignCert(Cert{Key: k.release.Public().(ed25519.PublicKey), Epoch: epoch, NotAfter: time.Now().Add(life)}, k.root)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func newBox(t *testing.T) *box {
	b := &box{t: t, card: newCard(), dir: t.TempDir(), root: key(1).Public().(ed25519.PublicKey), files: map[string][]byte{}, online: true}
	b.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, ok := b.files[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(f))
	}))
	t.Cleanup(b.srv.Close)
	return b
}

// publish puts a release on the server and returns its raw image.
func (b *box) publish(version string, k keys, edit func(*Manifest)) []byte {
	b.t.Helper()
	raw := make([]byte, slotSize)
	rand.New(rand.NewSource(int64(len(version)))).Read(raw)
	copy(raw, version)
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write(raw)
	_ = zw.Close()
	m := Manifest{Version: version, Hardware: Hardware, Image: Image{Name: "update.img.gz", Size: int64(gz.Len()), Sha256: sum(gz.Bytes()), RawSize: slotSize, RawSha256: sum(raw)}}
	if edit != nil {
		edit(&m)
	}
	e, err := SignManifest(m, k.release, k.cert)
	if err != nil {
		b.t.Fatal(err)
	}
	b.files["update.json"], _ = json.Marshal(e)
	b.files["update.img.gz"] = gz.Bytes()
	return raw
}

// start boots the device: version runs from slot.
func (b *box) start(version string, slot Span) *Updater {
	b.boots++
	return &Updater{
		Disk: b.card, Dir: b.dir, Version: strings.TrimPrefix(version, "v"), Release: version, Root: b.root, Running: slot,
		BootID:  strings.Repeat("b", b.boots),
		Healthy: func(context.Context) error { return b.healthy },
		Online:  func() bool { return b.online },
		Prepare: func() error { return nil },
		Reboot:  func(n int) error { b.reboots = append(b.reboots, n); return nil },
		Free:    func(string) (uint64, error) { return 1 << 40, nil },
		Client:  b.srv.Client(),
	}
}

func (b *box) install(version string) error {
	return b.start("v1.0.0", b.card.boot()).install(context.Background(), version, b.srv.URL+"/update.json")
}

func (b *box) last() Last {
	b.t.Helper()
	st, err := (&Updater{Dir: b.dir}).load()
	if err != nil || st.Last == nil || st.Trial != nil {
		b.t.Fatalf("state = %+v, %v", st, err)
	}
	return *st.Last
}

func TestUpdateIsKept(t *testing.T) {
	b := newBox(t)
	raw := b.publish("v1.1.0", newKeys(t, 2, 1, time.Hour), nil)
	if err := b.install("v1.1.0"); err != nil {
		t.Fatal(err)
	}
	if len(b.reboots) != 1 || b.reboots[0] != tryEntry {
		t.Fatalf("reboots = %v, want one into the other slot", b.reboots)
	}
	if !bytes.Equal(b.card.b[slotB.Start:slotB.Start+slotSize], raw) {
		t.Fatal("the other slot does not hold the update")
	}
	if b.card.boot() != slotA {
		t.Fatal("the update is the default before it proved itself")
	}
	if err := b.start("v1.1.0", slotB).Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b.card.boot() != slotB || len(b.reboots) != 1 {
		t.Fatalf("not kept: default %v, reboots %v", b.card.boot(), b.reboots)
	}
	if l := b.last(); !l.OK || l.Version != "v1.1.0" {
		t.Fatalf("last = %+v", l)
	}

	// the next update goes to the slot the first one left
	b.publish("v1.2.0", newKeys(t, 2, 1, time.Hour), nil)
	if err := b.start("v1.1.0", slotB).install(context.Background(), "v1.2.0", b.srv.URL+"/update.json"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b.card.b[slotA.Start:]), "v1.2.0") || b.card.boot() != slotB {
		t.Fatal("the second update did not go to the other slot")
	}
}

func TestBadUpdateGoesBack(t *testing.T) {
	for name, tc := range map[string]struct {
		try   func(b *box) // the boot after `reboot 3`
		cause string
	}{
		"it hangs or crashes": {func(b *box) {
			ctx, cancel := context.WithCancel(context.Background())
			b.healthy = errors.New("no web UI")
			time.AfterFunc(20*time.Millisecond, cancel)
			_ = b.start("v1.1.0", slotB).Resume(ctx)
		}, "stopped before it was ready"},
		"it does not start": {func(*box) {}, "did not start the new version"},
		"its root is another version's": {func(b *box) {
			_ = b.start("v1.0.0", slotB).Resume(context.Background())
			if n := len(b.reboots); b.reboots[n-1] != 0 {
				b.t.Fatalf("reboots = %v, want a plain one at the end", b.reboots)
			}
		}, "do not match"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBox(t)
			b.publish("v1.1.0", newKeys(t, 2, 1, time.Hour), nil)
			if err := b.install("v1.1.0"); err != nil {
				t.Fatal(err)
			}
			tc.try(b)
			if err := b.start("v1.0.0", slotA).Resume(context.Background()); err != nil {
				t.Fatal(err)
			}
			if l := b.last(); l.OK || !strings.Contains(l.Cause, tc.cause) {
				t.Fatalf("last = %+v, want cause %q", l, tc.cause)
			}
			if b.card.boot() != slotA {
				t.Fatal("the default changed")
			}
		})
	}
}

// The power can go at any byte of the slot's write: the old slot must still be the default, untouched.
func TestPowerCutWhileWriting(t *testing.T) {
	for cut := 0; cut < slotSize; cut += 4999 {
		b := newBox(t)
		b.publish("v1.1.0", newKeys(t, 2, 1, time.Hour), nil)
		before := bytes.Clone(b.card.b[:slotA.Start+slotSize])
		b.card.cutAfter = cut
		if err := b.install("v1.1.0"); !errors.Is(err, errCut) {
			t.Fatalf("cut at %d: %v", cut, err)
		}
		if !bytes.Equal(b.card.b[:slotA.Start+slotSize], before) || len(b.reboots) != 0 {
			t.Fatalf("cut at %d: the table or the old slot changed", cut)
		}
		b.card.cutAfter = -1
		if err := b.install("v1.1.0"); err != nil {
			t.Fatalf("again after a cut at %d: %v", cut, err)
		}
	}
}

// The power goes right after the table was written, before the state says so.
func TestPowerCutAfterCommit(t *testing.T) {
	b := newBox(t)
	b.publish("v1.1.0", newKeys(t, 2, 1, time.Hour), nil)
	if err := b.install("v1.1.0"); err != nil {
		t.Fatal(err)
	}
	tb := must(readTable(b.card))
	if err := writeTable(b.card, tb.swapped()); err != nil {
		t.Fatal(err)
	}
	if err := b.start("v1.1.0", slotB).Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	if l := b.last(); !l.OK || b.card.boot() != slotB {
		t.Fatalf("last = %+v, default %v", l, b.card.boot())
	}
}

func TestRefusedUpdates(t *testing.T) {
	good := newKeys(t, 2, 1, time.Hour)
	stranger := good
	stranger.release = key(9)
	otherRoot := newKeys(t, 2, 1, time.Hour)
	otherRoot.cert, _ = SignCert(Cert{Key: key(2).Public().(ed25519.PublicKey), Epoch: 1, NotAfter: time.Now().Add(time.Hour)}, key(7))
	for name, tc := range map[string]struct {
		keys keys
		edit func(*Manifest)
		card func(*memCard)
		want string
	}{
		"signed by another key":        {keys: stranger, want: "bad signature"},
		"certified by another root":    {keys: otherRoot, want: "bad signature"},
		"an expired certificate":       {keys: newKeys(t, 2, 1, -time.Hour), want: "expired"},
		"for another board":            {keys: good, edit: func(m *Manifest) { m.Hardware = "rpi5" }, want: "not this board"},
		"an older release in disguise": {keys: good, edit: func(m *Manifest) { m.Version = "v0.9.0" }, want: "not v1.1.0"},
		"a damaged download":           {keys: good, edit: func(m *Manifest) { m.Image.Sha256 = strings.Repeat("0", 64) }, want: "damaged"},
		"another image inside":         {keys: good, edit: func(m *Manifest) { m.Image.RawSha256 = strings.Repeat("0", 64) }, want: "not the manifest's"},
		"too big for the slot":         {keys: good, edit: func(m *Manifest) { m.Image.RawSize = slotSize + 1 }, want: "does not fit"},
		"a failing card":               {keys: good, card: func(c *memCard) { c.corrupt = true }, want: "did not keep"},
		"a card with one slot":         {keys: good, card: func(c *memCard) { c.b[446+16+4] = 0x83 }, want: "one system slot"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBox(t)
			b.publish("v1.1.0", tc.keys, tc.edit)
			boot := b.card.boot()
			if tc.card != nil {
				tc.card(b.card)
			}
			err := b.start("v1.0.0", boot).install(context.Background(), "v1.1.0", b.srv.URL+"/update.json")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if len(b.reboots) != 0 {
				t.Fatal("it rebooted")
			}
		})
	}
}

// Once a release signed with the replacement key is kept, the leaked key signs nothing this device takes.
func TestReplacedKey(t *testing.T) {
	b := newBox(t)
	b.publish("v1.1.0", newKeys(t, 3, 2, time.Hour), nil)
	if err := b.install("v1.1.0"); err != nil {
		t.Fatal(err)
	}
	if err := b.start("v1.1.0", slotB).Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	b.publish("v1.2.0", newKeys(t, 2, 1, time.Hour), nil)
	err := b.start("v1.1.0", slotB).install(context.Background(), "v1.2.0", b.srv.URL+"/update.json")
	if err == nil || !strings.Contains(err.Error(), "was replaced") {
		t.Fatalf("err = %v", err)
	}
}

func TestDownloadResumes(t *testing.T) {
	b := newBox(t)
	b.publish("v1.1.0", newKeys(t, 2, 1, time.Hour), nil)
	gz := b.files["update.img.gz"]
	half := len(gz) / 2
	_ = os.WriteFile(filepath.Join(b.dir, "image.gz"), gz[:half], 0644)
	_ = os.WriteFile(filepath.Join(b.dir, "image.gz.sha256"), []byte(sum(gz)), 0644)
	var asked string
	h := b.srv.Config.Handler
	b.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			asked = r.Header.Get("Range")
		}
		h.ServeHTTP(w, r)
	})
	if err := b.install("v1.1.0"); err != nil {
		t.Fatal(err)
	}
	if want := "bytes=" + itoa(half) + "-"; asked != want {
		t.Fatalf("range = %q, want %q", asked, want)
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// The firmware runs the try slot with no trial armed: go back, but not for ever.
func TestStrayBootsAreBounded(t *testing.T) {
	b := newBox(t)
	for range maxTryBoots + 2 {
		_ = b.start("v1.1.0", slotB).Resume(context.Background())
	}
	if len(b.reboots) != maxTryBoots {
		t.Fatalf("%d reboots, want %d", len(b.reboots), maxTryBoots)
	}
	if b.card.boot() != slotA {
		t.Fatal("a stray boot was kept")
	}
}
