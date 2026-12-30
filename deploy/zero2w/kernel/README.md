# The Zero 2 W kernel

The LinuxKit kernel for the Argus image on the Raspberry Pi Zero 2 W. It is built from
[lk-kernel](https://github.com/ulm0/lk-kernel) (MIT, `LICENSE`), vendored here at commit `438e113`
("Build the latest stable kernel alongside the LTS"), with these changes:

- **One channel: stable.** `VERSION.stable` is kernel.org's latest stable (7.x); the LTS file is left out.
- **A board flavor.** `config/lk-zero2w.config` (`FLAVOR=zero2w ./build.sh`) is a complete option list over
  allnoconfig, used in place of `config/lk.config` and `config/lk-aarch64.config`: those are a server's (KVM, PCI,
  EFI/ACPI, NFS, BTF for Cilium, IPVS, VXLAN, WireGuard), and the Zero's kernel has only what it needs. The base
  files stay so the unflavored build still matches lk-kernel. A flavor is strict: `allnoconfig` runs with
  `KCONFIG_ALLCONFIG`, so an option it doesn't list stays off even inside a menu it opens (without that, `NET`
  brought `IPV6` in by its default). The flavor support is umbral's.
- **Patches.** `patches/*.patch` are applied on top of the kernel. `0001` makes `reboot N` boot partition N once, which
  A/B updates try a new slot with; mainline ignores the number.
- **The image name.** `make` builds `ghcr.io/ulm0/argus/kernel:<version>-zero2w`.

The flavor holds what LinuxKit needs (containerd and runc: cgroup v2, namespaces including the user namespace runc sets groups through, seccomp, overlay; squashfs root,
initrd, ext4 data), the board (BCM2835 platform, SD and SDIO, mini UART console, watchdog, errata, LED) and what Argus
needs: IPv4 only with BBR, the AP's NAT (nftables `ip` tables, which Alpine's iptables uses), the USB mass storage gadget (dwc2 in peripheral mode, configfs), FAT32 and exFAT for the drive images,
brcmfmac Wi-Fi in station and AP mode, and Bluetooth with BNEP for tethering and the AF_ALG crypto bluetoothd pairs with. Everything is built in, and the image
loads no modules. The device tree is mainline's `broadcom/bcm2837-rpi-zero-2-w.dtb`, from `kernel.tar`.

## Building

```sh
make    # ghcr.io/ulm0/argus/kernel:$(cat VERSION.stable)-zero2w; needs an arm64 docker daemon; about an hour
```

`build.sh` fails when an option does not end up in the resolved config as written, because an unmet dependency would
otherwise drop it silently. The resolved config is left in `config/config-zero2w-aarch64`.

CI (`.github/workflows/kernel.yml`) builds when this directory changes. A pull request only checks; main publishes
`ghcr.io/ulm0/argus/kernel:<version>-zero2w-<hash>`, where `<hash>` covers `build.sh`, `config/` and `patches/`.

## Updating from lk-kernel

Renovate bumps `VERSION.stable`, `LINUXKIT_REF` in `build.sh` and the Go image in the `Makefile` (`renovate.json`). For anything else, copy the new `build.sh`, `Makefile`, `config/lk.config` and `config/lk-aarch64.config`. Keep this
copy's changes: the `FLAVOR`, `WANT` and `STRICT` lines and the last-line-wins `awk` in `build.sh`, and the `zero2w` target and `IMAGE`
in the `Makefile`. Then update the commit above.
