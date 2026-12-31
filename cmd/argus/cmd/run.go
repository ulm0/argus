package cmd

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	_ "time/tzdata" // the card image has no time zone files

	"github.com/spf13/cobra"
	"github.com/ulm0/argus/internal/api"
	"github.com/ulm0/argus/internal/api/handlers"
	"github.com/ulm0/argus/internal/boot"
	"github.com/ulm0/argus/internal/config"
	"github.com/ulm0/argus/internal/logger"
	"github.com/ulm0/argus/internal/platform"
	"github.com/ulm0/argus/internal/services/archive"
	"github.com/ulm0/argus/internal/services/chime"
	"github.com/ulm0/argus/internal/services/mode"
	"github.com/ulm0/argus/internal/services/telegram"
	"github.com/ulm0/argus/internal/services/webhook"
	"github.com/ulm0/argus/internal/slots"
	"github.com/ulm0/argus/internal/system/ap"
	"github.com/ulm0/argus/internal/system/clock"
	"github.com/ulm0/argus/internal/system/mdns"
	"github.com/ulm0/argus/internal/system/network"
	"github.com/ulm0/argus/internal/system/watchdog"
	"github.com/ulm0/argus/internal/system/wifi"
	"github.com/ulm0/argus/internal/updater"
)

func NewRunCmd(webContent *embed.FS) *cobra.Command {
	var cfgPath string

	c := &cobra.Command{
		Use:   "run",
		Short: "Start the Argus web server",
		Long:  "Start the Argus HTTP server serving the web UI and REST API.",
		RunE: func(cmd *cobra.Command, args []string) error {
			resolved := resolveCfgPath(cfgPath, args)
			webFS, err := fs.Sub(*webContent, "web/out")
			if err != nil {
				return fmt.Errorf("failed to access embedded web content: %w", err)
			}
			runCtx, runCancel := context.WithCancel(context.Background())
			defer runCancel()
			if platform.LinuxKit() { // before the config: with an error in it the web UI must still be reachable
				config.Replace = newBootVolume().replace
				clock.Start(runCtx, filepath.Join(imageDataDir, "clock"))
				_ = os.MkdirAll("/run/dbus", 0755) // dbus-daemon's socket directory; it does not create it
				platform.StartDaemons(runCtx, platform.Daemons, 5*time.Second)
				mdns.Start(runCtx)
			}

			if _, err := config.Parse(resolved); err != nil {
				if err := waitForConfig(resolved, err, webFS); err != nil {
					return err
				}
			}
			if err := config.InitGlobal(resolved); err != nil {
				return fmt.Errorf("failed to load config from %s: %w", resolved, err)
			}
			cfg := config.Get()
			if tz := cfg.System.TimeZone; tz != "" {
				if loc, err := time.LoadLocation(tz); err != nil {
					logger.L.WithError(err).Warn("system.time_zone is not a time zone: using the system's")
				} else {
					time.Local = loc
				}
			}

			if !logger.SetLevelFromString(cfg.LogLevel) {
				logger.L.WithField("value", cfg.LogLevel).Warn("invalid log_level in config, falling back to debug")
			}

			logger.L.WithField("gadget_dir", cfg.GadgetDir).WithField("port", cfg.Network.WebPort).Info("Argus starting")

			if cfg.AuthEnabled() && cfg.UsingDefaultAuth() {
				logger.L.Warn("web UI is using the DEFAULT login credentials (admin/argus) — change auth_username/auth_password in config.yaml or the Settings page")
			}
			if cfg.Network.SambaPassword == config.DefaultSambaPassword {
				logger.L.Warn("Samba is using the DEFAULT password — change network.samba_password in config.yaml")
			}
			if cfg.OfflineAP.Passphrase == config.DefaultAPPassphrase {
				logger.L.Warn("the offline access point is using the DEFAULT passphrase — anyone nearby can join; change offline_ap.passphrase in config.yaml")
			}
			if !cfg.AuthEnabled() {
				logger.L.Warn("web UI authentication is DISABLED (auth_enabled: false) — anyone who can reach the port has full control")
			}

			if runtime.GOOS == "linux" {
				if err := watchdog.ApplyDaemon(cfg.System.WatchdogEnabled, cfg.System.WatchdogTimeoutSec); err != nil {
					logger.L.WithError(err).Warn("watchdog daemon configure failed")
				}
			}

			handlers.SetVersionProvider(func() string { return Version })

			network.NewOptimizer().Apply()
			if cfg.System.ReapplySysctlOnStart {
				applyStartupSysctl()
			}

			if platform.LinuxKit() {
				if err := imageDriveImages(cfg); err != nil {
					logger.L.WithError(err).Error("drive images not created: the car sees no drive")
				}
			}

			tgSvc := telegram.NewService(cfg)
			tgSvc.Start(runCtx)

			webhookSvc := webhook.NewService(cfg)
			webhookSvc.Start(runCtx)

			sentryEventsH := handlers.NewSentryEventsHandler(cfg)
			sentryEventsH.Start(runCtx)

			modeSvc := mode.NewService(cfg)
			chSvc := chime.NewService(cfg)
			if cfg.Installation.BootBlockUntilReady {
				boot.RunStartupSequence(runCtx, cfg, modeSvc, chSvc)
			} else {
				go boot.RunStartupSequence(runCtx, cfg, modeSvc, chSvc)
			}

			apMgr := ap.NewManager(cfg)
			if cfg.OfflineAP.Enabled {
				wifiMon := wifi.NewMonitor(cfg)
				wifiMon.SetCallbacks(
					func() { _ = apMgr.StartAP() },
					func() { _ = apMgr.StopAP() },
				)
				wifiMon.Start(runCtx)
			}

			go func() {
				t := time.NewTicker(1 * time.Minute)
				defer t.Stop()
				for {
					select {
					case <-runCtx.Done():
						return
					case <-t.C:
						chSvc.RunSchedulerTick(runCtx)
					}
				}
			}()

			go func() {
				t := time.NewTicker(30 * time.Second)
				defer t.Stop()
				for {
					select {
					case <-runCtx.Done():
						return
					case <-t.C:
						if err := modeSvc.RefreshCamView(); err != nil {
							logger.L.WithError(err).Warn("refresh the read-only TeslaCam view")
						}
					}
				}
			}()

			archiveSvc := archive.NewService(cfg)
			archiveSvc.Start(runCtx)

			var slotUpdater *slots.Updater
			var noUpdates error
			if platform.LinuxKit() {
				if slotUpdater, noUpdates = newSlotUpdater(cfg); noUpdates != nil {
					logger.L.WithError(noUpdates).Warn("updates in place are off")
				} else {
					go func() {
						if err := slotUpdater.Resume(runCtx); err != nil && runCtx.Err() == nil {
							logger.L.WithError(err).Error("the last update was not finished")
						}
					}()
				}
			}
			go checkForUpdates(runCtx, cfg)

			router := api.NewRouter(cfg, webFS, tgSvc, sentryEventsH, webhookSvc, apMgr, chSvc, archiveSvc,
				handlers.NewUpdateHandler(slotUpdater, noUpdates),
				handlers.NewDrivesHandler(cfg, handlers.Drives{
					Check:    func() error { return checkDrives(cfg) },
					Differ:   func() bool { return drivesDiffer(cfg.GadgetDir, cfg) },
					Recreate: func() error { return recreateDrives(cfg) },
				}))

			addr := fmt.Sprintf(":%d", cfg.Network.WebPort)
			server := &http.Server{
				Addr:    addr,
				Handler: router,
				// Bound header reads/size so a slow-header (slowloris) client can't
				// tie up a connection on the single-core Pi. No Write/IdleTimeout
				// on purpose — those would cut off the long-lived SSE streams
				// (/api/logs, /api/events/stream).
				ReadHeaderTimeout: 10 * time.Second,
				MaxHeaderBytes:    1 << 20,
			}

			sigCh := make(chan os.Signal, 1)
			signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

			shutdownDone := make(chan struct{})
			go func() {
				sig := <-sigCh
				logger.L.WithField("signal", sig).Info("received signal, shutting down")
				runCancel()
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				if err := server.Shutdown(ctx); err != nil {
					logger.L.WithError(err).Warn("graceful shutdown timed out")
				}
				tgSvc.Stop()
				webhookSvc.Stop()
				close(shutdownDone)
			}()

			logger.L.WithField("addr", addr).Info("listening")
			if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				return fmt.Errorf("server error: %w", err)
			}
			// ListenAndServe only returns ErrServerClosed after the signal
			// goroutine called server.Shutdown; wait for that drain to finish
			// before exiting so in-flight requests aren't cut off.
			<-shutdownDone
			logger.L.Info("Argus stopped")
			return nil
		},
	}

	c.Flags().StringVarP(&cfgPath, "config", "c", "", "path to config.yaml (also reads ARGUS_CONFIG env var)")
	return c
}

