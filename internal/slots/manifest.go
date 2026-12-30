package slots

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ManifestName is the release asset a device reads first (deploy/zero2w/scripts/update-json.sh writes it). The slot
// image is next to it.
const ManifestName = "argus-zero2w-update.json"

// Hardware is the board an image is for.
const Hardware = "rpi-zero2w"

// Manifest describes a release's slot image. It is not signed: like the binary's checksums.txt it is trusted because it
// comes from the project's GitHub release over TLS.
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

func parseManifest(raw []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("not a manifest: %w", err)
	}
	switch {
	case m.Hardware != Hardware:
		return m, fmt.Errorf("the update is for %q, not this board", m.Hardware)
	case m.Version == "" || m.Image.Size <= 0 || m.Image.RawSize <= 0:
		return m, errors.New("the manifest is incomplete")
	case !isSha256(m.Image.Sha256) || !isSha256(m.Image.RawSha256):
		return m, errors.New("the manifest's hashes are malformed")
	case m.Image.Name == "" || strings.ContainsAny(m.Image.Name, "/\\"):
		return m, errors.New("the manifest's image name is malformed")
	}
	return m, nil
}

func isSha256(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == 32 && s == strings.ToLower(s)
}
