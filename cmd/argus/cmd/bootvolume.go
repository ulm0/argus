package cmd

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	argus "github.com/ulm0/argus"
	"github.com/ulm0/argus/internal/config"
)

// The card image keeps config.yaml on ARGUSBOOT, where any computer can edit it. That volume is FAT, on which a power cut
// in the middle of a save can lose the file, and the board also starts from it. So it is read-only between saves, and
// each save goes to ARGUSDATA first (ext4): a copy of the new file, then a note of what it replaces. While the note is
// there the save is not finished, and the next start finishes it.
const (
	configBackup = "config.yaml.bak"
	configSaving = "config.saving" // holds the hash of the file being replaced
)

// bootVolume writes files on ARGUSBOOT.
type bootVolume struct {
	dataDir string
	remount func(writable bool) error
}

func newBootVolume() *bootVolume {
	return &bootVolume{dataDir: imageDataDir, remount: func(writable bool) error {
		flags := uintptr(syscall.MS_REMOUNT)
		if !writable {
			flags |= syscall.MS_RDONLY
		}
		return syscall.Mount("", imageBootDir, "", flags, "umask=022")
	}}
}

func hashOf(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// replace is config.Replace on the image.
func (v *bootVolume) replace(path string, data []byte) error {
	old, _ := os.ReadFile(path)
	note := filepath.Join(v.dataDir, configSaving)
	if err := config.ReplaceFile(filepath.Join(v.dataDir, configBackup), data); err != nil {
		return err
	}
	if err := config.ReplaceFile(note, []byte(hashOf(old))); err != nil {
		return err
	}
	if err := v.write(path, data); err != nil {
		return err // the note stays: the next start tries again
	}
	return os.Remove(note)
}

func (v *bootVolume) write(path string, data []byte) error {
	if err := v.remount(true); err != nil {
		return fmt.Errorf("make the boot volume writable: %w", err)
	}
	err := config.ReplaceFile(path, data)
	if rerr := v.remount(false); rerr != nil { // it also flushes the volume
		err = errors.Join(err, fmt.Errorf("make the boot volume read-only again: %w", rerr))
	}
	return err
}

// finishSave completes a save that a power cut interrupted. If someone edited the file on a computer since, theirs is the
// latest change and stays.
func (v *bootVolume) finishSave(path string) error {
	note := filepath.Join(v.dataDir, configSaving)
	old, err := os.ReadFile(note)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(v.dataDir, configBackup))
	if err != nil {
		return err
	}
	if _, perr := config.Parse(path); perr == nil {
		if now, _ := os.ReadFile(path); hashOf(now) != string(old) {
			return os.Remove(note)
		}
	}
	fmt.Println("firstboot: finishing a save of config.yaml that was interrupted")
	if err := v.write(path, data); err != nil {
		return err
	}
	return os.Remove(note)
}

// bootConfig makes sure there is a config.yaml on the boot volume.
func (v *bootVolume) bootConfig(bootDir string) (string, error) {
	path := filepath.Join(bootDir, "config.yaml")
	// versions before 0.10.1 kept it on ARGUSDATA. That file stays: the version before this one still reads it, if an
	// update goes back.
	old, moved := filepath.Join(v.dataDir, "config.yaml"), filepath.Join(v.dataDir, "config-moved")
	if exists(old) && !exists(moved) {
		if err := moveConfig(old, path); err != nil {
			return path, fmt.Errorf("move config.yaml to the boot volume: %w", err)
		}
		fmt.Println("firstboot: config.yaml moved to the boot volume")
		return path, writeFile(moved, "", 0644)
	}
	if err := v.finishSave(path); err != nil {
		return path, err
	}
	// an empty file loads, but nobody wrote one on purpose
	if b, err := os.ReadFile(path); err == nil && len(bytes.TrimSpace(b)) > 0 {
		return path, nil
	}
	text, from := []byte(argus.ConfigTemplate), "the template"
	backup := filepath.Join(v.dataDir, configBackup)
	if _, err := config.Parse(backup); err == nil {
		if b, err := os.ReadFile(backup); err == nil {
			text, from = b, "the copy of the last one"
		}
	}
	fmt.Printf("firstboot: config.yaml written from %s\n", from)
	return path, config.Replace(path, text)
}

// moveConfig writes the settings in old into a new annotated file at path.
func moveConfig(old, path string) error {
	cfg, err := config.Load(old)
	if err != nil {
		return err
	}
	if err := config.Replace(path, []byte(argus.ConfigTemplate)); err != nil {
		return err
	}
	return cfg.MoveTo(path)
}

// backupConfig keeps a copy of a file that loaded: it may have been edited on a computer.
func (v *bootVolume) backupConfig(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return config.ReplaceFile(filepath.Join(v.dataDir, configBackup), b)
}
