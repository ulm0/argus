package cmd

import (
	"compress/gzip"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/ulm0/argus/internal/slots"
)

// NewSignCmd holds the tools that sign the image's updates (docs/update-signing.md). They run on the maintainer's
// computer and in the release workflow, never on a device.
func NewSignCmd() *cobra.Command {
	c := &cobra.Command{Use: "sign", Short: "Make keys and sign the image's updates", Hidden: true}
	c.AddCommand(signKeygenCmd(), signCertCmd(), signReleaseCmd(), signVerifyCmd())
	return c
}

func signKeygenCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "keygen NAME",
		Short: "Make a key pair: NAME.key (private) and NAME.pub",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pub, priv, err := ed25519.GenerateKey(rand.Reader)
			if err != nil {
				return err
			}
			if err := writeNew(args[0]+".key", encodeKey(priv.Seed()), 0600); err != nil {
				return err
			}
			return writeNew(args[0]+".pub", encodeKey(pub), 0644)
		},
	}
}

func signCertCmd() *cobra.Command {
	var root, release, out string
	var epoch int64
	c := &cobra.Command{
		Use:   "cert",
		Short: "Certify a release key with the root key, for five years",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if epoch < 1 {
				return errors.New("--epoch starts at 1 and goes up each time a release key is replaced")
			}
			rootKey, err := readPrivateKey(root)
			if err != nil {
				return err
			}
			pub, err := readKey(release, ed25519.PublicKeySize)
			if err != nil {
				return err
			}
			e, err := slots.SignCert(slots.Cert{Key: pub, Epoch: epoch, NotAfter: time.Now().UTC().AddDate(5, 0, 0).Truncate(time.Second)}, rootKey)
			if err != nil {
				return err
			}
			return writeJSONFile(out, e)
		},
	}
	c.Flags().StringVar(&root, "root", "root.key", "the root's private key")
	c.Flags().StringVar(&release, "release", "release.pub", "the release key's public half")
	c.Flags().StringVar(&out, "out", "release-cert.json", "the certificate")
	c.Flags().Int64Var(&epoch, "epoch", 0, "1 for the first release key, one more for each that replaces it")
	return c
}

func signReleaseCmd() *cobra.Command {
	var cert, version, image, out string
	c := &cobra.Command{
		Use:   "release",
		Short: "Sign a slot image; the release key is in ARGUS_RELEASE_KEY",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			key, err := slots.ParseKey(os.Getenv("ARGUS_RELEASE_KEY"), ed25519.SeedSize)
			if err != nil {
				return fmt.Errorf("ARGUS_RELEASE_KEY: %w", err)
			}
			var ce slots.Envelope
			if err := readJSONFile(cert, &ce); err != nil {
				return err
			}
			img, err := describe(image)
			if err != nil {
				return err
			}
			e, err := slots.SignManifest(slots.Manifest{Version: version, Hardware: slots.Hardware, Image: img}, ed25519.NewKeyFromSeed(key), ce)
			if err != nil {
				return err
			}
			return writeJSONFile(out, e)
		},
	}
	c.Flags().StringVar(&cert, "cert", "release-cert.json", "the release key's certificate")
	c.Flags().StringVar(&version, "version", "", "the release's tag")
	c.Flags().StringVar(&image, "image", "argus-zero2w-update.img.gz", "the gzipped slot image")
	c.Flags().StringVar(&out, "out", slots.ManifestName, "the manifest")
	return c
}

func signVerifyCmd() *cobra.Command {
	var image string
	c := &cobra.Command{
		Use:   "verify MANIFEST",
		Short: "Check a manifest and its image as a device does",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := slots.RootKey()
			if err != nil {
				return err
			}
			raw, err := os.ReadFile(args[0])
			if err != nil {
				return err
			}
			m, epoch, err := slots.Open(raw, root, 0, time.Now())
			if err != nil {
				return err
			}
			got, err := describe(image)
			if err != nil {
				return err
			}
			if got != m.Image {
				return errors.New("the image is not the manifest's")
			}
			fmt.Printf("%s: signed for this build's root key (epoch %d)\n", m.Version, epoch)
			return nil
		},
	}
	c.Flags().StringVar(&image, "image", "argus-zero2w-update.img.gz", "the gzipped slot image")
	return c
}

// describe hashes a gzipped slot image, as it is and unpacked.
func describe(path string) (slots.Image, error) {
	img := slots.Image{Name: filepath.Base(path)}
	f, err := os.Open(path)
	if err != nil {
		return img, err
	}
	defer f.Close()
	packed, raw := sha256.New(), sha256.New()
	if img.Size, err = io.Copy(packed, f); err != nil {
		return img, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return img, err
	}
	zr, err := gzip.NewReader(f)
	if err != nil {
		return img, err
	}
	if img.RawSize, err = io.Copy(raw, zr); err != nil {
		return img, err
	}
	img.Sha256, img.RawSha256 = hex.EncodeToString(packed.Sum(nil)), hex.EncodeToString(raw.Sum(nil))
	return img, nil
}

func encodeKey(b []byte) []byte { return []byte(base64.StdEncoding.EncodeToString(b) + "\n") }

// writeNew never replaces a file: it could be the only copy of a key.
func writeNew(path string, b []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	return errors.Join(err, f.Close())
}

func readKey(path string, size int) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	k, err := slots.ParseKey(string(b), size)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return k, nil
}

func readPrivateKey(path string) (ed25519.PrivateKey, error) {
	seed, err := readKey(path, ed25519.SeedSize)
	if err != nil {
		return nil, err
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

func readJSONFile(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func writeJSONFile(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0644)
}
