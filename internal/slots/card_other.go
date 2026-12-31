//go:build !linux

package slots

import "errors"

var errLinux = errors.New("updates in place need the Argus image (Linux only)")

// OpenCard is not supported here.
func OpenCard(string) (Disk, error) { return nil, errLinux }

// RebootInto is not supported here.
func RebootInto(int) error { return errLinux }

// FreeSpace is not supported here.
func FreeSpace(string) (uint64, error) { return 0, errLinux }

// ThisBoot is not supported here.
func ThisBoot() (Span, string, string, error) { return Span{}, "", "", errLinux }
