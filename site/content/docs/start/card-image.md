---
title: Card image
weight: 10
aliases: ["/start/card-image/"]
lead: "For the Raspberry Pi Zero 2 W. Argus is already inside: there is no operating system to install."
---

{{< callout "warning" >}}
Flashing erases the whole card.
{{< /callout >}}

## 1. Flash the card

You need [Raspberry Pi Imager](https://www.raspberrypi.com/software/) 2.x and a card of 32 GB or more. With 64 GB or more
there is a useful amount of room for recordings.

1. In Imager, open **App options**, then **Content repository**. Choose **Use custom URL** and enter:

   ```text
   https://github.com/ulm0/argus/releases/latest/download/argus-imager.json
   ```

2. Choose the device **Raspberry Pi Zero 2 W**, the system **Argus**, and your card.
3. In the customisation, set your **Wi-Fi** with its country, and a **hostname** (`argus` if you leave it). The rest is
   optional.
4. Write the card.

| Imager asks for | What Argus does with it |
|---|---|
| Hostname | The name on your network: `http://<hostname>.local` |
| Wi-Fi network, password, country | Used on the first start. Later you change it in the web page |
| Time zone | For chimes and updates at a set time |
| Username and password | For [SSH](../reference/command-line.md) only. The web page has its own password |
| SSH public key | Lets you in over SSH |
| Keyboard, Raspberry Pi Connect | Not used |

## 2. Change settings, if you want to

You can skip this: every setting has a good default, and most can be changed later in the web page.

Take the card out and put it back in. Open the volume **ARGUSBOOT** and edit `config.yaml` with a plain text editor. This
is the easiest moment to choose the [sizes of the drives](../reference/configuration.md#drive-sizes), because changing them
later erases the recordings.

## 3. Start it

1. Put the card in the Pi and power it. The first start takes a few minutes: it prepares the card.
2. Open `http://argus.local`, or the hostname you chose.
3. Choose a password. Do it soon: until then, anyone on your network could be the first.

Next: [put it in the car](in-the-car.md).

## Without Imager's customisation

Download `argus-zero2w.img.xz` from the [latest release](https://github.com/ulm0/argus/releases/latest) and write it with any
tool. It has no Wi-Fi then, so Argus starts [its own network](../guide/network.md#access-point), called **Argus**. Its
password is in `config.yaml` on ARGUSBOOT, after the first start.
