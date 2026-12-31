#!/bin/sh
# update-json.sh SLOT.img SLOT.img.gz VERSION : what a device reads before it installs a release (internal/slots
# Manifest): the slot image, gzipped as the release has it and unpacked as it is written to the card.
set -eu
hash() { sha256sum "$1" | cut -d' ' -f1; }
cat <<J
{
  "version": "$3",
  "hardware": "rpi-zero2w",
  "image": {
    "name": "$(basename "$2")",
    "size": $(stat -c %s "$2"),
    "sha256": "$(hash "$2")",
    "raw_size": $(stat -c %s "$1"),
    "raw_sha256": "$(hash "$1")"
  }
}
J
