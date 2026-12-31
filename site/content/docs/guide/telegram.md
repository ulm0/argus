---
title: Telegram alerts
weight: 40
aliases: ["/guide/telegram/"]
lead: "Get a message for each Sentry event and saved clip, with the video of the moment from the camera that saw it."
---

## Set it up

1. In Telegram, write to [@BotFather](https://t.me/BotFather), send `/newbot` and follow it. It gives you a **bot token**.
2. Send your new bot any message. It cannot write to you before you do.
3. Open `https://api.telegram.org/bot<token>/getUpdates` in a browser, with your token. The number after `"chat":{"id":` is
   your **chat ID**.
4. In Argus, open **Settings, Alerts**, enter both and tap **Save**. Alerts are on as soon as both are there.
5. Tap **Send Test**.

## Options

| Option | What it does |
|---|---|
| Original video | The clip as the car recorded it. If it is over Telegram's limit of 50 MB, the part around the moment |
| Small video | 30 seconds in a lower quality. Needs less data, and takes the Pi longer to prepare |
| Picture only | One picture of the moment |
| Offline mode: Queue | Alerts wait until the Pi has internet |
| Offline mode: Discard | Events that happen without internet are not sent |

The Pi needs internet to send: your home Wi-Fi, or your phone's internet over
[Bluetooth](network.md#internet-from-your-phone). If an alert did not arrive, the same page says why.
