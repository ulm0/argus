# Argus

[![GitHub Release](https://img.shields.io/github/v/release/ulm0/argus?sort=semver&display_name=tag&style=flat-square)](https://github.com/ulm0/argus/releases/latest) [![GitHub Actions Workflow Status](https://img.shields.io/github/actions/workflow/status/ulm0/argus/release.yml?style=flat-square)](https://github.com/ulm0/argus/actions/workflows/release.yml) [![License](https://img.shields.io/github/license/ulm0/argus?style=flat-square)](https://github.com/ulm0/argus/blob/main/LICENSE) ![GitHub Downloads (all assets, all releases)](https://img.shields.io/github/downloads/ulm0/argus/total?style=flat-square) 

Argus is an edge-optimized Tesla Dashcam and Sentry Mode manager implemented as a **single Go binary** with an embedded web UI. It is designed for unattended, in-car operation with low CPU and RAM footprint.

**Documentation: [ulm0.com/argus](https://ulm0.com/argus/)** (how to install it, use it in the car, and every setting)

<p align="center">
  <img src="docs/screenshots/home.png" width="22%" alt="Home: USB mode, connectivity and power">
  <img src="docs/screenshots/videos.png" width="22%" alt="Videos: Sentry and saved clips by day">
  <img src="docs/screenshots/chimes.png" width="22%" alt="Lock chimes">
  <img src="docs/screenshots/analytics.png" width="22%" alt="Analytics: storage health and recording time">
</p>

<p align="center">
  <img src="docs/screenshots/desktop.png" width="90%" alt="The web UI on a wide screen: navigation, videos and the device panel">
</p>

<sub>The web UI with sample data.</sub>

## What Argus does

Argus turns a Raspberry Pi into a Tesla-compatible multi-LUN USB storage device while also exposing a local web UI for management:

- Presents TeslaCam/LightShow/Music storage over USB gadget mode
- Supports mode switching between:
  - **Present mode** (Tesla-facing USB gadget)
  - **Edit mode** (RW mounts + Samba/file management)
- Provides a web interface for:
  - Video/event browsing with playback, telemetry overlay, and downloads
  - Chimes/lightshows/wraps/music management
  - Cleanup policies and analytics
  - WiFi, Bluetooth, AP, Samba, Telegram, and webhook configuration
  - Runtime settings
  - Session-based login (you choose the password on the first visit)
- Includes unattended reliability features:
  - Startup boot pipeline
  - Optional fsck checks on boot
  - Optional cleanup on boot
  - Optional random chime selection on boot
  - Hardware watchdog integration
  - AP fallback with WiFi reconnect monitoring
  - Telegram and webhook alerting for Sentry events

## Architecture

- **Backend:** Go (USB gadget, mounts, loops, Samba orchestration, AP/Wi-Fi, Bluetooth, Telegram, webhook, scheduler)
- **Frontend:** Next.js static export embedded in the Go binary
- **Delivery model:** single self-contained executable
- **Configuration:** every setting is in one `config.yaml`; setup, the web UI and hand edits all change that file

## Requirements

### Recommended hardware

- Raspberry Pi Zero 2 W (primary target)
- microSD with enough space for OS + image files
- Reliable data USB cable (not charge-only)

### OS support

Argus is intended to run on **Raspberry Pi OS Lite** for unattended deployments.
For the Raspberry Pi Zero 2 W there is also a ready-made card image, with Argus on a read-only LinuxKit system
([below](#ready-made-image-raspberry-pi-zero-2-w)).

### Runtime requirements

- Linux kernel with USB OTG gadget support (`dwc2`, `libcomposite`, `configfs`)
- systemd
- root privileges for setup/system operations

## Project structure

```text
cmd/argus/        Go entrypoint + CLI commands
internal/         API, services, system integrations
web/              Next.js frontend source
site/             The documentation site (Hugo)
config.yaml       The annotated config every new install starts from
scripts/          install-argus.sh (one-command install from GitHub)
Makefile          Build/test orchestration
```

## CLI commands

```bash
argus run [--config path]
argus generate [--output path] [--force]
argus setup [--dir path] [--show-size 10G] [--music-size 32G]
argus status
argus logs [-f] [-n 100]
argus mode present|edit
argus config [edit]
argus restart
argus upgrade [--yes] [--force]
argus remove [--yes] [--keep-images]
argus refresh-service
argus version
```

## Installation

Argus works the same on both systems. Only the first steps differ:

| | Raspberry Pi OS | Card image (Zero 2 W) |
|---|---|---|
| 1. Get Argus | Install the binary (below) | Flash it with Raspberry Pi Imager ([how](deploy/zero2w/README.md#flashing)) |
| 2. `config.yaml` | `argus generate` writes `~/.argus/config.yaml` | It is on the card's `ARGUSBOOT` volume |
| 3. Edit it, if you want to | Drive sizes, passwords, everything else | The same, on your computer |
| 4. Start | `sudo argus setup` | Put the card in the Pi and power it |
| 5. Open `http://<hostname>.local` | The first visit asks you to choose a password | The same |
| Update | **Settings, Updates** in the web UI | The same |

You can leave `config.yaml` as it is: every setting has a default, and most can be changed in the web UI later.

### Raspberry Pi OS

```bash
curl -fsSL https://raw.githubusercontent.com/ulm0/argus/main/scripts/install-argus.sh | sudo bash
argus generate        # optional: edit ~/.argus/config.yaml before the next step
sudo argus setup
```

This installs the **latest release** binary for your CPU (`arm64` / `armv7` / `armv6`). If you prefer not to pipe from the network, clone the repo and run `sudo bash scripts/install-argus.sh`, or open the [releases page](https://github.com/ulm0/argus/releases/latest) and `sudo install -m 0755` the `argus_*_linux_*` file that matches your Pi. `sudo argus upgrade` updates it from a terminal.

### Card image (Raspberry Pi Zero 2 W)

Each release attaches `argus-zero2w.img.xz`, a card image with Argus already set up: no Raspberry Pi OS, no
`argus setup`. See [`deploy/zero2w/README.md`](deploy/zero2w/README.md).

### Accessing the web UI

Browse to the device on the configured `web_port` (default `80`) — over your WiFi
or the offline AP. The UI is protected by a session login:

- **The first visit asks for a password** (at least 8 characters) and saves it in `config.yaml`. Until then nothing else
  works, but anyone on your network could be first: open it soon after installing. You can also write
  `auth_password` in `config.yaml` before the first start.
- **Forgot it?** Set `auth_password: ""` in `config.yaml` and restart Argus. The next visit asks for a new one, and every
  old session ends.
- The Samba password and the access point's passphrase are random unless you set them. Read them in `config.yaml`.
- Set `auth_enabled: false` under `web:` to disable the login entirely (only do
  this on a fully trusted, isolated network).

Sessions are stateless cookies signed with `web.secret_key` (auto-generated on
first run), `HttpOnly` + `SameSite=Strict`, and marked `Secure` automatically
when Argus is reached over HTTPS (e.g. behind a TLS reverse proxy).

The API also rejects requests whose `Host` header isn't a local identity (an IP,
`localhost`, a bare name, or `*.local` / `*.lan`) as a DNS-rebinding defense. If
you front Argus with a reverse proxy on a real domain, add that hostname to
`web.allowed_hosts`.

### Setup options

| Flag | Default | Description |
|---|---|---|
| `--dir` | `~/.argus/` | Data directory |
| `--config` | `<dir>/config.yaml` | Config file path |
| `--show-size` | (`ARGUS_SHOW_SIZE`) | LightShow drive size, saved as `setup.part2_size` |
| `--music-size` | (`ARGUS_MUSIC_SIZE`) | Music drive size, saved as `setup.part3_size` |

Left blank, light shows get up to 10 GB and music up to 32 GB, less on a small card; TeslaCam gets the rest.

## Build and development

```bash
make deps
make all
make test
```

Frontend dev:

```bash
cd web
pnpm dev
```

Backend dev:

```bash
go run ./cmd/argus run config.yaml
```

## Configuration

Every setting is in `config.yaml`: `~/.argus/config.yaml` on Raspberry Pi OS, and on the `ARGUSBOOT` volume of the card
image. The annotated [`config.yaml`](config.yaml) in this repository explains each one.

- The web UI writes to the same file and keeps your comments. The latest change wins.
- A change made by hand applies the next time Argus starts.
- With a mistake in the file, Argus uses no settings at all: the web UI shows only the error and its line, and the car keeps
  its drives.
- **Drive sizes** are the exception: changing them erases every drive, so nothing happens until you confirm it in
  **Settings, Drives**.
- Wi-Fi networks are not in it: the system stores them.

### Main sections

| Section | Purpose |
|---|---|
| `installation` | startup behavior, target user, mount dir, archive path |
| `disk_images` | image names, partition toggles, fsck boot option |
| `network` | web port, Samba password |
| `web` | UI login (`auth_enabled`, `auth_username`, `auth_password`), `allowed_hosts`, upload limits, chime/lightshow folders, signing `secret_key` |
| `offline_ap` | AP fallback behavior, force mode, internet sharing |
| `system` | watchdog + sysctl startup behavior |
| `telegram` | alerting configuration, video quality, offline queueing |
| `webhook` | HTTP callback URL and HMAC-SHA256 signing secret |
| `update` | how often to look for new versions, stable or beta, automatic install and its time window |
| `archive` | automatic copy of clips off the car on a known WiFi network |
| `viewer_prefs` | speed unit, HUD scale, map scale |

### Unattended defaults (new setups)

`argus setup` generates unattended-friendly defaults:

- `installation.boot_present_on_start: true`
- `installation.boot_block_until_ready: true`
- `installation.boot_cleanup_on_start: true`
- `installation.boot_random_chime_on_start: false`
- `disk_images.boot_fsck_enabled: true`
- `system.watchdog_enabled: true`
- `system.watchdog_timeout_sec: 60` (Debian `watchdog` daemon, TeslaUSB-style)
- `system.reapply_sysctl_on_start: true`

### Web-configurable startup and reliability

The Settings page includes a **Startup & Reliability** section:

- Present on startup
- Block startup until boot pipeline completes
- Boot cleanup
- Random chime on startup
- Boot fsck checks
- Watchdog via Debian `watchdog.service` (`/etc/watchdog.conf`) + timeout
- Sysctl profile re-apply on startup

Some changes take effect on next service restart or reboot.

## Feature overview

### Storage and USB gadget

- Multi-LUN presentation for TeslaCam + optional partitions
- RO local mounts in Present mode for safe read access
- RW mounts in Edit mode for management operations
- Safe mode transition sequencing (unmount/loop/gadget orchestration)
- USB gadget state recovery for hung gadget conditions

### Video management

- Browse SavedClips, SentryClips, and RecentClips by event
- **Find an event fast** — jump to a date, filter by trigger reason, and browse
  secondary archive folders from the same tabs
- Play videos with multi-camera switching and HTTP range support
- **Event-wide timeline** — one seek bar across all of an event's 1-minute clips,
  with clip boundaries and the trigger moment marked
- **Deep links** — `?clip=&t=` in the URL points at an exact moment
- **Clip export** — trim an in/out range and download it as a shareable MP4
- **Pin events** (`.argus-keep`) so cleanup can never delete the clip you need
- Multi-camera grid view (up to 6 angles, including B-pillar cameras), opt-in so
  opening an event does not start six streams at once on a Pi Zero
- Playback speed, frame stepping, and pointer/touch scrubbing
- Encrypted clip detection (Tesla-locked files displayed distinctly)
- SEI telemetry extraction — GPS, speed, battery, gear, and more as overlay or JSON
- Event GPS estimate and triggering camera read from `event.json`
- HUD overlay and interactive map overlay with configurable scale
- Download individual video files or full events as ZIP (all cameras + metadata)
- Per-event thumbnails auto-generated from the first available camera
- Session grouping for RecentClips
- Optional secondary archive path for historical TeslaCam data

### Chime and Boombox management

- Upload, rename, delete, and preview lock chimes
- Set the active lock chime
- **Chime scheduling** — weekly (with a day picker), specific date, holiday, or recurring schedules
- **Chime groups** — organize chimes for random selection
- **Random mode** — randomly pick from a configured group on each event or at boot
- **Boombox sounds** — manage the `Boombox` folder with the same pipeline; the car
  offers the first five files alphabetically
- Duration constraints enforced for Tesla compatibility

### Lightshow and wraps

- Upload, download, and delete light shows (FSEQ + audio pairs)
- **Upload validation** — FSEQ v2 header, uncompressed data, 15–100 ms step time,
  and 44.1 kHz audio, so a bad show fails at upload instead of silently at the car
- Upload, thumbnail-preview, download, and delete wrap images

### Track Mode

- The root-level `TeslaTrackMode` folder is created at setup and re-checked on every
  boot, so Performance cars can record lap telemetry. Retrieve the CSVs and lap
  videos over the Samba share.

### Music management

- Hierarchical directory browsing
- Upload (single or chunked for large files), stream, move, rename, delete
- Create and delete directories

### Analytics and health

- Storage health scoring with alerts and recommendations
- Partition usage stats per LUN
- Video statistics and recording-time estimates by folder
- System metrics: CPU usage, temperature, clock speed, RAM, and power consumption

### Cleanup

- Per-folder retention policies (keep last N events for SavedClips, SentryClips, RecentClips)
- Dry-run preview before executing, and a confirmation that states the actual counts
- Pinned events are always skipped
- Optional boot-time cleanup

### Archive off the car

Evidence otherwise dies with the car. When enabled, Argus copies event directories to
a mounted target (a CIFS share, an external drive) whenever it joins a configured WiFi
network — sequential, resumable, and skipping whatever is already there.

```yaml
archive:
  enabled: true
  ssid: "home-wifi"      # empty means any WiFi connection
  target_path: /mnt/nas  # must already be mounted
  include_recent: false  # also copy RecentClips, which Tesla rotates hourly
```

Configure it from **Settings → Archive**, which also shows the last run, the last
error, and a **Sync now** button.

### Networking and connectivity

- **Access Point** — offline AP fallback with configurable SSID, passphrase, channel, and DHCP; force-on/auto/force-off modes; RSSI-based activation threshold; reconnect grace period and retry cycles
- **AP internet sharing** — NAT routing for AP clients through the Pi's upstream (WiFi or Bluetooth)
- **WiFi client management** — scan networks, connect, view saved networks, forget, set autoconnect priority
- **WiFi reconnect reliability** — signal strength monitoring, grace periods, and retry cycles before AP activates
- **Bluetooth tethering (PAN)** — manage the Bluetooth adapter (power, discoverable mode), scan, pair, connect, and disconnect devices for phone-tethered internet upstream
- **Captive portal detection** — responds to standard probes from Apple, Android, and Windows clients

### Notifications

- **Telegram** — a message for each Sentry event and saved clip, with the video of the moment from the camera that saw it: the original (cut around the moment if it is over Telegram's 50 MB), a small version, or a picture; queued while offline
- **Webhook** — HTTP POST callbacks with optional HMAC-SHA256 request signing

### Samba file sharing

- Enable/disable Samba service
- Set Samba password and regenerate config via web UI
- Restart service from Settings page

### System power

- Reboot and power off from the web UI, on any screen size, with a confirmation
  that says shutting down means physically re-powering the device

### Phone-first UI

The device lives in a car, so the console is designed to be driven from a phone:

- USB mode, power, sign-out, WiFi/AP signal and USB-gadget bind state are reachable
  at every breakpoint, not just on a desktop
- A **device unreachable** banner replaces silently stale data when the link drops,
  and every request is timeout-bounded
- Actions that can cut your own connection — switching to Edit mode, connecting the
  Pi to WiFi, forcing the hotspot off — say so before they run
- Sentry alerts persist and link straight to the clip
- Touch-sized controls, keyboard operability, and live regions for async status

### Updates

- Look for new versions at startup and at a chosen interval, stable or beta
- Install when asked, or automatically inside a time window; a version that did not work is not tried again

### Real-time features

- Server-Sent Events (SSE) for live log streaming and Sentry event notifications
- Log viewer with real journal priorities, kernel ring buffer, filtering, and export
- System metrics dashboard with polling that pauses while the tab is hidden

### Display preferences (server-persisted)

- Speed unit (kph / mph)
- HUD overlay scale
- Map overlay scale

## Acknowledgements

Argus is **heavily based on [TeslaUSB](https://github.com/mphacker/TeslaUSB)** concepts and workflow.  
Huge thanks to the TeslaUSB project and contributors.

## License

See repository files for license information.
