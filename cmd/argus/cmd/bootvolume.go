package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	argus "github.com/ulm0/argus"
	"github.com/ulm0/argus/internal/config"
)

// The card image keeps config.yaml on ARGUSBOOT, where any computer can edit it. The board also starts from that
// volume, so it is read-only except while the file is written, and a copy of the last file that loaded is kept on
// ARGUSDATA in case the volume loses it.
const configBackup = "config.yaml.bak"

// writableBoot remounts ARGUSBOOT writable for one write. The remount back flushes it.
func writableBoot(write func() error) error {
	remount := func(flags uintptr) error {
		return syscall.Mount("", imageBootDir, "", syscall.MS_REMOUNT|flags, "umask=022")
	}
	if err := remount(0); err != nil {
		return fmt.Errorf("make %s writable: %w", imageBootDir, err)
	}
	err := write()
	if rerr := remount(syscall.MS_RDONLY); rerr != nil {
		err = errors.Join(err, fmt.Errorf("make %s read-only again: %w", imageBootDir, rerr))
	}
	return err
}

// bootConfig makes sure there is a config.yaml on the boot volume.
func bootConfig(bootDir, dataDir string) (string, error) {
	path := filepath.Join(bootDir, "config.yaml")
	// versions before 0.10.1 kept it on ARGUSDATA. That file stays: the version before this one still reads it, if an
	// update goes back.
	old, moved := filepath.Join(dataDir, "config.yaml"), filepath.Join(dataDir, "config-moved")
	if exists(old) && !exists(moved) {
		if err := moveConfig(old, path); err != nil {
			return path, fmt.Errorf("move config.yaml to the boot volume: %w", err)
		}
		fmt.Println("firstboot: config.yaml moved to the boot volume")
		return path, os.WriteFile(moved, nil, 0644)
	}
	if exists(path) {
		return path, nil
	}
	// a power cut in the middle of a save, or a file someone deleted
	text, from := []byte(argus.ConfigTemplate), "the template"
	for _, name := range []string{path + ".tmp", filepath.Join(dataDir, configBackup)} {
		if _, err := config.Parse(name); err == nil {
			if b, err := os.ReadFile(name); err == nil {
				text, from = b, name
				break
			}
		}
	}
	fmt.Printf("firstboot: config.yaml written from %s\n", from)
	return path, config.WriteFile(path, text)
}

// moveConfig writes the settings in old into a new annotated file at path.
func moveConfig(old, path string) error {
	cfg, err := config.Load(old)
	if err != nil {
		return err
	}
	if err := config.WriteFile(path, []byte(argus.ConfigTemplate)); err != nil {
		return err
	}
	return cfg.MoveTo(path)
}

// backupConfig keeps a copy of a file that loaded.
func backupConfig(path, dataDir string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(dataDir, configBackup), string(b), 0600)
}
