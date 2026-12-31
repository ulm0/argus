---
title: Your car's footage, on your Pi, in your pocket
lead: Argus turns a Raspberry Pi into the USB drive your Tesla records to. Watch, keep and share the clips from your phone. No cloud, no account.
actions:
  - { label: Get started, url: docs/start/ }
  - { label: Download, url: "https://github.com/ulm0/argus/releases/latest" }
---

![The Argus web page on a wide screen: the list of Sentry and saved clips](/screenshots/desktop.png)

## Two ways to install it

<div class="side">
<a href="/docs/start/card-image/"><strong>Card image</strong> For the Raspberry Pi Zero 2 W. Flash a card, put it in, done. It updates as a whole, and goes back by itself if an update does not work.</a>
<a href="/docs/start/raspberry-pi-os/"><strong>Raspberry Pi OS</strong> For a Pi that already runs Raspberry Pi OS, or that you also use for other things. Argus is one program that you install.</a>
</div>

Not sure? [Compare them](docs/start/_index.md). If you have a Zero 2 W that will only do this, take the card image.

## What you get

- **Every clip on your phone:** Sentry events, saved clips and recent drives, with all the cameras, the map and the speed.
- **Alerts:** a [Telegram message](docs/guide/telegram.md) with the video, from the camera that saw it.
- **Its own Wi-Fi in the car:** away from home you [join the Pi](docs/guide/network.md) and open the same page.
- **More than the dashcam:** [lock chimes, light shows, wraps and music](docs/guide/media.md) for the car.
- **Drives that fit your card:** Argus [sizes them by itself](docs/guide/drives.md), or you choose.
- **Folders on your computer:** open the drives [over the network](docs/guide/samba.md) and copy what you want.
- **Room on the card:** old clips are [cleaned up](docs/guide/videos.md#cleanup) by your rules, and the ones you pin always stay.

<div class="side" style="--least: 9rem">

![Home](/screenshots/home.png)
![Videos](/screenshots/videos.png)
![Lock chimes](/screenshots/chimes.png)
![Analytics](/screenshots/analytics.png)

</div>

*The web page with sample data.*

Argus is an independent open source project, heavily based on the ideas of [TeslaUSB](https://github.com/mphacker/TeslaUSB).
