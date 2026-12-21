//go:build linux

package watchdog

import (
	"fmt"
	"os"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/ulm0/argus/internal/logger"
)

const devicePath = "/dev/watchdog"

// <linux/watchdog.h>: _IOWR('W', 6, int) and _IOR('W', 7, int).
const (
	wdiocSetTimeout = 0xC0045706
	wdiocGetTimeout = 0x80045707
)

var (
	devMu   sync.Mutex
	devStop chan struct{}
	devDone chan struct{}
)

// applyDevice pets /dev/watchdog from Argus itself on the LinuxKit image, which
// has no watchdog daemon. A LinuxKit service is stopped with SIGKILL, which
// would skip the magic close and reset the board; here disabling writes 'V'
// first. If Argus dies, the kernel resets the board, which is the point.
func applyDevice(enabled bool, timeoutSec int) error {
	devMu.Lock()
	defer devMu.Unlock()

	if devStop != nil {
		close(devStop)
		<-devDone
		devStop, devDone = nil, nil
	}
	if !enabled {
		return nil
	}

	f, err := os.OpenFile(devicePath, os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("open %s: %w", devicePath, err)
	}
	fd := int(f.Fd())
	// bcm2835_wdt caps the timeout at 15 s and rejects more; keep its own then.
	if err := unix.IoctlSetPointerInt(fd, wdiocSetTimeout, timeoutSec); err != nil {
		logger.L.WithError(err).WithField("timeout", timeoutSec).Warn("watchdog: hardware timeout not set")
	}
	actual, err := unix.IoctlGetInt(fd, wdiocGetTimeout)
	if err != nil || actual < 3 {
		actual = 3
	}

	devStop, devDone = make(chan struct{}), make(chan struct{})
	go pet(f, time.Duration(actual)*time.Second/3, devStop, devDone)
	return nil
}

func pet(f *os.File, every time.Duration, stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if _, err := f.Write([]byte{0}); err != nil {
			logger.L.WithError(err).Warn("watchdog: keepalive failed")
		}
		select {
		case <-t.C:
		case <-stop:
			// Magic close: the driver stops the timer instead of resetting.
			_, _ = f.Write([]byte("V"))
			_ = f.Close()
			return
		}
	}
}
