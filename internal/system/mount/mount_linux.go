//go:build linux

package mount

import (
	"fmt"
	"os"
	"runtime"
	"syscall"

	"github.com/ulm0/argus/internal/logger"
	"golang.org/x/sys/unix"
)

func (m *Manager) mountLoopUserImpl(source, target, fsType string, uid, gid int, readOnly bool) error {
	flags := uintptr(syscall.MS_NOATIME)
	if readOnly {
		flags |= syscall.MS_RDONLY
	}
	opts := fmt.Sprintf("uid=%d,gid=%d,umask=022", uid, gid)
	switch fsType {
	case "exfat":
		opts += ",iocharset=utf8"
	case "vfat":
		opts += ",iocharset=utf8,shortname=mixed"
	default:
		opts = "ro"
	}
	return inPID1Namespace(func() error {
		return syscall.Mount(source, target, fsType, flags, opts)
	})
}

func (m *Manager) mountImpl(source, target, fsType string, readOnly bool) error {
	flags := uintptr(syscall.MS_NOATIME)
	if readOnly {
		flags |= syscall.MS_RDONLY
	}

	options := ""
	switch fsType {
	case "exfat":
		options = "iocharset=utf8"
	case "vfat":
		options = "iocharset=utf8,shortname=mixed"
	}

	return inPID1Namespace(func() error {
		return syscall.Mount(source, target, fsType, flags, options)
	})
}

func (m *Manager) unmountImpl(target string, lazy bool) error {
	flags := 0
	if lazy {
		flags = syscall.MNT_DETACH
	}
	return inPID1Namespace(func() error {
		return syscall.Unmount(target, flags)
	})
}

func syncFS() {
	syscall.Sync()
}

func inPID1Namespace(fn func() error) error {
	// LockOSThread ensures the Go scheduler does not move this goroutine to a
	// different OS thread between the two setns calls, which would leave the
	// original thread permanently in PID 1's mount namespace.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	nsFd, err := os.Open("/proc/1/ns/mnt")
	if err != nil {
		return fn()
	}
	defer nsFd.Close()

	selfNsFd, err := os.Open("/proc/self/ns/mnt")
	if err != nil {
		return fn()
	}
	defer selfNsFd.Close()

	// When already in PID 1's mount namespace (normal for systemd services
	// without a private mount namespace), setns(..., CLONE_NEWNS) can return
	// EINVAL. Skip the syscall — mounts apply where we already are.
	var selfStat, pid1Stat syscall.Stat_t
	if err := syscall.Fstat(int(selfNsFd.Fd()), &selfStat); err != nil {
		return fn()
	}
	if err := syscall.Fstat(int(nsFd.Fd()), &pid1Stat); err != nil {
		return fn()
	}
	if selfStat.Ino == pid1Stat.Ino && selfStat.Dev == pid1Stat.Dev {
		return fn()
	}

	// Linux 3.8+ requires nstype matching the fd; 0 yields EINVAL. Use
	// CLONE_NEWNS for mount namespaces (see setns(2)).
	if err := unix.Setns(int(nsFd.Fd()), unix.CLONE_NEWNS); err != nil {
		logger.L.WithError(err).Warn("setns failed, running in current namespace")
		return fn()
	}

	result := fn()

	if err := unix.Setns(int(selfNsFd.Fd()), unix.CLONE_NEWNS); err != nil {
		logger.L.WithError(err).Error("failed to restore mount namespace")
	}

	return result
}
