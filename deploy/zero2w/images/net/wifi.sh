#!/bin/sh
# wpa_supplicant once brcmfmac has made wlan0. Its config is on the data partition (argus firstboot writes it,
# Argus adds networks through the control socket). LinuxKit has no restart policy: an exit is logged and retried.
umask 077
until [ -e /sys/class/net/wlan0 ]; do sleep 1; done
while :; do
	wpa_supplicant -i wlan0 -D nl80211 -c /var/argus/wpa/wpa_supplicant.conf
	echo "wifi: wpa_supplicant exited ($?), restarting in 5 s"
	sleep 5
done
