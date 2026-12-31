---
title: Videos
weight: 20
aliases: ["/guide/videos/"]
lead: "Watch, share, keep and clean up your clips."
---

**Saved** are the clips you kept, **Sentry** the events while parked, and **Recent** the last drives.

- Filter by what set the event off, or go to a date.
- Watch one camera or all of them. The bar covers the whole event, and the moment it happened is marked.
- See the speed, the gear and the map on the video, when the car wrote them.
- **Export** cuts a part out as an MP4 to share. **Download** gives you a file, or the whole event as a ZIP.
- A link to a clip points to the exact moment.

## Keep a clip

In Edit mode, **pin** an event. Cleanup never deletes a pinned event.

## Cleanup

In **Cleanup** you choose how many events to keep in each folder. Older ones are deleted whole. You see what would be
deleted before you confirm, and you can let it run at every start.

## Archive

Argus can copy clips to a folder on your network when it comes home. Turn it on in **Settings, Storage, Clip Archive**.

{{< callout "warning" >}}
The folder must already be mounted in Linux, so this works on **Raspberry Pi OS** only. On the card image there is no
way to mount one yet.
{{< /callout >}}

Mount your share first (for example in `/etc/fstab`), then set its path:

```yaml
archive:
  enabled: true
  ssid: "home-wifi"      # empty: any Wi-Fi
  target_path: /mnt/nas
  include_recent: false  # also the recent drives
```

What is already there is skipped, and a copy that was cut off is done again.
