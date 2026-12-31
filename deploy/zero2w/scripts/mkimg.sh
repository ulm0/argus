#!/bin/sh
# mkimg.sh BOOTDIR SLOTDIR ROOT.squashfs OUT.img : the SD card image with two system slots (A/B updates), an MBR with
#   p1 FAT32 "ARGUSBOOT"   64 MiB at   4 MiB  BOOTDIR's files (bootcode.bin, autoboot.txt, an empty start.elf and
#                                             config.txt; config.yaml); Raspberry Pi Imager writes user-data and
#                                             network-config here
#   p2 slot               384 MiB at  68 MiB  the slot image: a 64 MiB FAT32 "ARGUSSLOT" with SLOTDIR's files (firmware,
#                                             config.txt, command lines, kernel8.img, the dtb, fw.cpio.gz), then
#                                             ROOT.squashfs, which the command line maps with dm-init. Every boot runs p2
#   p3 slot               384 MiB at 452 MiB  empty: the slot an update is written to, booted once by `reboot 3`
#   p4 ext4 "ARGUSDATA"   256 MiB at 836 MiB  empty; the first boot grows it to the end of the card (argus data)
# Also writes slot.img next to OUT.img: a slot exactly as an update writes it.
# Every partition starts on a 4 MiB boundary (the card's erase blocks). Runs in Alpine (build.sh). The layout is
# umbral's (LAYOUT=ab), without its encrypted partition: with p4 a primary partition it can still grow.
set -eu
B=$1 S=$2 ROOT=$3 OUT=$4
apk add -q sfdisk dosfstools mtools e2fsprogs >/dev/null
MiB=1048576 BOOT_MB=64 FAT_MB=64 ROOT_MB=320 DATA_MB=256
SLOT_MB=$((FAT_MB + ROOT_MB))
A0=$((4 + BOOT_MB)) B0=$((4 + BOOT_MB + SLOT_MB)) D0=$((4 + BOOT_MB + 2 * SLOT_MB))
rb=$(stat -c %s "$ROOT")
[ "$rb" -le $((ROOT_MB * MiB)) ] || { echo "mkimg.sh: the root ($((rb / MiB)) MiB) does not fit a slot's $ROOT_MB MiB" >&2; exit 1; }
T=$(mktemp -d)
SLOT=$(dirname "$OUT")/slot.img
rm -f "$OUT" "$SLOT"
truncate -s $(((D0 + DATA_MB) * MiB)) "$OUT"
{
	printf 'label: dos\nlabel-id: 0x41524755\nunit: sectors\n\n'
	printf 'start=8192, size=%d, type=c, bootable\n' $((BOOT_MB * 2048))
	printf 'start=%d, size=%d, type=c\n' $((A0 * 2048)) $((SLOT_MB * 2048))
	printf 'start=%d, size=%d, type=c\n' $((B0 * 2048)) $((SLOT_MB * 2048))
	printf 'start=%d, size=%d, type=83\n' $((D0 * 2048)) $((DATA_MB * 2048))
} | sfdisk -q "$OUT"

truncate -s $((BOOT_MB * MiB)) "$T/p1.img"
mkfs.vfat -F 32 -n ARGUSBOOT -i 41524755 "$T/p1.img" >/dev/null
mcopy -i "$T/p1.img" -m "$B"/* ::/
dd if="$T/p1.img" of="$OUT" bs=1M seek=4 conv=notrunc status=none

truncate -s $((FAT_MB * MiB)) "$T/fat.img"
mkfs.vfat -F 32 -n ARGUSSLOT -i 41524753 "$T/fat.img" >/dev/null
mcopy -i "$T/fat.img" -m "$S"/* ::/
truncate -s $((SLOT_MB * MiB)) "$SLOT"
dd if="$T/fat.img" of="$SLOT" bs=1M conv=notrunc status=none
dd if="$ROOT" of="$SLOT" bs=1M seek=$FAT_MB conv=notrunc status=none
dd if="$SLOT" of="$OUT" bs=1M seek=$A0 conv=notrunc status=none

truncate -s $((DATA_MB * MiB)) "$T/data.img"
# -e remount-ro: an ext4 error makes it read-only instead of writing over damage
E2FSPROGS_FAKE_TIME=${SOURCE_DATE_EPOCH:-0} mkfs.ext4 -q -e remount-ro -L ARGUSDATA -E root_owner=0:0 -m 1 "$T/data.img"
dd if="$T/data.img" of="$OUT" bs=1M seek=$D0 conv=notrunc status=none
rm -rf "$T"
echo "slots: p2 at $A0 MiB and p3 (empty) at $B0 MiB, squashfs $((rb / MiB)) MiB of $ROOT_MB MiB; data: p4 at $D0 MiB"
sfdisk -l "$OUT"
