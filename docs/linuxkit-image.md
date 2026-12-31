# The LinuxKit image (plan)

Argus ships in two forms, both from this repository:

| Form | For | How it is installed and updated |
|---|---|---|
| The package (today's release archive) | Raspberry Pi OS on any supported Pi | `argus setup`; `argus upgrade` or the in-app update swaps the binary |
| The image (this plan) | Raspberry Pi Zero 2 W first, Raspberry Pi 5 later | flash the `.img`; A/B updates of the whole system |

The image follows [umbral](https://github.com/oldage-engineering/umbral)'s Zero 2 W image
(`deploy/zero2w`): LinuxKit, a read-only squashfs root, one writable data partition, the
kernel built here from [lk-kernel](https://github.com/ulm0/lk-kernel).

## Decisions

| Question | Decision |
|---|---|
| Kernel | Built in this repository (`deploy/zero2w/kernel`), from lk-kernel's stable channel (7.x) plus a Zero 2 W flavor: a complete config with only what the board, LinuxKit and Argus need (lk-kernel's server base is not applied) |
| Argus without systemd or NetworkManager | One binary. `ARGUS_PLATFORM=linuxkit` (set by the image) switches the parts that differ: `internal/platform` |
| Updates | A/B from the start: two root slots, a trial boot and automatic return |
| Boards | Zero 2 W first; the Pi 5 is a second step (another SoC, and it needs 5 V/5 A, which a car's USB port does not give) |
| CI | No workflow without a purpose. The image builds in `release.yml`. The kernel has `kernel.yml`, which runs only when `deploy/zero2w/kernel` changes, because a build takes an hour |

## Phases

Each phase is its own pull request.

1. **Platform layer** (this PR). No shims: on the image Argus uses LinuxKit's own tools, or calls the kernel and daemons from Go.
   - Wi-Fi: talks to wpa_supplicant over its control socket (`internal/system/wpa`) instead of `nmcli`; dhcpcd gives the address.
   - Samba: `smbd` and `nmbd` are Argus's own supervised children on the image (`internal/platform`), on in edit mode and off in present mode.
   - Watchdog: Argus opens `/dev/watchdog` and pets it itself, instead of `watchdog.service`. It is not a LinuxKit service, because `service stop` sends SIGKILL, which skips the magic close and resets the board. Disabling it writes the magic close first. If Argus dies, the board resets, which is the point.
   - Logs: read from memlogd's query socket (what `logread` does) instead of `journalctl`; a service's log is named after it, and "kernel" is `kmsg`.
   - Reboot and power off: Argus signals init (busybox init: SIGTERM reboots, SIGUSR2 powers off), which stops the services and unmounts first.
   - USB gadget: skips `modprobe`, because the kernel has the gadget built in and has no modules.
   - `setup`, `remove`, `upgrade`, `refresh-service` and the binary self-update answer "not available on the image".
2. **Kernel** (`deploy/zero2w/kernel`, see its README). lk-kernel vendored, stable channel, with a `zero2w` flavor that is a complete config (no server base): LinuxKit's needs, umbral's board options (MMC, brcmfmac, Bluetooth over UART, bcm2835 watchdog), and:
   - USB gadget: `USB_DWC2` (peripheral), `USB_GADGET`, `USB_CONFIGFS`, `USB_CONFIGFS_MASS_STORAGE`, `CONFIGFS_FS`.
   - Disk images: `VFAT_FS`, `EXFAT_FS`, `NLS_CODEPAGE_437`, `NLS_ISO8859_1`, `BLK_DEV_LOOP`.
   - Access point: `CFG80211` (AP mode) and `CFG80211_WEXT`. NAT through nftables (Alpine's iptables uses it); IP forwarding is a sysctl.
   - Bluetooth tethering: `BT_BREDR`, `BT_BNEP`.
   - `kernel.yml` publishes `ghcr.io/ulm0/argus/kernel:<version>-zero2w-<hash>` from main.
3. **Image, single slot** (`deploy/zero2w`, see its README).
   - `os/zero2w.yml`: LinuxKit's init, containerd and memlogd; the firmware as an init layer; onboot `argus data` (mounts the partitions, grows `ARGUSDATA`, swap) and `argus firstboot`; services dhcpcd, sshd and Argus (privileged, with hostapd, dnsmasq, iptables, Samba and ffmpeg).
   - Everything that can be is Go in Argus: no shell scripts in the image. LinuxKit starts services once and never restarts them, so dbus-daemon, bluetoothd, wpa_supplicant (which depend on dbus or on `wlan0`), smbd and nmbd (on and off by mode) are Argus's supervised children (`internal/platform`).
   - Partitions (v0.9.0; phase 4 changes them): `ARGUSBOOT` (FAT, the firmware and kernel), the squashfs root, and `ARGUSDATA` (ext4, grown to the card on first boot). `ARGUSDATA` holds `config.yaml`, the disk images, Samba's and Bluetooth's state, the Wi-Fi config, the SSH keys and the swap file.
   - First boot (`argus firstboot`): a `config.yaml` with this device's own credentials, `smb.conf` and the Samba user, and Raspberry Pi Imager's customisation (`user-data`, `network-config` on `ARGUSBOOT`): SSH key, Wi-Fi, hostname. sshd runs only with a key, key-only.
   - `config.yaml` is on `ARGUSBOOT` since v0.10.1, where any computer edits it: the only place settings are kept (`cmd/argus/cmd/bootvolume.go`). Before, it was on `ARGUSDATA`.
   - Drive images: there is no `argus setup`, so `argus run` creates and seeds them (Go loop and mount, `mkfs` exec)
     while `usb_cam.img` is missing, with the sizes and toggles in `config.yaml`.
   - `scripts/qemu-check.sh` boots the image in QEMU's raspi3b; `release.yml` runs it, then attaches `argus-zero2w.img.xz` and `argus-imager.json`.
4. **A/B updates.**
   - Two root slots, with a trial boot and automatic return, as umbral's `docs/updates.md` describes.
   - Argus's update check downloads the slot image from the latest GitHub release, verifies it and installs it into the other slot.
   - The kernel: `reboot 3` boots the other slot once, and dm-init maps a slot's root (`kernel/patches`, `CONFIG_DM_INIT`).
   - The card: two slots, each with its root inside (`deploy/zero2w/README.md`, "The card"). A v0.9.0 card has one slot, so it needs one more flash.
5. **Raspberry Pi 5.** A second kernel flavor (BCM2712), its firmware, and a power note.

## What Argus needs from the image (phase 3)

- `ARGUS_PLATFORM=linuxkit` in Argus's environment, and `ARGUS_CONFIG=/var/argus/config.yaml` on the data partition. Its `mount_dir` is `/run/argus/mnt` (tmpfs).
- Argus's container:
  - shares the host's network and PID namespaces;
  - has `/dev` (including `/dev/watchdog`), `/sys` and configfs;
  - runs wpa_supplicant (its control socket at `/var/run/wpa_supplicant`) and dbus itself, and reaches memlogd's query socket (`/run/memlogdq.sock`);
- wpa_supplicant runs with `ctrl_interface=/var/run/wpa_supplicant` and `update_config=1`, its config on the data partition.
- The access point stays in Argus (hostapd and dnsmasq started from Go), as on Raspberry Pi OS: it comes and goes with Argus's offline mode.
