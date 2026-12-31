---
title: Present and Edit mode
weight: 10
aliases: ["/guide/modes/"]
lead: "Who has the drives: the car, or you."
---

The car and you cannot change the same drives at the same time. So Argus has two modes:

| | Present | Edit |
|---|---|---|
| The car | Has its drives and records | Has no drives and **does not record** |
| You can | Watch and download clips | Also delete and pin clips, manage files, and open the drives from your computer |

Switch between them on the Home page, or under **USB mode** at the side on a wide screen. Go back to **Present** when you
are done. After a restart Argus goes to Present by itself.

## The drives on your computer

In Edit mode the drives are also network folders (Samba):

- **macOS:** in Finder, Go, Connect to Server, `smb://argus.local`
- **Windows:** in Explorer, `\\argus.local`

The user is `argus` on the card image, and your own user on Raspberry Pi OS. The password is `network.samba_password` in
`config.yaml`, or the one you set in **Settings, Network**.
