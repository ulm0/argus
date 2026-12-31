# Argus for the Raspberry Pi Zero 2 W (LinuxKit image)

The card image `argus-zero2w.img`: LinuxKit with a read-only squashfs root, the kernel from `kernel/`, and Argus with
its helper daemons as its own children (`os/zero2w.yml`, `internal/platform`). The plan and its phases are in `docs/linuxkit-image.md`.

## Flashing

You need a Raspberry Pi Zero 2 W, a microSD card (32 GB or more; 64 GB or more leaves TeslaCam a useful size) and
Raspberry Pi Imager 2.x. Flashing erases the card.

1. In Imager, open App options, then Content repository, choose "Use custom URL" and enter
   `https://github.com/ulm0/argus/releases/latest/download/argus-imager.json`.
2. Pick the device "Raspberry Pi Zero 2 W", the OS "Argus", and the card.
3. In the customisation, set your **Wi-Fi** and its country, and a **hostname** (default `argus`). The rest is optional
   (below).
4. Write the card.
5. If you want to change something before the first start, take the card out, put it back in, and edit `config.yaml` on the
   `ARGUSBOOT` volume with a plain text editor. You can also leave it alone.
6. Put the card in the Pi, power it, wait a few minutes and open `http://argus.local` (or the hostname you chose). The first
   visit asks you to choose a password.

Without Imager, write `argus-zero2w.img.xz` from the release with any tool. There is no Wi-Fi then: Argus starts its own
access point (below).

### Imager's options

| Imager option | On Argus |
|---|---|
| Hostname | The name on your network: `http://<hostname>.local` |
| Wi-Fi: network, password, hidden network, WPA3, country | Used on the first start. Later, change it in the web UI |
| Time zone | Used for scheduled chimes. Saved as `system.time_zone` |
| SSH public key | Lets you in, as `root` or as your username |
| Username, password | For SSH only, and the password only if you choose password authentication. The web UI has its own password |
| Keyboard layout, Raspberry Pi Connect | Not used |

The username is `root` under another name. A login lands next to Argus: `argus status`, `argus logs -f`,
`argus config edit`, `argus mode edit`, `argus restart` and `argus upgrade` manage it from there. Imager's files stay on `ARGUSBOOT` and are read at every start.

**Locked out of SSH?** Put an `authorized_keys` file (one public key per line) on `ARGUSBOOT` from any computer. Its keys are
added at the next start.

### config.yaml

The file on `ARGUSBOOT` is where Argus keeps every setting, on this image and on Raspberry Pi OS alike: see
[Configuration](../../README.md#configuration). Three things are particular to the card:

- **Anyone who has the card can read it**, passwords and tokens included.
- Argus sets `installation.mount_dir` and `target_user` itself.
- The board also starts from this volume. Argus makes it writable only while it saves, and keeps a copy of the last good
  file on `ARGUSDATA` in case the volume loses it.

A card flashed with v0.10.0 kept its settings on `ARGUSDATA`: the update moves them to `ARGUSBOOT`.

### Drive images

On its first start Argus creates the drives the car sees, on `ARGUSDATA`:

| Drive | File | Size | On when |
|---|---|---|---|
| TeslaCam (exFAT) | `usb_cam.img` | the rest of the card, less the reserve | always |
| LightShow, Chimes, Boombox, Wraps (FAT32) | `usb_lightshow.img` | `setup.part2_size`; blank: up to 10 GB, an eighth of a small card | `disk_images.part2_enabled` |
| Music (FAT32) | `usb_music.img` | `setup.part3_size`; blank: up to 32 GB, a quarter of a small card | `disk_images.music_enabled` |

`setup.reserve_size` (blank: 5 GB) stays free for the thumbnails and Argus's state. To change the sizes later, use
**Settings, Drives**. It erases all three drives, recordings included.

## Using it

1. Plug the Pi's **USB** port (the inner one, not PWR) into the car's USB port with a data cable. The car powers it.
2. Open the web UI at `http://argus.local` on your Wi-Fi. Away from it, join the Pi's own access point (`offline_ap.ssid`,
   default `Argus`) and open `http://192.168.4.1`. Its passphrase is in `config.yaml`.

What differs from Argus on Raspberry Pi OS:

- `argus setup`, `remove` and `refresh-service` are not available.
- An update installs when you ask, or by itself if you turn that on in Settings (`update` in `config.yaml`), only between
  the times you choose: the restart interrupts the recording. The new version is written
  next to the running one and tried once; if it does not work, Argus goes back by itself. A card flashed with v0.9.0 has
  room for one version only: flash it once more, which erases `ARGUSDATA` (recordings, settings, keys), so copy what you
  want to keep first.
- The root is read-only: everything that survives a reboot is on `ARGUSDATA` and `ARGUSBOOT` (below).

## The card

| Partition | What | Mounted at |
|---|---|---|
| p1 `ARGUSBOOT` | FAT32, 64 MiB: `bootcode.bin`, `autoboot.txt` (always boot p2), an empty `start.elf` and `config.txt`, **`config.yaml`**, Imager's files | `/var/argus-boot`, read-only except while `config.yaml` is saved |
| p2 | the slot every boot runs, 384 MiB: a 64 MiB FAT32 with the Pi firmware, `kernel8.img`, the device tree, `config.txt`, the command lines and `fw.cpio.gz`, then the squashfs root | `/` (the root) |
| p3 | the other slot, the same size and empty at first: an update is written here and tried once | |
| p4 `ARGUSDATA` | ext4, grown to the end of the card on the first boot | `/var/argus` |

The root is inside its slot, so a kernel always runs with its own root: the slot's `config.txt` picks `cmdline-p2.txt` or
`cmdline-p3.txt` by the partition that was booted, and that line maps the root with the kernel's dm-init. `internal/slots`
is the updater.

`/var/argus` holds everything else that survives a reboot: the drive images, `config.yaml.bak` (a copy of the last good settings), `samba/`, `bluetooth/`,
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
