# Argus and the tools it runs: dbus-daemon, bluetoothd, wpa_supplicant, smbd and nmbd (its supervised children,
# internal/platform), e2fsck and resize2fs (argus data), hostapd and dnsmasq (the offline access point), iptables (its
# NAT; Alpine's is the nftables backend, as the kernel), Samba's smbpasswd and smbcontrol, bluetoothctl, iw and
# iwconfig, the disk images' filesystem tools and ffmpeg (thumbnails). The sshd service runs from this image too, so a login has
# argus and all of these at hand. Context: deploy/zero2w, with the arm64 binary
# in out/argus (build.sh).
ARG ALPINE=alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
FROM $ALPINE
# 99-argus.conf: what argus setup writes on Raspberry Pi OS; argus run applies it at start (reapply_sysctl_on_start)
RUN apk add --no-cache hostapd dnsmasq iptables iproute2 iw wireless-tools bluez dbus wpa_supplicant samba-server \
      samba-common-tools ffmpeg dosfstools exfatprogs e2fsprogs e2fsprogs-extra blkid losetup util-linux-misc psmisc \
      openssh-server && \
    adduser -D -H -u 1000 -s /sbin/nologin argus && \
    printf 'kernel.panic=10\nvm.swappiness=10\nvm.dirty_ratio=10\nvm.dirty_background_ratio=5\n' >/etc/sysctl.d/99-argus.conf
COPY images/argus/profile.sh /etc/profile.d/argus.sh
COPY out/argus /usr/local/bin/argus
ENTRYPOINT []
CMD ["/usr/local/bin/argus", "run"]
