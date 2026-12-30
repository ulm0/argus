package slots

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/unix"
)

type card struct {
	*os.File
	path string
}

// OpenCard opens the whole card.
func OpenCard(path string) (Disk, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	return &card{f, path}, nil
}

func (c *card) DropCache(off, n int64) error {
	return unix.Fadvise(int(c.Fd()), off, n, unix.FADV_DONTNEED)
}

// WriteSector0 needs its own O_DIRECT descriptor and an aligned buffer: the table must reach the card in one write.
func (c *card) WriteSector0(t *table) error {
	fd, err := unix.Open(c.path, unix.O_RDWR|unix.O_DIRECT|unix.O_SYNC|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	const align = 4096
	raw := make([]byte, 2*align)
	off := (align - int(uintptr(unsafe.Pointer(&raw[0]))%align)) % align
	buf := raw[off : off+sectorSize]
	copy(buf, t[:])
	if n, err := unix.Pwrite(fd, buf, 0); err != nil {
		return err
	} else if n != sectorSize {
		return errors.New("short write")
	}
	return unix.Fsync(fd)
}

// RebootInto restarts the board. Entry 0 is a plain restart; N boots partition N on the next boot only (the kernel's
// patch, deploy/zero2w/kernel/patches/0001). The file systems are synced, not unmounted: ARGUSDATA replays its journal.
func RebootInto(entry int) error {
	unix.Sync()
	if entry == 0 {
		return unix.Reboot(unix.LINUX_REBOOT_CMD_RESTART)
	}
	arg, err := unix.BytePtrFromString(strconv.Itoa(entry))
	if err != nil {
		return err
	}
	_, _, e := unix.Syscall6(unix.SYS_REBOOT, unix.LINUX_REBOOT_MAGIC1, unix.LINUX_REBOOT_MAGIC2,
		unix.LINUX_REBOOT_CMD_RESTART2, uintptr(unsafe.Pointer(arg)), 0, 0)
	runtime.KeepAlive(arg)
	return e
}

// FreeSpace is what is free in dir's file system.
func FreeSpace(dir string) (uint64, error) {
	var s unix.Statfs_t
	if err := unix.Statfs(dir, &s); err != nil {
		return 0, err
	}
	return s.Bavail * uint64(s.Bsize), nil
}

var rootSlot = regexp.MustCompile(`linear /dev/(mmcblk0p[23]) `)

// ThisBoot reads which slot this boot runs and what it calls itself. Its command line maps the root from the slot's
// partition; sysfs has that partition's place as it was when the kernel started, whatever a commit changed since.
func ThisBoot() (running Span, release, bootID string, err error) {
	raw, err := os.ReadFile("/proc/cmdline")
	if err != nil {
		return running, "", "", err
	}
	m := rootSlot.FindStringSubmatch(string(raw))
	if m == nil {
		return running, "", "", errors.New("the root is not in a slot: this card has one system slot")
	}
	for _, f := range strings.Fields(string(raw)) {
		if v, ok := strings.CutPrefix(f, "argus.release="); ok {
			release = v
		}
	}
	for name, v := range map[string]*int64{"start": &running.Start, "size": &running.Size} {
		b, err := os.ReadFile(filepath.Join("/sys/class/block", m[1], name))
		if err != nil {
			return running, "", "", err
		}
		n, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
		if err != nil {
			return running, "", "", fmt.Errorf("%s of %s: %w", name, m[1], err)
		}
		*v = n * sectorSize
	}
	id, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return running, release, strings.TrimSpace(string(id)), err
}
