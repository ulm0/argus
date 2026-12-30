package slots

import (
	"crypto/ed25519"
	_ "embed"
	"errors"
)

// ManifestName is the release asset a device reads first. The slot image is next to it.
const ManifestName = "argus-zero2w-update.json"

//go:embed root.pub
var rootPub string

// RootKey is the public half of the key every update must lead back to.
func RootKey() ([]byte, error) {
	k, err := ParseKey(rootPub, ed25519.PublicKeySize)
	if err != nil {
		return nil, errors.New("this build has no update key")
	}
	return k, nil
}
