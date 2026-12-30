package slots

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Hardware is the board an image is for.
const Hardware = "rpi-zero2w"

// Two keys sign an update. The root key's public half is in the image and its private half is kept offline: it only
// signs the release key's certificate. The release key signs each release's manifest, in CI. If the release key leaks,
// the root certifies another one with a higher epoch, and a device that installed a release signed with it takes no
// lower epoch again. No device needs to be flashed for that.
const (
	certContext     = "argus-update-cert-v1\n"
	manifestContext = "argus-update-manifest-v1\n"
)

// Envelope is a signed JSON body. Sig covers a context string and the body's bytes exactly as they are.
type Envelope struct {
	Body []byte    `json:"body"`
	Sig  []byte    `json:"sig"`
	Cert *Envelope `json:"cert,omitempty"` // a manifest's: its key's certificate, signed by the root
}

// Cert says that the root trusts a release key until NotAfter.
type Cert struct {
	Key      []byte    `json:"key"`
	Epoch    int64     `json:"epoch"`
	NotAfter time.Time `json:"not_after"`
}

// Manifest describes a release's slot image.
type Manifest struct {
	Version  string `json:"version"`
	Hardware string `json:"hardware"`
	Image    Image  `json:"image"`
}

// Image is a slot image, gzipped as it is downloaded and raw as it is on the card.
type Image struct {
	Name      string `json:"name"` // the release asset's
	Size      int64  `json:"size"`
	Sha256    string `json:"sha256"`
	RawSize   int64  `json:"raw_size"`
	RawSha256 string `json:"raw_sha256"`
}

func sign(context string, v any, key ed25519.PrivateKey) (Envelope, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return Envelope{}, err
	}
	return Envelope{Body: body, Sig: ed25519.Sign(key, append([]byte(context), body...))}, nil
}

func (e Envelope) open(context string, key ed25519.PublicKey, v any) error {
	if len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, append([]byte(context), e.Body...), e.Sig) {
		return errors.New("bad signature")
	}
	return json.Unmarshal(e.Body, v)
}

// SignCert certifies a release key with the root key.
func SignCert(c Cert, root ed25519.PrivateKey) (Envelope, error) { return sign(certContext, c, root) }

// SignManifest signs a release with the certified release key.
func SignManifest(m Manifest, key ed25519.PrivateKey, cert Envelope) (Envelope, error) {
	e, err := sign(manifestContext, m, key)
	e.Cert = &cert
	return e, err
}

// Open checks a manifest file: its key's certificate under the root, the certificate's date and epoch, then the
// manifest under that key. Nothing in it is used before that. It returns the certificate's epoch.
func Open(raw []byte, root ed25519.PublicKey, minEpoch int64, now time.Time) (Manifest, int64, error) {
	var (
		e Envelope
		c Cert
		m Manifest
	)
	if err := json.Unmarshal(raw, &e); err != nil {
		return m, 0, fmt.Errorf("not a manifest: %w", err)
	}
	if e.Cert == nil {
		return m, 0, errors.New("the manifest has no certificate")
	}
	if err := e.Cert.open(certContext, root, &c); err != nil {
		return m, 0, fmt.Errorf("the release key's certificate: %w", err)
	}
	if !now.Before(c.NotAfter) {
		return m, 0, fmt.Errorf("the release key's certificate expired on %s", c.NotAfter.Format(time.DateOnly))
	}
	if c.Epoch < minEpoch {
		return m, 0, errors.New("the release key was replaced: its certificate is no longer accepted")
	}
	if err := e.open(manifestContext, c.Key, &m); err != nil {
		return Manifest{}, 0, fmt.Errorf("the manifest: %w", err)
	}
	if err := m.check(); err != nil {
		return Manifest{}, 0, err
	}
	return m, c.Epoch, nil
}

func (m Manifest) check() error {
	switch {
	case m.Hardware != Hardware:
		return fmt.Errorf("the update is for %q, not this board", m.Hardware)
	case m.Version == "" || m.Image.Size <= 0 || m.Image.RawSize <= 0:
		return errors.New("the manifest is incomplete")
	case !isSha256(m.Image.Sha256) || !isSha256(m.Image.RawSha256):
		return errors.New("the manifest's hashes are malformed")
	case m.Image.Name == "" || strings.ContainsAny(m.Image.Name, "/\\"):
		return errors.New("the manifest's image name is malformed")
	}
	return nil
}

func isSha256(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == 32 && s == strings.ToLower(s)
}

// ParseKey reads a key file: one line of base64, and # comments.
func ParseKey(text string, size int) ([]byte, error) {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line == "" || line[0] == '#' {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(line)
		if err != nil || len(b) != size {
			return nil, errors.New("not a key of the expected kind")
		}
		return b, nil
	}
	return nil, errors.New("no key in the file")
}
