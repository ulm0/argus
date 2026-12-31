---
title: Get started
weight: 10
list: false
aliases: ["/start/"]
lead: "The two ways to install Argus, and what you need."
---

## Don't know which one to choose?

Argus itself is the same on both. What differs is how you install it and how much of the Pi it takes over.

### Card image

Choose it if you have a **Raspberry Pi Zero 2 W** that will only do this. You flash a card, put it in the Pi and open the web
page. There is no terminal and no system to look after, and an update that does not work undoes itself.

**[Install the card image](card-image.md)**

### Raspberry Pi OS

Choose it if your Pi **already runs Raspberry Pi OS**, if you use it for other things too, or if you want your clips
[copied to a NAS](../guide/videos.md#archive). You need a terminal and a few commands, and you update the system yourself.

**[Install on Raspberry Pi OS](raspberry-pi-os.md)**

Still not sure, and you have a Zero 2 W? Take the card image.

## Side by side

| | Card image | Raspberry Pi OS |
|---|---|---|
| Boards | Raspberry Pi Zero 2 W | A Pi with a USB port that can act as a drive. The Zero 2 W is the one Argus is made for |
| The Pi is | Only for Argus | Free for other things too |
| You need | Raspberry Pi Imager | A terminal and a few commands |
| Settings file | On the card, readable from any computer | `~/.argus/config.yaml` |
| An update | Replaces the whole system, and goes back by itself if it does not work | Replaces the Argus program. You update the system yourself |
| The system on the card | Read-only, so a power cut does not damage it | A normal Raspberry Pi OS |
| [Copy clips to your NAS](../guide/videos.md#archive) | Not yet | Yes |

## What you need

- **A Raspberry Pi Zero 2 W.**
- **A microSD card** of 64 GB or more. The car writes to it all the time, so take a "high endurance" one, made for
  dashcams.
- **A USB data cable.** A cable that only charges does not work.
- **A computer** to write the card.

## Next

When Argus is installed, [put it in the car](in-the-car.md).
