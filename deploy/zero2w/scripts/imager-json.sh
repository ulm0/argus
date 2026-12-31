#!/bin/sh
# imager-json.sh IMG IMG.xz URL VERSION: Raspberry Pi Imager's OS list for one release (argus-imager.json, a release
# asset). Imager 2.x opens it as a custom repository; init_format cloudinit makes Imager offer its customisation (SSH
# key, Wi-Fi, hostname) and write user-data and network-config to ARGUSBOOT, which argus firstboot reads.
# No release_date: from 2023 on Imager hashes the user's password with yescrypt, which the image's sshd (musl) cannot
# check; without a date it uses sha256.
set -eu
IMG=$1 XZ=$2 URL=$3 VERSION=$4
cat <<X
{
  "imager": {},
  "os_list": [
    {
      "name": "Argus $VERSION (Raspberry Pi Zero 2 W)",
      "description": "Argus as a LinuxKit image: the Tesla's USB drive and its web UI. Set your Wi-Fi in the customisation. The other settings are in config.yaml on the ARGUSBOOT volume.",
      "url": "$URL",
      "extract_size": $(stat -c %s "$IMG"),
      "extract_sha256": "$(sha256sum "$IMG" | cut -d' ' -f1)",
      "image_download_size": $(stat -c %s "$XZ"),
      "image_download_sha256": "$(sha256sum "$XZ" | cut -d' ' -f1)",
      "init_format": "cloudinit",
      "devices": ["pi3-64bit"]
    }
  ]
}
X
