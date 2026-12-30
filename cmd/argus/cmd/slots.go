package cmd

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/services/mode"
	"github.com/ulm0/argus/internal/slots"
	"github.com/ulm0/argus/internal/system/gadget"
	"github.com/ulm0/argus/internal/updater"
)

// newSlotUpdater makes the updater of the LinuxKit image. An error says why this device cannot update in place.
func newSlotUpdater(cfg *config.Config) (*slots.Updater, error) {
	root, err := slots.RootKey()
	if err != nil {
		return nil, err
	}
	running, release, bootID, err := slots.ThisBoot()
	if err != nil {
		return nil, err
	}
	disk, err := slots.OpenCard("/dev/" + cardDisk)
	if err != nil {
		return nil, err
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 30 * time.Second
	return &slots.Updater{
		Disk:    disk,
		Dir:     filepath.Join(imageDataDir, "update"),
		Version: Version,
		Root:    ed25519.PublicKey(root),
		Running: running,
		Release: release,
		BootID:  bootID,
		Healthy: func(ctx context.Context) error { return healthy(ctx, cfg) },
		Online:  updater.IsOnline,
		Prepare: releaseDrives,
		Reboot:  slots.RebootInto,
		Free:    slots.FreeSpace,
		Client:  &http.Client{Transport: transport},
	}, nil
}

// healthy is what an update must do to be kept: the web UI answers and the car has its drives.
func healthy(ctx context.Context, cfg *config.Config) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("http://127.0.0.1:%d/api/auth/status", cfg.Network.WebPort), nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("the web UI does not answer: %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the web UI answers %d", resp.StatusCode)
	}
	// edit mode has no drives on purpose
	if mode.NewService(cfg).CurrentMode().Token != "edit" && !gadget.NewManager().IsPresent() {
		return errors.New("the car's drives are not up")
	}
	return nil
}

// releaseDrives takes the drives away from the car before the restart, as unplugging them would: what it wrote is then
// in the images, and the sync before the reboot puts it on the card.
func releaseDrives() error {
	g := gadget.NewManager()
	if !g.IsPresent() {
		return nil
	}
	if err := g.Unbind(); err != nil {
		return fmt.Errorf("take the drives from the car: %w", err)
	}
	time.Sleep(500 * time.Millisecond)
	return nil
}
