// Package platform tells which OS Argus runs on: Raspberry Pi OS (systemd,
// NetworkManager, the journal), where `argus setup` installed it, or the
// LinuxKit image, where helpers such as smbd run as LinuxKit services that
// Argus starts and stops with LinuxKit's own `service` tool.
package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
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

// Service starts or stops a service declared in the LinuxKit image's YAML,
// through LinuxKit's `service` tool (containerd). Starting a running service
// and stopping a stopped one are not errors.
func Service(action, name string) error {
	out, err := exec.Command("service", action, name).CombinedOutput()
	if err == nil {
		return nil
	}
	msg := string(out)
	if (action == "start" && strings.Contains(msg, "already exists")) ||
		(action == "stop" && strings.Contains(msg, "not found")) {
		return nil
	}
	return fmt.Errorf("service %s %s: %w: %s", action, name, err, strings.TrimSpace(msg))
}
