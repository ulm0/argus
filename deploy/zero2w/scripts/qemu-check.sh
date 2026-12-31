#!/bin/sh
# qemu-check.sh: TEST ONLY. Boots build.sh's image, with os/qemu-check.yml's check service added, in QEMU's raspi3b
# (a Pi 3, the Zero 2 W's SoC) with the Zero 2 W's device tree, as a first boot from Raspberry Pi Imager would be:
# a user-data and a network-config on ARGUSBOOT and a card larger than the image. Fails unless the service prints
# QEMU-CHECK PASS. Run from deploy/zero2w after build.sh (same VERSION). Needs qemu-system-aarch64 and docker.
# Not covered: Wi-Fi, Bluetooth and the USB gadget (QEMU has none of the Zero 2 W's), and the firmware's choice of the
# slot (QEMU starts the kernel itself, with p2's command line).
set -eu
cd "$(dirname "$0")/.."
ALPINE=${ALPINE:-alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf}
LK=kernel/bin/linuxkit-$(sed -n 's/^LINUXKIT_REF=\([0-9a-f]*\).*/\1/p' kernel/build.sh | cut -c1-12)
O=out Q=out/qemu
KERNEL8=${KERNEL8:-$O/slot/kernel8.img}
rm -rf $Q && mkdir -p $Q
(cd $O && "../$LK" build --docker --arch arm64 -f kernel+squashfs --dir qemu --name zero2w zero2w.yml qemu-check.yml)
cat >$Q/user-data <<'X'
#cloud-config
hostname: argus-test
users:
- name: pi
  ssh_authorized_keys:
  - "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIIRqNpMpS7nHWO1BRnd0wGwJM4Zf2n1qkd7gS0iPj6OY qemu"
X
cat >$Q/network-config <<'X'
network:
  version: 2
  wifis:
    wlan0:
      dhcp4: true
      regulatory-domain: "cl"
      access-points:
        "Casa":
          password: "supersecret"
X
# the annotated reference config with drive images that fit the test card
sed -e 's/part2_size: ""/part2_size: 128M/' -e 's/part3_size: ""/part3_size: 128M/' \
	-e 's/reserve_size: ""/reserve_size: 256M/' ../../config.yaml >$Q/config.yaml
# QEMU's BCM2835 watchdog resets the machine as soon as it is armed (Argus arms it at start): the device tree for
# QEMU has it disabled
# an SD card's size is a power of two in QEMU; 4 GiB leaves room to grow ARGUSDATA and for the drive images. The
# container writes as root: the card goes back to this user, for QEMU
docker run --rm -e OWNER="$(id -u):$(id -g)" -v "$PWD/scripts:/s:ro" -v "$PWD/$O:/o" "$ALPINE" sh -c 'sh /s/mkimg.sh /o/boot /o/slot /o/qemu/zero2w-squashfs.img \
	/o/qemu/card.img >/dev/null && mcopy -o -i /o/qemu/card.img@@4194304 /o/qemu/user-data /o/qemu/network-config /o/qemu/config.yaml ::/ &&
	apk add -q dtc && cp /o/slot/bcm2837-rpi-zero-2-w.dtb /o/qemu/qemu.dtb &&
	fdtput -t s /o/qemu/qemu.dtb /soc/watchdog@7e100000 status disabled &&
	truncate -s 4294967296 /o/qemu/card.img && chown -R "$OWNER" /o/qemu'
timeout "${QEMU_TIMEOUT:-1500}" qemu-system-aarch64 -M raspi3b -m 1G -display none -monitor none -no-reboot \
	-kernel "$KERNEL8" -dtb $Q/qemu.dtb -initrd $O/slot/fw.cpio.gz \
	-append "$(cat $O/slot/cmdline-p2.txt)" -drive file=$Q/card.img,if=sd,format=raw \
	-serial null -serial file:$Q/console.log </dev/null &
q=$!
until grep -aq 'QEMU-CHECK \(PASS\|FAIL\)' $Q/console.log 2>/dev/null; do
	kill -0 $q 2>/dev/null || { wait $q || echo "qemu-check: qemu exited ($?)" >&2; break; }
	sleep 5
done
kill $q 2>/dev/null || true
sed -n '/^== memlogd/,$p' $Q/console.log
grep -aq 'QEMU-CHECK PASS' $Q/console.log || { echo "qemu-check: no PASS (console: $Q/console.log)" >&2; exit 1; }
