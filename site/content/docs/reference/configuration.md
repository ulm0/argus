---
title: Configuration
weight: 10
aliases: ["/reference/configuration/"]
lead: "Every setting is in one file, `config.yaml`."
---

 The web page changes the same file and keeps your comments. The latest change
wins.

{{< tabs group="system" >}}
{{< tab "Card image" >}}
It is on the volume **ARGUSBOOT**, which any computer opens. Over SSH, use `argus config edit`.
{{< /tab >}}
{{< tab "Raspberry Pi OS" >}}
It is at `~/.argus/config.yaml`. `sudo argus config edit` checks it before it saves.
{{< /tab >}}
{{< /tabs >}}

- A change made by hand applies the next time Argus starts: `argus restart` (with `sudo` on Raspberry Pi OS).
- With a mistake in the file, the web page shows only the mistake and its line. The car keeps its drives.
- Wi-Fi networks are not in it. The system stores those.

{{< callout "warning" >}}
The file holds your passwords and your Telegram token. Do not share it as it is.
{{< /callout >}}

## Drive sizes

| Drive | Setting | Left blank |
|---|---|---|
| TeslaCam | none | The rest of the card |
| Light shows, chimes, wraps | `setup.part2_size` | Up to 10 GB, less on a small card |
| Music | `setup.part3_size` | Up to 32 GB, less on a small card |
| Kept free for Argus | `setup.reserve_size` | 5 GB |

Before the first start you can set them freely. After it, a change does nothing until you confirm it in **Settings, Storage,
Drives**, because it erases every drive. See [Drives](../guide/drives.md).

## All settings

This is the file every new installation starts from, in the newest code. A setting may be newer than the version you run.

{{< config >}}
