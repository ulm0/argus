//go:build !linux

package clock

import (
	"errors"
	"time"
)

func set(time.Time) error { return errors.New("not supported on this platform (Linux only)") }
