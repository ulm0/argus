#!/bin/sh
# qemucheck's script (os/qemu-check.yml): TEST ONLY. Prints QEMU-CHECK PASS, or QEMU-CHECK FAIL with each failed check.
exec >/dev/console 2>&1
f=
fail() { f="$f; $*"; }
i=0
until wget -q -O /dev/null http://127.0.0.1/api/auth/status; do
	i=$((i + 1)) && [ $i -lt 120 ] || { fail "argus serves no HTTP on :80"; break; }
	sleep 5
done
grep -q ' /var/argus ext4 ' /proc/mounts || fail "ARGUSDATA not at /var/argus"
grep -q ' /var/argus-boot vfat ' /proc/mounts || fail "ARGUSBOOT not at /var/argus-boot"
[ "$(cat /proc/sys/kernel/hostname)" = argus-test ] || fail "hostname is $(cat /proc/sys/kernel/hostname), not user-data's"
grep -q qemu /var/argus/ssh/authorized_keys || fail "user-data's SSH key not imported"
grep -q '^country=CL' /var/argus/wpa/wpa_supplicant.conf && grep -q 'psk=[0-9a-f]\{64\}' /var/argus/wpa/wpa_supplicant.conf ||
	fail "network-config's Wi-Fi not in wpa_supplicant.conf"
grep -q 'mount_dir: /run/argus/mnt' /var/argus/config.yaml || fail "config.yaml's mount_dir is not /run/argus/mnt"
[ -s /var/argus/samba/lib/private/passdb.tdb ] || fail "no Samba user"
[ "$(wc -l </proc/swaps)" -gt 1 ] || fail "no swap"
# ARGUSDATA was grown to the end of the (larger) disk
[ "$(df -m /var/argus | awk 'NR == 2 {print $2}')" -gt 1000 ] || fail "ARGUSDATA not grown"
# smbd as Argus starts it in edit mode (present mode, the boot's, stops it)
service start smbd || fail "service start smbd failed"
i=0
until p=$(pidof smbd | awk '{print $NF}') && [ -n "$p" ]; do i=$((i + 1)) && [ $i -lt 30 ] || break; sleep 2; done
# a mount under /run/argus/mnt made while smbd runs (as Argus mounts the drive's partitions) reaches it
mkdir -p /run/argus/mnt/qemu-check && mount -t tmpfs qemu-check /run/argus/mnt/qemu-check && touch /run/argus/mnt/qemu-check/x
[ -n "$p" ] && [ -e "/proc/$p/root/run/argus/mnt/qemu-check/x" ] || fail "smbd ($p) does not see /run/argus/mnt mounts"
p=$(pidof sshd) && [ -n "$p" ] || fail "sshd not running"
[ "$(cat /proc/sys/vm/swappiness)" = 10 ] || fail "vm.swappiness is $(cat /proc/sys/vm/swappiness), not 10"
pidof bluetoothd >/dev/null || fail "bluetoothd not running"
echo "== memlogd"
logread -socket /run/memlogdq.sock | grep -v 'qemucheck' | tail -n 300
if [ -z "$f" ]; then echo "QEMU-CHECK PASS"; else echo "QEMU-CHECK FAIL$f"; fi
