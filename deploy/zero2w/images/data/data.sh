#!/bin/sh
# data: the onboot step before every service. Mounts ARGUSDATA (ext4) at /var/argus, grown to the end of the card on
# the first boot, and ARGUSBOOT (FAT) read-only at /var/argus-boot; then the swap fsck needs on 512 MB. /var is bound
# rshared, so the mounts reach the host and the services. Partitions are found by label.
set -eu
data=$(findfs LABEL=ARGUSDATA) boot=$(findfs LABEL=ARGUSBOOT)
p=${data#/dev/}
disk=$(basename "$(readlink -f "/sys/class/block/$p/..")")
n=$(cat "/sys/class/block/$p/partition")

# the image's data partition is small; the first boot gives it the rest of the card (p3 is the last partition)
end=$(($(cat "/sys/class/block/$p/start") + $(cat "/sys/class/block/$p/size")))
if [ $(($(cat "/sys/class/block/$disk/size") - end)) -gt 8192 ]; then
	echo "data: growing $data to the end of /dev/$disk"
	echo ", +" | sfdisk -q -N "$n" --no-reread --no-tell-kernel "/dev/$disk"
	partx -u -n "$n" "/dev/$disk"
	e2fsck -f -y "$data" || [ $? -le 1 ]
	resize2fs "$data"
fi

# after a power cut: fix what the journal did not (exit 1 = fixed)
e2fsck -p "$data" || [ $? -le 1 ] || { echo "data: e2fsck $data failed ($?)"; exit 1; }
mkdir -p /var/argus /var/argus-boot
mount -t ext4 -o noatime,errors=remount-ro "$data" /var/argus
mount -t vfat -o ro,umask=022 "$boot" /var/argus-boot

# fsck of a large exFAT image needs more than 512 MB (as argus setup's swap on Raspberry Pi OS)
s=/var/argus/swapfile
if [ ! -e $s ]; then
	{ fallocate -l 1G $s && chmod 600 $s && mkswap $s >/dev/null; } || { echo "data: no room for a swap file"; rm -f $s; }
fi
[ ! -e $s ] || swapon $s || echo "data: swapon failed"
