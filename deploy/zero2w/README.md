# Argus for the Raspberry Pi Zero 2 W (LinuxKit image)

The card image `argus-zero2w.img`: LinuxKit with a read-only squashfs root, the kernel from `kernel/`, and Argus with
its helper daemons as its own children (`os/zero2w.yml`, `internal/platform`). The plan and its phases are in `docs/linuxkit-image.md`.

## Flashing

You need a Raspberry Pi Zero 2 W, a microSD card (64 GB or more with the default drive sizes; see
[Drive images](#drive-images) for smaller cards) and Raspberry Pi Imager 2.x.

1. In Imager, open App options, then Content repository, choose "Use custom URL" and enter
   `https://github.com/ulm0/argus/releases/latest/download/argus-imager.json`.
2. Pick the device "Raspberry Pi Zero 2 W", the OS "Argus", and the card.
3. In the customisation, set:
   - **SSH**: enable it with **public-key authentication** and add your key. sshd takes no passwords, so without a key
     there is no login.
   - **Wi-Fi**: your home network and its country. Without it Argus starts its own access point (below).
   - **Hostname**: the name on your network (default `argus`, reached as `argus.local`).
4. Write the card. To choose the drive sizes or other settings before the first boot, add a `config.yaml` now
   ([below](#before-the-first-boot-configyaml)).

Without Imager, write `argus-zero2w.img.xz` from the release with any tool and put an `authorized_keys` file (one public
key per line) on the `ARGUSBOOT` partition.

### Imager's options

Imager writes its customisation to `ARGUSBOOT` as `user-data` and `network-config`; the first boot imports them once.

| Imager option | On Argus |
|---|---|
| Hostname | Applied. |
| SSH public keys | Imported into `/var/argus/ssh/authorized_keys`. The login is `root`. |
| SSH password authentication | Ignored: sshd is key-only. |
| Wi-Fi: network, password, hidden network, WPA3 | Imported into `/var/argus/wpa/wpa_supplicant.conf`. |
| Wi-Fi country | Applied (the regulatory domain). |
| Username and password | Ignored: there is no local user login. The web UI, Samba and access point have their own passwords. |
| Time zone, keyboard layout | Ignored. |
| Raspberry Pi Connect | Ignored. |

To change these after the first boot: the Wi-Fi from the web UI, the hostname and SSH keys over SSH in
`/var/argus/hostname` and `/var/argus/ssh/authorized_keys`.

### Before the first boot: config.yaml

The first boot reads `config.yaml` from `ARGUSBOOT` if there is one, and writes it to `/var/argus/config.yaml`; without
one it uses the defaults. Start from the annotated [`config.yaml`](../../config.yaml) at the root of this repository,
edit it, and copy it to `ARGUSBOOT` after writing the card. It is read once: later changes go in
`/var/argus/config.yaml`.

- The sample passwords in it (web UI, Samba, access point) are replaced with this device's own; passwords you set are
  kept.
- `installation.mount_dir` and `target_user` are set by the image.
- The file stays on `ARGUSBOOT`, which any computer can read: if you put tokens in it (Telegram, webhook), delete it
  from the card once the Pi has booted once.

### Drive images

On its first start Argus creates the drives the car sees, on `ARGUSDATA`, from `config.yaml`:

| Drive | File | Size (`config.yaml`) | Created when |
|---|---|---|---|
| TeslaCam (exFAT) | `usb_cam.img` | the rest of the card, less the reserve | always |
| LightShow, Chimes, Boombox, Wraps (FAT32) | `usb_lightshow.img` | `setup.part2_size`, default `10G` | `disk_images.part2_enabled` |
| Music (FAT32) | `usb_music.img` | `setup.part3_size`, default `32G` | `disk_images.music_enabled` |

`setup.reserve_size` (default `5G`) stays free on `ARGUSDATA` for the thumbnails and Argus's state. The defaults need about
48 GiB free, so a 64 GB card or larger. On a 32 GB card set smaller sizes in `config.yaml` before the first boot, for
example `part2_size: 2G` and `part3_size: 4G`, or turn the music drive off. If they do not fit, Argus logs
"drive images not created" and the car sees no drive.

The drives are created only while `usb_cam.img` is missing. To change their sizes later, delete the three files over
SSH (this deletes the recordings and everything on them), edit `config.yaml` and reboot.

## Using it

1. Plug the Pi's **USB** port (the inner one, not PWR) into the car's USB port with a data cable. The car powers it.
2. Open the web UI: `http://argus.local` (or the hostname you chose) on your Wi-Fi. Away from it, join the Pi's own
   access point (`offline_ap.ssid`, default `Argus`) and open `http://192.168.4.1`.
3. Log in as `admin`. The password, the Samba password and the access point's passphrase are this device's own, made on
   the first boot: read them with `ssh root@argus.local cat /var/argus/config.yaml`.

Change settings from the web UI, or edit `/var/argus/config.yaml` over SSH and reboot from the web UI.

What differs from Argus on Raspberry Pi OS:

- `argus setup`, `remove`, `upgrade` and `refresh-service` are not available.
- Updates install from the web UI (Settings, Updates), and only when you ask: the restart interrupts the recording. The new
  version is written next to the running one and tried once; if it does not work, Argus goes back by itself. A card
  flashed with v0.9.0 has room for one version only: flash it once more, which erases `ARGUSDATA` (recordings, settings,
  keys), so copy what you want to keep first.
- The root is read-only: everything that survives a reboot is on `ARGUSDATA` (below).

## The card

| Partition | What | Mounted at |
|---|---|---|
| p1 `ARGUSBOOT` | FAT32, 64 MiB: `bootcode.bin`, `autoboot.txt` (always boot p2), an empty `start.elf` and `config.txt`, Imager's files | `/var/argus-boot`, read-only |
| p2 | the slot every boot runs, 384 MiB: a 64 MiB FAT32 with the Pi firmware, `kernel8.img`, the device tree, `config.txt`, the command lines and `fw.cpio.gz`, then the squashfs root | `/` (the root) |
| p3 | the other slot, the same size and empty at first: an update is written here and tried once | |
| p4 `ARGUSDATA` | ext4, grown to the end of the card on the first boot | `/var/argus` |

The root is inside its slot, so a kernel always runs with its own root: the slot's `config.txt` picks `cmdline-p2.txt` or
`cmdline-p3.txt` by the partition that was booted, and that line maps the root with the kernel's dm-init. `internal/slots`
is the updater.

`/var/argus` holds everything that survives a reboot: `config.yaml`, the drive images, `samba/`, `bluetooth/`,
`wpa/wpa_supplicant.conf`, `ssh/` (the authorized keys and the host key), `hostname`, `clock` (the last known time, for a boot with no network) and a 1 GiB `swapfile`.
`fw.cpio.gz` is an initramfs with only the Wi-Fi and Bluetooth firmware: the drivers built into the kernel load it
before the root is mounted.

## Building

On an arm64 docker daemon (or amd64 with binfmt for arm64), from this directory:

```sh
scripts/fetch.sh               # the pinned firmware, checked against inputs.sha256
(cd ../.. && make web)         # the web export the binary embeds (or ARGUS_BIN=<linux/arm64 argus>)
./build.sh                     # out/argus-zero2w.img
scripts/qemu-check.sh          # boots it in QEMU's raspi3b and checks the first boot
```

To try a branch on a board without a release: run the Release workflow by hand (Actions, Release, "Run workflow") on
that branch. It builds the web UI, the arm64 binary and the image, boots it in QEMU and attaches it to a draft release
`zero2w-test-<run>`. Download `argus-zero2w.img.xz` from the draft and write it with Imager's "Use custom", which may not offer the
customisation (then put `authorized_keys` on `ARGUSBOOT`), or publish the draft as a pre-release and use its
`argus-imager.json` URL as the custom repository, then delete the draft and its tag when done.

`build.sh` takes the kernel that `kernel.yml` published from this commit's `kernel/` (`KERNEL` overrides it).
`scripts/qemu-check.sh` adds a test service (`os/qemu-check.yml`, never in the card image) and fails unless the first
boot imported Imager's files, mounted and grew the partitions, set up Samba, swap and sshd, Argus answers on port 80
and runs its helpers. QEMU has none of the board's Wi-Fi, Bluetooth or USB gadget: those are
checked on a board only.
