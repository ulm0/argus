---
title: Raspberry Pi OS
weight: 20
aliases: ["/start/raspberry-pi-os/"]
lead: "Argus is one program. It installs what it needs and runs as a service."
---

## 1. Prepare the Pi

Install **Raspberry Pi OS Lite** with [Raspberry Pi Imager](https://www.raspberrypi.com/software/). Set the Wi-Fi, a
hostname, a user and SSH in its customisation. Then connect to the Pi over SSH.

## 2. Install Argus

```bash
curl -fsSL https://raw.githubusercontent.com/ulm0/argus/main/scripts/install-argus.sh | sudo bash
```

This downloads the latest version for your Pi, checks it and puts it at `/usr/local/bin/argus`.

{{< details summary="Without the script" >}}
Take the `argus_*_linux_*` file for your Pi from the [latest release](https://github.com/ulm0/argus/releases/latest):
`arm64` for a 64-bit system, `armv7` or `armv6` for a 32-bit one. Check it against `checksums.txt`, then:

```bash
sudo install -m 0755 argus_*_linux_arm64 /usr/local/bin/argus
```
{{< /details >}}

## 3. Change settings, if you want to

You can skip this step. To choose something before the first start, such as the
[sizes of the drives](../reference/configuration.md#drive-sizes):

```bash
argus generate
nano ~/.argus/config.yaml
```

## 4. Set it up

```bash
sudo argus setup
```

It installs the packages it needs, creates the drives, sets up the service and then restarts the Pi.

## 5. Open it

Open `http://<hostname>.local` and choose a password. Do it soon: until then, anyone on your network could be the first.

Next: [put it in the car](in-the-car.md).

## Remove Argus

```bash
sudo argus remove
```

It asks before it deletes the drives with your recordings. `--keep-images` never deletes them.
