---
title: In the car
weight: 30
aliases: ["/start/in-the-car/"]
lead: "Which ports to use, and the settings in the car."
---

1. **Save the password of the Pi's own Wi-Fi** on your phone. It is in the web page, in **Settings, Network, Access
   Point**: tap **Copy**. In the car there is no home Wi-Fi.
2. **Shut the Pi down** in the web page with **Shut down**, under Power. Wait until its light stops blinking, then unplug it.
3. **On the Pi, use the port marked USB**, not PWR IN. PWR IN carries no data.
4. **In the car, use the USB port in the glovebox** if it has one. The ports in the console often only charge.
5. Wait about a minute. The dashcam icon appears on the car's screen.

To look at the clips in the car, join the Wi-Fi network **Argus** with your phone and open `http://192.168.4.1`.

## Settings in the car

- **Dashcam and Sentry Mode** are turned on in the car, under Controls, Safety.
- **Leave "Encrypt Dashcam Recordings" off** (software 2026.20 or later). Only Tesla can open encrypted clips, so Argus cannot
  play them or send them. You watch them at [dashcam.tesla.com](https://dashcam.tesla.com) with your Tesla account.

## If the car does not see the drive

- Try another cable: many only charge.
- Check the port on the Pi: **USB**, not PWR IN.
- Check that Argus is in [Present mode](../guide/modes.md).
- Do not put a USB hub on a Zero 2 W. Its only USB connection is the one to the car.
