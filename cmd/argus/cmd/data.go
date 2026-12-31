package cmd

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"

	"github.com/ulm0/argus/internal/platform"
)

// The card's partitions (deploy/zero2w/scripts/mkimg.sh). p2 and p3 are the system slots, each with its root inside.
const (
	cardDisk     = "mmcblk0"
	cardBootPart = "mmcblk0p1" // ARGUSBOOT, FAT
	cardDataPart = "mmcblk0p4" // ARGUSDATA, ext4, the last partition
	cardDataNum  = 4
	swapSize     = 1 << 30
	// growing gains nothing below this (sectors): a card the image was written to as is
	growMinSectors = 8192
)

// NewDataCmd mounts the card's data and boot partitions on the LinuxKit image, as the first onboot step: it grows
// ARGUSDATA to the end of the card on the first boot, checks it after a power cut, and turns on the swap file that
// fsck of a large exFAT drive needs on 512 MB (as argus setup's on Raspberry Pi OS). /var is bound rshared, so the
// mounts reach the host and every later container.
func NewDataCmd() *cobra.Command {
	return &cobra.Command{
		Use:    "data",
		Short:  "Mount the data and boot partitions (LinuxKit image, onboot)",
		Hidden: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !platform.LinuxKit() {
				return errors.New("data runs on the Argus LinuxKit image only")
			}
			return mountData()
		},
	}
}

func mountData() error {
	data, boot := "/dev/"+cardDataPart, "/dev/"+cardBootPart
	if err := growData(); err != nil {
		// a card that cannot grow still boots, with the image's small data partition
		fmt.Fprintf(os.Stderr, "data: not grown: %v\n", err)
	}
	// after a power cut: fix what the journal did not (exit 1 = errors fixed)
	if err := e2fsck(data, "-p"); err != nil {
		return err
	}
	for _, m := range []struct {
		dev, dir, fs string
		flags        uintptr
		opts         string
	}{
		// lazytime: the car writes a drive image all the time, and each write would put its new time in the journal
		{data, imageDataDir, "ext4", unix.MS_NOATIME | unix.MS_LAZYTIME, "errors=remount-ro"},
		{boot, imageBootDir, "vfat", unix.MS_RDONLY, "umask=022"},
	} {
		if err := os.MkdirAll(m.dir, 0755); err != nil {
			return err
		}
		if m.dir == imageBootDir && exists(filepath.Join(imageDataDir, configSaving)) {
			// a power cut in the middle of a save (bootvolume.go): repair the FAT before it is written again. Exit 1 = repaired
			if out, err := exec.Command("fsck.vfat", "-a", m.dev).CombinedOutput(); err != nil {
				fmt.Printf("data: fsck of ARGUSBOOT: %v: %s\n", err, strings.TrimSpace(string(out)))
			}
		}
		if err := unix.Mount(m.dev, m.dir, m.fs, m.flags, m.opts); err != nil {
			return fmt.Errorf("mount %s on %s: %w", m.dev, m.dir, err)
		}
	}
	if err := swapOn(filepath.Join(imageDataDir, "swapfile")); err != nil {
		fmt.Fprintf(os.Stderr, "data: no swap: %v\n", err)
	}
	return nil
}