// resolveCfgPath returns the config path from flag, positional arg, env var, or auto-detection.
func resolveCfgPath(flagVal string, args []string) string {
	if flagVal != "" {
		return flagVal
	}
	if len(args) > 0 {
		return args[0]
	}
	if p := os.Getenv("ARGUS_CONFIG"); p != "" {
		return p
	}
	// Check ~/.argus/config.yaml first (standard hidden data dir)
	if home, err := os.UserHomeDir(); err == nil {
		candidate := filepath.Join(home, ".argus", "config.yaml")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	exe, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(exe)
		for _, rel := range []string{"config.yaml", "../../config.yaml"} {
			candidate := filepath.Join(dir, rel)
			if _, err := os.Stat(candidate); err == nil {
				return candidate
			}
		}
	}
	if _, err := os.Stat("config.yaml"); err == nil {
		return "config.yaml"
	}
	logger.L.Fatal("cannot find config.yaml — pass --config or set ARGUS_CONFIG")
	return ""
}

// checkForUpdates checks once at startup on Raspberry Pi OS. On the LinuxKit image Argus starts before the Wi-Fi is up
// and stays up for days: there it waits for the network, and checks once a day.
func checkForUpdates(ctx context.Context, cfg *config.Config) {
	if !platform.LinuxKit() {
		if cfg.CheckUpdateOnStartup() && updater.IsOnline() {
			checkForUpdate(cfg)
		}
		return
	}
	var checked time.Time
	for {
		if cfg.CheckUpdateOnStartup() && (checked.IsZero() || time.Since(checked) > 24*time.Hour) && updater.IsOnline() {
			// a new release has no update file for some minutes, while its image builds: ask again soon
			checked = time.Now()
			if !checkForUpdate(cfg) {
				checked = checked.Add(-23 * time.Hour)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}

// checkForUpdate checks GitHub for a newer release, logs and optionally notifies via Telegram (once per release), then
// auto-installs if opted in. It says whether it got an answer. The image never installs by itself: a restart interrupts the car's recording.
func checkForUpdate(cfg *config.Config) (ok bool) {
	release, err := updater.CheckLatest(Version)
	if err != nil {
		logger.L.WithError(err).Warn("update check failed")
		return false
	}
	if release == nil {
		return true
	}
	if p := updater.GetPendingRelease(); p != nil && p.Version == release.Version {
		return true
	}

	how := "Run `sudo argus upgrade` to update."
	if platform.LinuxKit() {
		how = "Install it from Settings, Updates."
	}
	logger.L.WithField("latest", release.Version).WithField("current", Version).Info("new Argus version available. " + how)
	updater.SetPendingRelease(release)

	if cfg.Telegram.Enabled {
		msg := fmt.Sprintf("New Argus version available: %s (current: %s). %s", release.Version, Version, how)
		tg := telegram.NewService(cfg)
		if err := tg.NotifyText(msg); err != nil {
			logger.L.WithError(err).Warn("Telegram update notification failed")
		}
	}

	if cfg.Update.AutoUpdate && !platform.LinuxKit() {
		logger.L.Info("auto-update enabled — installing")
		if err := updater.Install(release); err != nil {
			logger.L.WithError(err).Error("auto-update failed")
		}
	}
	return true
}

func applyStartupSysctl() {
	path := "/etc/sysctl.d/99-argus.conf"
	if _, err := os.Stat(path); err != nil {
		return
	}
	if out, err := exec.Command("sysctl", "-p", path).CombinedOutput(); err != nil {
		logger.L.WithError(err).WithField("output", string(out)).Warn("reapply sysctl failed")
	}
}
