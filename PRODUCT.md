# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Tesla owners who are comfortable tinkering. They flash a Raspberry Pi, install Argus from GitHub with a terminal, and from then on run the device from a phone's browser, in or near the parked car. Their jobs are finding and reviewing Sentry and dashcam events, pulling clips off the car, managing the media Tesla reads from USB (chimes, boombox, light shows, wraps, music), and keeping the device healthy without babysitting it.

## Product Purpose

Argus turns a Raspberry Pi (Pi Zero 2 W is the primary target) into a Tesla-compatible multi-LUN USB drive and exposes a local web console to manage it. It exists so owners keep their footage and car media on hardware they control. Success means the device runs unattended in the car for months, and any event can be found, watched, and taken out from a phone.

**Tagline:** Your car's footage, on your Pi, in your pocket.

## Positioning

Self-hosted footage you hold, on a Pi you own, managed from the phone in your pocket. Argus ships as one self-contained Go binary with the UI embedded, so it stays light on a Pi Zero 2 W's CPU and RAM. It is built for unattended operation in a car (watchdog, fsck and cleanup on boot, AP fallback with WiFi reconnect). Argus is heavily based on TeslaUSB's concepts and workflow and credits it openly. The single-binary delivery and the phone-first console are where it differs.

## Operating Context

- Used from a phone browser over a flaky link: the car's WiFi range, or the Pi's own offline access point with no internet at all.
- Often used in bright daylight in or beside a parked car.
- The device switches between Present mode (Tesla sees the USB gadget) and Edit mode (RW mounts, Samba, file management). Some actions only work in Edit mode.
- Alerts reach the owner away from the UI through Telegram and webhooks.
- Setup, upgrades, and configuration fall back to the CLI (`argus setup`, `argus upgrade`) and a single `config.yaml`.

## Capabilities and Constraints

- Video and event browsing with playback, a telemetry HUD overlay (SEI parsing), a map overlay, downloads, and archive folders. Clips Tesla has locked or encrypted are displayed distinctly.
- Media management: lock chimes and schedules, boombox, light shows (validated against FSEQ v2 and 44.1 kHz WAV), wraps, music, and TeslaTrackMode.
- Cleanup policies, analytics, logs, and power and USB-mode controls.
- Network: WiFi, offline AP, AP internet sharing, Bluetooth PAN tethering, Samba, Telegram, webhooks.
- Session login (default `admin` / `argus`; the UI nags until it's changed).
- Stack: Go backend; Next.js static export embedded in the binary; Tailwind CSS v4; light and dark themes.
- **Fully offline, no exceptions.** Nothing may load from the internet at runtime: no CDN fonts, scripts, or tiles. Every asset ships inside the binary. Known violation to fix: map tiles currently load from CARTO's CDN (`web/src/lib/useMapTheme.ts`), so the map is blank in AP mode.
- Every byte is served by a Pi Zero, often over weak WiFi.

## Brand Commitments

- Name: Argus, after the hundred-eyed watchman of Greek myth.
- Tagline: "Your car's footage, on your Pi, in your pocket."
- Argus credits TeslaUSB as its basis. Keep that credit.

## Evidence on Hand

- README.md: the feature list, architecture, and install flow.
- No testimonials, user counts, benchmarks, or press exist. Do not fabricate them.

## Product Principles

1. **Phone in the car is the default case.** Design and test for a small screen, a weak link, and bright light first.
2. **Works with no internet.** Offline AP mode is a normal state, not an error.
3. **Unattended by default.** The device should heal and report itself; the UI surfaces state rather than demanding attention.
4. **Honest about device state.** Mode (Present or Edit), mounts, and failures are shown truthfully. Never report success for writes that didn't land.
5. **Light on the Pi.** Every feature pays its way in CPU, RAM, and bytes over the wire.

## Accessibility & Inclusion

Text must stay legible in direct sunlight. Observed in code: muted text is tuned to 4.5:1 on cards (`web/src/app/globals.css`), so treat WCAG AA contrast as the floor.
