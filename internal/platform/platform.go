// Package platform tells which OS Argus runs on: Raspberry Pi OS (systemd,
// NetworkManager, the journal), where `argus setup` installed it, or the
// LinuxKit image, where Argus runs its helpers (smbd, wpa_supplicant...) as
// its own supervised children (daemons.go).
package platform

import (
	"errors"
	"os"
)

// Env is the variable the LinuxKit image sets in Argus's service.
const Env = "ARGUS_PLATFORM"

// ErrLinuxKit is returned by actions that only exist on Raspberry Pi OS.
var ErrLinuxKit = errors.New("not available on the Argus LinuxKit image")

// LinuxKit reports whether Argus runs on the LinuxKit image. The image says so
// explicitly; guessing from the filesystem would misfire on a hand-built system.
func LinuxKit() bool {
	return os.Getenv(Env) == "linuxkit"
}
