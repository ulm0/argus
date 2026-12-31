---
title: Updates
weight: 70
aliases: ["/guide/updates/"]
lead: "Install new versions yourself, or let Argus do it."
---

Argus looks for a new version by itself and tells you in **Settings, System, Updates**, and on Telegram if you use it. You
install it there.

{{< tabs group="system" >}}
{{< tab "Card image" >}}
An update replaces the whole system, in a second place on the card. The Pi then restarts into it once. If the new version works
it stays; if not, the Pi goes back to the old one by itself, and the page says why. Your settings and recordings are not
touched.

The car stops recording for about a minute during the restart. **Keep the Pi powered.**
{{< /tab >}}
{{< tab "Raspberry Pi OS" >}}
An update replaces the Argus program and restarts it. The car stops recording for a moment.

Raspberry Pi OS itself is yours to update, with `sudo apt update && sudo apt full-upgrade`.
{{< /tab >}}
{{< /tabs >}}

## Options

| Option | What it does |
|---|---|
| Look for new versions, how often | Every 6 hours, day or week |
| Versions: finished, or early ones too | Early versions are still being tried out |
| Install automatically | Without asking. A version that did not work here is not tried again |
| Only from, until | The hours when it may install by itself. Leave both empty if the car turns the Pi off when it is parked |
| Install this version again | Repairs the installation |

From a terminal: `argus upgrade` on the card image, `sudo argus upgrade` on Raspberry Pi OS. `--force` installs the same version again.

{{< callout >}}
A card flashed with **v0.9.0** has room for one version only and cannot update. Flash it once more. That erases the
recordings and the settings, so copy what you want to keep first.
{{< /callout >}}
