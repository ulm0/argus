---
title: Command line
weight: 20
aliases: ["/reference/command-line/"]
lead: "Manage Argus from a terminal, over SSH."
---

## Connect

{{< tabs group="system" >}}
{{< tab "Card image" >}}
`ssh <user>@argus.local`, with the user and the password or key you gave Raspberry Pi Imager. The user has full rights, so
no command needs `sudo`.

**Locked out?** Put a file `authorized_keys` with your public key on the volume ARGUSBOOT, and restart the Pi.
{{< /tab >}}
{{< tab "Raspberry Pi OS" >}}
`ssh <user>@<hostname>.local`, as always. Put `sudo` before the commands: they need to read `config.yaml` and control the
system.
{{< /tab >}}
{{< /tabs >}}

## Every day

| Command | What it does |
|---|---|
| `argus status` | Version, mode, Wi-Fi and drives |
| `argus logs` | The last 100 lines. `-f` keeps going, `-n 500` shows more, `--unit kernel` shows the kernel's |
| `argus mode present` | Gives the drives to the car |
| `argus mode edit` | Gives the drives to you |
| `argus config` | Where the settings are |
| `argus config edit` | Edits them, and checks them before saving |
| `argus restart` | Restarts Argus. On the card image, the whole Pi |
| `argus upgrade` | Installs a new version. `--yes` does not ask, `--force` installs the same one again |
| `argus version` | The version |

## Raspberry Pi OS only

| Command | What it does |
|---|---|
| `argus generate` | Writes a `config.yaml` to edit. `--force` overwrites the one there is |
| `sudo argus setup` | Sets everything up. `--show-size 10G` and `--music-size 32G` set the drives, `--dir` the folder |
| `sudo argus refresh-service` | Writes the service file again |
| `sudo argus remove` | Uninstalls Argus. `--keep-images` keeps the drives |
