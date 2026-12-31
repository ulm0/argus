# Argus and the tools it runs: dbus-daemon, bluetoothd, wpa_supplicant, smbd and nmbd (its supervised children,
# internal/platform), e2fsck and resize2fs (argus data), hostapd and dnsmasq (the offline access point), iptables (its
# NAT; Alpine's is the nftables backend, as the kernel), Samba's smbpasswd and smbcontrol, bluetoothctl, iw and
# iwconfig, the disk images' filesystem tools and ffmpeg (thumbnails). The sshd service runs from this image too, so a login has
# argus and all of these at hand. Context: deploy/zero2w, with the arm64 binary
# in out/argus (build.sh).
ARG ALPINE=alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
# ffmpeg with only what Argus and the car use (thumbnails, clips, Telegram, chimes): Alpine's brings about 100 MB of codecs.
# scripts/fetch.sh gets the source
FROM $ALPINE AS ffmpeg
RUN apk add --no-cache build-base x264-dev zlib-dev nasm
COPY dl/ffmpeg.tar.xz /src/
WORKDIR /src
RUN tar -xJf ffmpeg.tar.xz --strip-components=1 && \
    ./configure --prefix=/usr --enable-shared --disable-static --disable-autodetect --disable-doc --disable-debug \
      --disable-network --disable-everything --disable-ffplay --enable-gpl --enable-libx264 --enable-zlib \
      --enable-protocol=file,pipe \
      --enable-demuxer=mov,matroska,wav,w64,aiff,mp3,ogg,flac,aac,image2 \
      --enable-parser=h264,hevc,mjpeg,png,aac,aac_latm,mpegaudio,vorbis,opus,flac \
      --enable-decoder=h264,hevc,mjpeg,png,aac,mp3,mp3float,vorbis,opus,flac,alac,pcm_*,adpcm_ms,adpcm_ima_wav \
      --enable-encoder=libx264,mjpeg,png,pcm_s16le,wrapped_avframe \
      --enable-muxer=mp4,image2,wav,null --enable-bsf=* \
      --enable-filter=scale,fps,format,null,trim,atrim,loudnorm,aresample,aformat,anull && \
    make -j"$(nproc)" && make install DESTDIR=/out && \
    rm -r /out/usr/include /out/usr/share /out/usr/lib/pkgconfig && strip /out/usr/bin/* /out/usr/lib/*.so

FROM $ALPINE
# 99-argus.conf: what argus setup writes on Raspberry Pi OS; argus run applies it at start (reapply_sysctl_on_start)
RUN apk add --no-cache hostapd dnsmasq iptables iproute2 iw wireless-tools bluez dbus wpa_supplicant samba-server \
      samba-common-tools x264-libs dosfstools exfatprogs e2fsprogs e2fsprogs-extra blkid losetup util-linux-misc psmisc \
      openssh-server && \
    adduser -D -H -u 1000 -s /sbin/nologin argus && \
    printf 'kernel.panic=10\nvm.swappiness=10\nvm.dirty_ratio=10\nvm.dirty_background_ratio=5\n' >/etc/sysctl.d/99-argus.conf
COPY --from=ffmpeg /out/ /
COPY images/argus/profile.sh /etc/profile.d/argus.sh
COPY out/argus /usr/local/bin/argus
ENTRYPOINT []
CMD ["/usr/local/bin/argus", "run"]
