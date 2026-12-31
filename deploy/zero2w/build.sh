#!/bin/sh
# build.sh: the Raspberry Pi Zero 2 W SD card image, out/argus-zero2w.img (README.md). Run from deploy/zero2w on an arm64
# docker daemon (or amd64 with binfmt for arm64), after scripts/fetch.sh. ARGUS_BIN: a linux/arm64 argus binary to use;
# without it the binary is built from the repo (go, and the web export in cmd/argus/web/out: `make web` at the root).
# ALPINE: the base for the component images (a local mirror of the pinned one, for a builder behind a TLS proxy).
set -eu
cd "$(dirname "$0")"
# the kernel kernel.yml publishes from this commit's kernel/ (the same tag: its version and a hash of its recipe)
KERNEL=${KERNEL:-ghcr.io/ulm0/argus/kernel:$(cat kernel/VERSION.stable)-zero2w-$(cat kernel/build.sh kernel/config/*.config kernel/patches/*.patch | sha256sum | cut -c1-12)}
ALPINE=${ALPINE:-alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf}
VERSION=${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}
# linuxkit at the kernel's ref (kernel/Makefile builds it the same way)
LK=kernel/bin/linuxkit-$(sed -n 's/^LINUXKIT_REF=\([0-9a-f]*\).*/\1/p' kernel/build.sh | cut -c1-12)
O=out
step() { echo "== $*"; }

sha256sum -c --quiet inputs.sha256 || { echo "build.sh: run scripts/fetch.sh first" >&2; exit 1; }
[ -x "$LK" ] || make -C kernel "${LK#kernel/}"
mkdir -p $O

step "argus $VERSION"
if [ -n "${ARGUS_BIN:-}" ]; then
	cp "$ARGUS_BIN" $O/argus
else
	[ -d ../../cmd/argus/web/out ] || { echo "build.sh: no web export: run make web at the repo root" >&2; exit 1; }
	(cd ../.. && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w -X main.version=$VERSION \
		-X github.com/ulm0/argus/cmd/argus/cmd.Version=$VERSION" -o deploy/zero2w/$O/argus ./cmd/argus)
fi

step "component images"
b() { n=$1 && shift && docker build -q --platform linux/arm64 --build-arg ALPINE="$ALPINE" -t "argus-zero2w/$n:$VERSION" "$@" >/dev/null; }
b fw -f images/fw/Dockerfile .
b argus -f images/argus/Dockerfile .

step "linuxkit build"
docker image inspect "$KERNEL" >/dev/null 2>&1 || docker pull -q --platform linux/arm64 "$KERNEL" >/dev/null
r="-e s|KERNEL_IMAGE|$KERNEL|"
for n in fw argus; do r="$r -e s|$(echo $n | tr a-z A-Z)_IMAGE|argus-zero2w/$n:$VERSION|"; done
sed $r os/zero2w.yml >$O/zero2w.yml
sed $r os/qemu-check.yml >$O/qemu-check.yml # scripts/qemu-check.sh's
cp os/dhcpcd.conf os/qemu-check.sh $O/
rm -f $O/zero2w-kernel $O/zero2w-squashfs.img
(cd $O && "../$LK" build --docker --arch arm64 -f kernel+squashfs --name zero2w zero2w.yml)

step "strip the root"
# containerd's debugging client (22 MB) and the package list: nothing here uses them
docker run --rm -v "$PWD/$O:/o" "$ALPINE" sh -ec 'apk add -q squashfs-tools >/dev/null
	unsquashfs -q -n -d /r /o/zero2w-squashfs.img >/dev/null && rm /r/usr/bin/ctr /r/sbom.spdx.json
	mksquashfs /r /o/zero2w-squashfs.img -noappend -quiet -no-progress -comp gzip -Xcompression-level 9'

step "boot partition and slot"
# $O/boot: p1, what the firmware reads before it picks a slot. bootcode.bin follows autoboot.txt on this board only with a
# start.elf next to it, and an empty one is enough (umbral saw it on a Zero 2 W)
rm -rf "${O:?}/boot" "${O:?}/slot" && mkdir -p $O/boot $O/slot
cp dl/rpifw/bootcode.bin dl/rpifw/LICENCE.broadcom os/autoboot.txt $O/boot/
: >$O/boot/start.elf
: >$O/boot/config.txt
cp ../../config.yaml $O/boot/ # the settings, ready to edit
# $O/slot: a slot's boot files
gzip -dc $O/zero2w-kernel >$O/slot/kernel8.img
c=$(docker create --platform linux/arm64 "$KERNEL" x)
docker cp "$c:/kernel.tar" - | tar -xO kernel.tar | tar -xO ./boot/dtb/broadcom/bcm2837-rpi-zero-2-w.dtb >$O/slot/bcm2837-rpi-zero-2-w.dtb
docker rm "$c" >/dev/null
cp dl/rpifw/* os/config.txt $O/slot/
rm $O/slot/bootcode.bin
# one command line per slot: dm-init maps the root, 320 MiB after the slot's 64 MiB of boot files (mkimg.sh's sizes, in
# sectors). argus.release is what this slot is: an update is kept only if the root that runs says the same
for n in 2 3; do
	echo "$(cat os/cmdline.txt) dm-mod.waitfor=/dev/mmcblk0p$n dm-mod.create=\"argusroot,,,ro,0 655360 linear /dev/mmcblk0p$n 131072\" root=/dev/dm-0 rootfstype=squashfs ro rootwait argus.release=$VERSION" >$O/slot/cmdline-p$n.txt
done
# fw.cpio.gz: the Wi-Fi/Bluetooth firmware and regulatory.db as an initramfs with no /init (config.txt says why)
c=$(docker create --platform linux/arm64 "argus-zero2w/fw:$VERSION" x)
docker cp "$c:/lib" - | docker run --rm -i "$ALPINE" sh -c 'apk add -q cpio >/dev/null && mkdir /r && tar -xC /r &&
	cd /r && find . -mindepth 1 | sort | cpio -o -H newc -R 0:0 --reproducible --quiet | gzip -9n' >$O/slot/fw.cpio.gz
docker rm "$c" >/dev/null

step "card image"
# the container writes as root: the card image goes back to this user
docker run --rm -e OWNER="$(id -u):$(id -g)" -v "$PWD/scripts:/s:ro" -v "$PWD/$O:/o" "$ALPINE" \
	sh -c 'sh /s/mkimg.sh /o/boot /o/slot /o/zero2w-squashfs.img /o/argus-zero2w.img && chown "$OWNER" /o/argus-zero2w.img /o/slot.img'
(cd $O && sha256sum argus-zero2w.img >argus-zero2w.img.sha256 && cat argus-zero2w.img.sha256)
