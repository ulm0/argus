package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/services/mode"
)

const mib = 1 << 20

// drivePlan is the size of each drive image in bytes; 0 is a drive that is off.
type drivePlan struct{ Cam, Show, Music int64 }

// planDrives divides avail bytes as config.yaml says (setup, disk_images). A size left blank is the usual one, or less on
// a small card, so that TeslaCam keeps at least five eighths of it.
func planDrives(avail int64, cfg *config.Config) (drivePlan, error) {
	reserve := int64(5 << 30)
	var p drivePlan
	for _, f := range []struct {
		name, text string
		to         *int64
	}{{"reserve_size", cfg.Setup.ReserveSize, &reserve}, {"part2_size", cfg.Setup.Part2Size, &p.Show}, {"part3_size", cfg.Setup.Part3Size, &p.Music}} {
		if f.text == "" {
			continue
		}
		n := parseSizeToBytes(f.text)
		if n <= 0 {
			return p, fmt.Errorf("setup.%s is %q: write a size like 20G or 500M", f.name, f.text)
		}
		*f.to = n
	}
	avail -= reserve
	if cfg.Setup.Part2Size == "" {
		p.Show = min(10<<30, avail/8)
	}
	if cfg.Setup.Part3Size == "" {
		p.Music = min(32<<30, avail/4)
	}
	if !cfg.DiskImages.Part2Enabled {
		p.Show = 0
	}
	if !cfg.DiskImages.MusicEnabled {
		p.Music = 0
	}
	p.Show, p.Music = p.Show/mib*mib, p.Music/mib*mib
	p.Cam = (avail - p.Show - p.Music) / mib * mib
	if p.Cam < 512*mib {
		return p, fmt.Errorf("the drives do not fit: %d MB are free after the reserve, light shows take %d MB and music %d MB, and TeslaCam needs at least 512 MB",
			max(avail, 0)/mib, p.Show/mib, p.Music/mib)
	}
	return p, nil
}

func freeBytes(dir string) (int64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(dir, &stat); err != nil {
		return 0, fmt.Errorf("statfs %s: %w", dir, err)
	}
	return int64(stat.Bavail) * int64(stat.Bsize), nil
}

type driveImage struct {
	path, fsType, label string
	size                int64
}

func driveImages(dir string, cfg *config.Config, p drivePlan) []driveImage {
	return []driveImage{
		{filepath.Join(dir, "usb_cam.img"), "exfat", "TeslaCam", p.Cam},
		{filepath.Join(dir, "usb_lightshow.img"), "vfat", "Lightshow", p.Show},
		{filepath.Join(dir, "usb_music.img"), "vfat", "Music", p.Music},
	}
}

// setupDiskImages creates the drive images that are missing. TeslaCam gets what the others leave.
func setupDiskImages(dir string, cfg *config.Config) error {
	setupLog("Creating disk images...")
	avail, err := freeBytes(dir)
	if err != nil {
		return err
	}
	plan, err := planDrives(avail, cfg)
	if err != nil && !exists(filepath.Join(dir, "usb_cam.img")) {
		return err
	}
	for _, img := range driveImages(dir, cfg, plan) {
		if exists(img.path) {
			setupWarn("%s image already exists, skipping", img.label)
			continue
		}
		if img.size <= 0 {
			setupLog("Skipping %s image (disabled in config)", img.label)
			continue
		}
		setupLog("Creating %s image (%d MB)...", img.label, img.size/mib)
		if err := createSparseFile(img.path, img.size); err != nil {
			return fmt.Errorf("create %s: %w", img.label, err)
		}
		mkfs := []string{"mkfs.vfat", "-F", "32", "-n", img.label, img.path}
		if img.fsType == "exfat" {
			mkfs = []string{"mkfs.exfat", "-n", img.label, img.path}
		}
		if err := runCmd(mkfs[0], mkfs[1:]...); err != nil {
			_ = os.Remove(img.path) // no filesystem: the next run must not take it for a drive
			return fmt.Errorf("%s %s: %w", mkfs[0], img.label, err)
		}
	}
	setupLog("Disk images created")
	return nil
}

// drivesDiffer says whether the drives are not what config.yaml asks for: a size written there is another one, or a
// drive that is on does not exist. A blank size is Argus's choice at the time and never differs.
func drivesDiffer(dir string, cfg *config.Config) bool {
	for _, d := range []struct {
		name, size string
		on         bool
	}{{"usb_lightshow.img", cfg.Setup.Part2Size, cfg.DiskImages.Part2Enabled}, {"usb_music.img", cfg.Setup.Part3Size, cfg.DiskImages.MusicEnabled}} {
		if !d.on {
			continue
		}
		fi, err := os.Stat(filepath.Join(dir, d.name))
		if err != nil {
			return true
		}
		if n := parseSizeToBytes(d.size); n > 0 && n/mib != fi.Size()/mib {
			return true
		}
	}
	return false
}

// checkDrives says whether the drives config.yaml asks for would fit once the ones there are now are gone.
func checkDrives(cfg *config.Config) error {
	avail, err := freeBytes(cfg.GadgetDir)
	if err != nil {
		return err
	}
	for _, img := range driveImages(cfg.GadgetDir, cfg, drivePlan{}) {
		var st syscall.Stat_t
		if syscall.Stat(img.path, &st) == nil {
			avail += st.Blocks * 512
		}
	}
	_, err = planDrives(avail, cfg)
	return err
}

// recreateDrives makes all the drives again as config.yaml says. It erases them. It checks that they fit first.
func recreateDrives(cfg *config.Config) error {
	if err := checkDrives(cfg); err != nil {
		return err
	}
	dir := cfg.GadgetDir
	images := driveImages(dir, cfg, drivePlan{})
	m := mode.NewService(cfg)
	if err := m.ReleaseDrives(); err != nil {
		return fmt.Errorf("take the drives from the car: %w", err)
	}
	for _, img := range images {
		if err := os.Remove(img.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := setupDiskImages(dir, cfg); err != nil {
		return err
	}
	if err := setupSeedFolders(dir, cfg); err != nil {
		return err
	}
	return m.SwitchToPresent()
}
