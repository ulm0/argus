# Argus for the Raspberry Pi Zero 2 W (LinuxKit image)

The card image `argus-zero2w.img`: LinuxKit with a read-only squashfs root, the kernel from `kernel/`, and Argus with
its helper daemons as its own children (`os/zero2w.yml`, `internal/platform`). The plan and its phases are in `docs/linuxkit-image.md`.

## Flashing

Each release attaches `argus-zero2w.img.xz` and `argus-imager.json`. In Raspberry Pi Imager 2.x, add
`argus-imager.json`'s URL as a custom repository (App options), pick "Argus", and in the customisation set:

- an SSH public key: sshd takes no passwords, so without a key there is no login;
- the Wi-Fi network and its country;
- the hostname (default `argus`).

Imager writes them to `ARGUSBOOT` as `user-data` and `network-config`; the first boot imports each once. Without
Imager: flash the image with any tool and put an `authorized_keys` file on `ARGUSBOOT`.

The web UI's, Samba's and the access point's passwords are this device's own, generated on the first boot: read them
over SSH in `/var/argus/config.yaml`.

## The card

| Partition | What | Mounted at |
|---|---|---|
| p1 `ARGUSBOOT` | FAT32, 256 MiB: the Pi firmware, `kernel8.img`, the device tree, `config.txt`, `cmdline.txt`, `fw.cpio.gz`, Imager's files | `/var/argus-boot`, read-only |
| p2 | the squashfs root, `root=/dev/mmcblk0p2` | `/` |
| p3 `ARGUSDATA` | ext4, grown to the end of the card on the first boot | `/var/argus` |

`/var/argus` holds everything that survives a reboot: `config.yaml`, the drive images, `samba/`, `bluetooth/`,
`wpa/wpa_supplicant.conf`, `ssh/` (the authorized keys and the host key), `hostname` and a 1 GiB `swapfile`.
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

`build.sh` takes the kernel that `kernel.yml` published from this commit's `kernel/` (`KERNEL` overrides it).
`scripts/qemu-check.sh` adds a test service (`os/qemu-check.yml`, never in the card image) and fails unless the first
boot imported Imager's files, mounted and grew the partitions, set up Samba, swap and sshd, Argus answers on port 80
and runs its helpers. QEMU has none of the board's Wi-Fi, Bluetooth or USB gadget: those are
checked on a board only.
