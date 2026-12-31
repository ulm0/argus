---
title: Network folders (Samba)
weight: 14
lead: "Open the drives from your computer, as folders on the network."
---

Argus runs a Samba service, the kind of file sharing that Windows, macOS and Linux all understand. With it you copy many clips
at once, or manage your music with the computer's own file manager.

It works in [Edit mode](modes.md) only. In Present mode the car has the drives.

## Set it up

{{< tabs group="system" >}}
{{< tab "Card image" >}}
It is ready: on by default, with its own random password. Read the password in `config.yaml`, under `network`, as
`samba_password`, or choose one in the web page: **Settings, Network, Samba File Sharing**, **Set Password**.
{{< /tab >}}
{{< tab "Raspberry Pi OS" >}}
`argus setup` installs Samba, and you finish it once in the web page, in **Settings, Network, Samba File Sharing**:

1. Turn **Enable Samba file sharing** off and on again. This writes its configuration.
2. Choose a password and tap **Set Password**. This creates its user.
{{< /tab >}}
{{< /tabs >}}

## Connect

1. In the web page, switch to **Edit**. The car stops recording.
2. Open the folders:
   - **macOS:** in Finder, **Go**, **Connect to Server**, `smb://argus.local`
   - **Windows:** in Explorer's address bar, `\\argus.local`
   - **Linux:** in the file manager, `smb://argus.local`
3. Sign in. The user is `argus` on the card image, and the user that ran `argus setup` on Raspberry Pi OS.
4. When you are done, close the folders and switch back to **Present**.

If you gave the Pi another hostname, use that instead of `argus`.

| Folder | Drive |
|---|---|
| `gadget_part1` | TeslaCam: the clips are in `TeslaCam`, in `SavedClips`, `SentryClips` and `RecentClips` |
| `gadget_part2` | Light shows, chimes, Boombox and wraps |
| `gadget_part3` | Music, when that drive is on |

You can read, write and delete in all of them.

## Change the password, or turn it off

Do both in **Settings, Network, Samba File Sharing**. Argus also saves them in `config.yaml`:

```yaml
network:
  samba_enabled: true
  samba_password: "..."
```

{{< callout "warning" >}}
Change the password in the web page, not in `config.yaml`. A password written in the file by hand does not reach Samba.
{{< /callout >}}

## If it does not connect

- Is Argus in **Edit** mode?
- Is your computer on the same network as the Pi?
- Tap **Restart Services**. If a folder is missing, for example after you turned Music on, tap **Regenerate Config**.
- Try the Pi's address instead of its name: `smb://192.168.1.50` or `\\192.168.1.50`, with your own.
