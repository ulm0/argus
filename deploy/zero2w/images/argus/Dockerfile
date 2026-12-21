# Argus and the tools it runs: dbus-daemon, bluetoothd and wpa_supplicant (its supervised children, internal/platform),
# e2fsck and resize2fs (argus data), hostapd and dnsmasq (the offline access point), iptables (its NAT; Alpine's is the
# nftables backend, as the kernel), Samba's smbpasswd and smbcontrol, bluetoothctl, iw and iwconfig, the disk images'
# filesystem tools, ffmpeg (thumbnails), and LinuxKit's service tool (smbd and nmbd). Context: deploy/zero2w, with the
# arm64 binary in out/argus (build.sh).
ARG LINUXKIT_INIT=linuxkit/init:f5f0c42b30c1b022fa4aa18cb4b980a8db43380d@sha256:fa762321ab5d6598e36d13de3e16d7b987a0c5a62a48a06dc79d6b2a767e8617
ARG ALPINE=alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
FROM $LINUXKIT_INIT AS lk
FROM $ALPINE
# 99-argus.conf: what argus setup writes on Raspberry Pi OS; argus run applies it at start (reapply_sysctl_on_start)
RUN apk add --no-cache hostapd dnsmasq iptables iproute2 iw wireless-tools bluez dbus wpa_supplicant samba-common-tools \
      ffmpeg dosfstools exfatprogs e2fsprogs e2fsprogs-extra blkid losetup util-linux-misc psmisc && \
    adduser -D -H -u 1000 -s /sbin/nologin argus && \
    printf 'kernel.panic=10\nvm.swappiness=10\nvm.dirty_ratio=10\nvm.dirty_background_ratio=5\n' >/etc/sysctl.d/99-argus.conf
COPY --from=lk /usr/bin/service /usr/bin/service
COPY out/argus /usr/local/bin/argus
ENTRYPOINT []
CMD ["/usr/local/bin/argus", "run"]
