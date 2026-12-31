---
title: Argus
type: docs
bookToC: false
---

# Your car's footage, on your Pi, in your pocket

Argus turns a Raspberry Pi into the USB drive your Tesla records to. You then watch, keep and share the clips from your
phone. There is no cloud and no account: everything stays on your Pi.

![The Argus web page on a wide screen: the list of Sentry and saved clips](screenshots/desktop.png)

## Two ways to install it

{{% columns %}}
- ### Card image
  For the **Raspberry Pi Zero 2 W**. Flash a card, put it in, done. It updates as a whole and goes back by itself if an
  update does not work.

  **[Install the card image](start/card-image.md)**

- ### Raspberry Pi OS
  For a Pi that already runs **Raspberry Pi OS**, or that you also use for other things. Argus is one program that you
  install.

  **[Install on Raspberry Pi OS](start/raspberry-pi-os.md)**
{{% /columns %}}

Not sure? [Compare them](start/_index.md). If you have a Zero 2 W that will only do this, take the card image.

## What you get

- **Every clip on your phone:** Sentry events, saved clips and recent drives, with all the cameras, the map and the speed.
- **Alerts:** a [Telegram message](guide/telegram.md) with the video, from the camera that saw it.
- **Its own Wi-Fi in the car:** away from home you [join the Pi](guide/network.md) and open the same page.
- **More than the dashcam:** [lock chimes, light shows, wraps and music](guide/media.md) for the car.
- **Room on the card:** old clips are [cleaned up](guide/videos.md#cleanup) by your rules, and the ones you pin always stay.

<div class="phones">

![Home](screenshots/home.png)
![Videos](screenshots/videos.png)
![Lock chimes](screenshots/chimes.png)
![Analytics](screenshots/analytics.png)

</div>

*The web page with sample data.*

> [!NOTE]
> Argus is an independent open source project. It is not made or supported by Tesla. It is heavily based on the ideas of
> [TeslaUSB](https://github.com/mphacker/TeslaUSB).
