#!/bin/sh
# fetch.sh: downloads the pinned third-party files (not in git) into dl/ and checks each against inputs.sha256.
# Run from deploy/zero2w. Needs curl, tar and sha256sum. Pins as umbral's Zero 2 W image.
set -eu
RPIFW=1.20260915                                 # raspberrypi/firmware tag: bootcode.bin, start.elf...
NONFREE=5d2295b633d94641253e16ba90fc847436fc9d4a # RPi-Distro/firmware-nonfree: the Wi-Fi chip's firmware
BLUEZFW=cdf61dc691a49ff01a124752bd04194907f0f9cd # RPi-Distro/bluez-firmware: the Bluetooth patch RAM
FFMPEG=8.1.4                                     # images/argus/Dockerfile builds it

mkdir -p dl/rpifw dl/fw/lib/firmware/brcm
get() { curl -fsSL -o "$2" "https://raw.githubusercontent.com/$1"; }
for f in bootcode.bin start.elf fixup.dat start_cd.elf fixup_cd.dat LICENCE.broadcom; do
	get raspberrypi/firmware/$RPIFW/boot/$f dl/rpifw/$f
done
N=RPi-Distro/firmware-nonfree/$NONFREE/debian/added-firmware/brcm B=RPi-Distro/bluez-firmware/$BLUEZFW/debian/firmware
F=dl/fw/lib/firmware/brcm M=raspberrypi,model-zero-2-w
# the CYW43436 comes as chip 43430 rev A1 or B0; brcmfmac tries the board's own name first
get $N/brcmfmac43436s-sdio.bin "$F/brcmfmac43430-sdio.$M.bin"
get $N/brcmfmac43436s-sdio.txt "$F/brcmfmac43430-sdio.$M.txt"
get $N/brcmfmac43436-sdio.bin "$F/brcmfmac43430b0-sdio.$M.bin"
get $N/brcmfmac43436-sdio.clm_blob "$F/brcmfmac43430b0-sdio.$M.clm_blob"
get $N/brcmfmac43436-sdio.txt "$F/brcmfmac43430b0-sdio.$M.txt"
for n in BCM43430A1.hcd "BCM43430A1.$M.hcd"; do get $B/synaptics/SYN43430A1.hcd "$F/$n"; done
for n in BCM43430B0.hcd "BCM43430B0.$M.hcd"; do get $B/broadcom/BCM43430B0.hcd "$F/$n"; done
curl -fsSL -o dl/ffmpeg.tar.xz https://ffmpeg.org/releases/ffmpeg-$FFMPEG.tar.xz
sha256sum -c inputs.sha256
