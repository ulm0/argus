#!/bin/sh
# mkimg.sh BOOTDIR ROOT.squashfs OUT.img : the SD card image, an MBR with
#   p1 FAT32 "ARGUSBOOT"  256 MiB at 4 MiB   BOOTDIR's files (firmware, config.txt, cmdline.txt, kernel8.img, the dtb,
#                                            fw.cpio.gz); Raspberry Pi Imager writes user-data and network-config here
#   p2 the root           at 260 MiB         ROOT.squashfs written raw: 1.5 x its size, on 4 MiB, at least 256 MiB
#   p3 ext4 "ARGUSDATA"   256 MiB            empty; the first boot grows it to the end of the card (images/data)
# Every partition starts on a 4 MiB boundary (the card's erase blocks). Runs in Alpine (build.sh).
set -eu
B=$1 ROOT=$2 OUT=$3
apk add -q sfdisk dosfstools mtools e2fsprogs >/dev/null
MiB=1048576 BOOT_MB=256 DATA_MB=256
rb=$(stat -c %s "$ROOT")
ROOT_MB=$(((rb * 3 / 2 + 4 * MiB - 1) / (4 * MiB) * 4))
[ $ROOT_MB -ge 256 ] || ROOT_MB=256
R0=$((4 + BOOT_MB)) D0=$((4 + BOOT_MB + ROOT_MB))
T=$(mktemp -d)
rm -f "$OUT"
truncate -s $(((D0 + DATA_MB) * MiB)) "$OUT"
{
	printf 'label: dos\nlabel-id: 0x41524755\nunit: sectors\n\n'
	printf 'start=8192, size=%d, type=c, bootable\n' $((BOOT_MB * 2048))
	printf 'start=%d, size=%d, type=83\n' $((R0 * 2048)) $((ROOT_MB * 2048))
	printf 'start=%d, size=%d, type=83\n' $((D0 * 2048)) $((DATA_MB * 2048))
} | sfdisk -q "$OUT"
truncate -s $((BOOT_MB * MiB)) "$T/p1.img"
mkfs.vfat -F 32 -n ARGUSBOOT -i 41524755 "$T/p1.img" >/dev/null
mcopy -i "$T/p1.img" -m "$B"/* ::/
dd if="$T/p1.img" of="$OUT" bs=1M seek=4 conv=notrunc status=none
dd if="$ROOT" of="$OUT" bs=1M seek=$R0 conv=notrunc status=none
truncate -s $((DATA_MB * MiB)) "$T/p3.img"
# -e remount-ro: an ext4 error makes it read-only instead of writing over damage
E2FSPROGS_FAKE_TIME=${SOURCE_DATE_EPOCH:-0} mkfs.ext4 -q -e remount-ro -L ARGUSDATA -E root_owner=0:0 -m 1 "$T/p3.img"
dd if="$T/p3.img" of="$OUT" bs=1M seek=$D0 conv=notrunc status=none
rm -rf "$T"
echo "root: p2, squashfs $((rb / MiB)) MiB in $ROOT_MB MiB at $R0 MiB; data: p3 at $D0 MiB"
sfdisk -l "$OUT"