// growData gives ARGUSDATA the rest of the card: its MBR entry, the kernel's view (BLKPG), then the filesystem.
func growData() error {
	disk, err := sysfsInt(cardDisk, "size")
	if err != nil {
		return err
	}
	start, err := sysfsInt(cardDataPart, "start")
	if err != nil {
		return err
	}
	size, err := sysfsInt(cardDataPart, "size")
	if err != nil {
		return err
	}
	if start > math.MaxUint32 {
		return fmt.Errorf("%s starts past what an MBR can address", cardDataPart)
	}
	grown := min(disk-start, math.MaxUint32) // an MBR entry holds 32-bit sector counts
	if grown-size < growMinSectors {
		return nil
	}
	fmt.Printf("data: growing %s to the end of %s\n", cardDataPart, cardDisk)
	f, err := os.OpenFile("/dev/"+cardDisk, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	mbr := make([]byte, 512)
	if _, err := f.ReadAt(mbr, 0); err != nil {
		return err
	}
	if err := growMBREntry(mbr, cardDataNum, uint32(start), uint32(grown)); err != nil {
		return err
	}
	if _, err := f.WriteAt(mbr, 0); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := blkpgResize(f, cardDataNum, start*512, grown*512); err != nil {
		return err
	}
	data := "/dev/" + cardDataPart
	if err := e2fsck(data, "-f", "-y"); err != nil {
		return err
	}
	if out, err := exec.Command("resize2fs", data).CombinedOutput(); err != nil {
		return fmt.Errorf("resize2fs: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// growMBREntry sets partition n's size in an MBR, after checking it starts where the kernel says.
func growMBREntry(mbr []byte, n int, start, size uint32) error {
	if len(mbr) < 512 || mbr[510] != 0x55 || mbr[511] != 0xAA {
		return errors.New("no MBR on the card")
	}
	e := mbr[446+16*(n-1):]
	if got := binary.LittleEndian.Uint32(e[8:]); got != start {
		return fmt.Errorf("MBR partition %d starts at %d, the kernel says %d", n, got, start)
	}
	binary.LittleEndian.PutUint32(e[12:], size)
	return nil
}

// blkpgResize tells the kernel a partition's new size (<linux/blkpg.h>; what partx -u does).
func blkpgResize(disk *os.File, n int, start, length int64) error {
	part := struct {
		Start, Length int64
		Pno           int32
		Devname       [64]byte
		Volname       [64]byte
	}{Start: start, Length: length, Pno: int32(n)}
	arg := struct {
		Op, Flags, Datalen int32
		Data               unsafe.Pointer
	}{Op: 3, Datalen: int32(unsafe.Sizeof(part)), Data: unsafe.Pointer(&part)} // BLKPG_RESIZE_PARTITION
	if _, _, e := unix.Syscall(unix.SYS_IOCTL, disk.Fd(), 0x1269, uintptr(unsafe.Pointer(&arg))); e != 0 { // BLKPG
		return fmt.Errorf("BLKPG resize: %w", e)
	}
	return nil
}

func e2fsck(dev string, args ...string) error {
	out, err := exec.Command("e2fsck", append(args, dev)...).CombinedOutput()
	var ee *exec.ExitError
	if err == nil || errors.As(err, &ee) && ee.ExitCode() == 1 {
		return nil
	}
	return fmt.Errorf("e2fsck %s: %w: %s", dev, err, strings.TrimSpace(string(out)))
}

func sysfsInt(dev, name string) (int64, error) {
	b, err := os.ReadFile(filepath.Join("/sys/class/block", dev, name))
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
}

// swapOn creates the swap file once (allocated, then mkswap's header) and turns it on.
func swapOn(path string) error {
	if !exists(path) {
		f, err := os.OpenFile(path+".tmp", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
		if err != nil {
			return err
		}
		err = unix.Fallocate(int(f.Fd()), 0, 0, swapSize)
		if err == nil {
			_, err = f.WriteAt(swapHeader(os.Getpagesize(), swapSize), 0)
		}
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = os.Rename(path+".tmp", path)
		}
		if err != nil {
			os.Remove(path + ".tmp")
			return err
		}
	}
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return err
	}
	if _, _, e := unix.Syscall(unix.SYS_SWAPON, uintptr(unsafe.Pointer(p)), 0, 0); e != 0 {
		return fmt.Errorf("swapon %s: %w", path, e)
	}
	return nil
}

// swapHeader is the first page of a swap area, as mkswap writes it (<linux/swap.h>, union swap_header): version 1,
// the last usable page, no bad pages, and the SWAPSPACE2 magic at the end of the page.
func swapHeader(pageSize int, size int64) []byte {
	h := make([]byte, pageSize)
	binary.LittleEndian.PutUint32(h[1024:], 1)
	binary.LittleEndian.PutUint32(h[1028:], uint32(size/int64(pageSize)-1))
	copy(h[pageSize-10:], "SWAPSPACE2")
	return h
}
