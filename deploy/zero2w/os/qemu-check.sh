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
[ -e /sys/block/dm-0/slaves/mmcblk0p2 ] || fail "the root is not slot p2's"
grep -q ' argus.release=' /proc/cmdline || fail "no argus.release on the command line"
grep -q '^/dev/mmcblk0p4 /var/argus ext4 ' /proc/mounts || fail "ARGUSDATA not at /var/argus"
grep -q ' /var/argus-boot vfat ' /proc/mounts || fail "ARGUSBOOT not at /var/argus-boot"
[ "$(cat /proc/sys/kernel/hostname)" = argus-test ] || fail "hostname is $(cat /proc/sys/kernel/hostname), not user-data's"
grep -q qemu /var/argus/ssh/authorized_keys || fail "user-data's SSH key not imported"
grep -q '^country=CL' /var/argus/wpa/wpa_supplicant.conf && grep -q 'psk=[0-9a-f]\{64\}' /var/argus/wpa/wpa_supplicant.conf ||
	fail "network-config's Wi-Fi not in wpa_supplicant.conf"
c=/var/argus-boot/config.yaml
grep -q 'mount_dir: /run/argus/mnt' $c || fail "config.yaml's mount_dir is not /run/argus/mnt"
grep -q 'part2_size: 128M' $c || fail "config.yaml is not the card's"
! grep -Eq '(samba_password|passphrase): ""' $c || fail "config.yaml has no passwords of its own"
grep -q '# Drive sizes' $c || fail "config.yaml lost its comments"
! grep -q ' /var/argus-boot vfat rw' /proc/mounts || fail "ARGUSBOOT was left writable"
wget -q -O - http://127.0.0.1/api/auth/status | grep -q '"needs_password":true' || fail "the web UI does not ask for a first password"
for i in usb_cam usb_lightshow usb_music; do [ -s /var/argus/$i.img ] || fail "no $i.img"; done
[ "$(stat -c %s /var/argus/usb_lightshow.img)" = 134217728 ] || fail "usb_lightshow.img is not config.yaml's 128M"
mkdir -p /tmp/cam && mount -t exfat -o loop,ro /var/argus/usb_cam.img /tmp/cam && {
	[ -d /tmp/cam/TeslaCam/RecentClips ] && [ -d /tmp/cam/TeslaTrackMode ] || fail "usb_cam.img not seeded"
	umount /tmp/cam
} || fail "usb_cam.img does not mount"
[ -s /var/argus/samba/lib/private/passdb.tdb ] || fail "no Samba user"
[ "$(wc -l </proc/swaps)" -gt 1 ] || fail "no swap"
# ARGUSDATA was grown to the end of the (larger) disk
[ "$(df -m /var/argus | awk 'NR == 2 {print $2}')" -gt 1000 ] || fail "ARGUSDATA not grown"
# Argus's children: smbd stays off in present mode, the boot's (it only runs in edit mode)
pidof dbus-daemon >/dev/null || fail "dbus-daemon not running"
! pidof smbd >/dev/null || fail "smbd runs in present mode"
p=$(pidof sshd) && [ -n "$p" ] || fail "sshd not running"
nsenter -t "${p%% *}" -m -- env ARGUS_PLATFORM=linuxkit ARGUS_CONFIG=/var/argus-boot/config.yaml argus config | grep -q argus-boot || fail "no argus where SSH lands"
nsenter -t "${p%% *}" -m -- ffmpeg -version >/dev/null || fail "ffmpeg does not run"
[ "$(cat /proc/sys/vm/swappiness)" = 10 ] || fail "vm.swappiness is $(cat /proc/sys/vm/swappiness), not 10"
pidof bluetoothd >/dev/null || fail "bluetoothd not running"
echo "== memlogd"
logread -socket /run/memlogdq.sock | grep -v 'qemucheck' | tail -n 300
if [ -z "$f" ]; then echo "QEMU-CHECK PASS"; else echo "QEMU-CHECK FAIL$f"; fi
