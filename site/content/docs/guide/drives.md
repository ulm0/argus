---
title: Drives
weight: 12
lead: "The drives your car sees, how big they are, and how to change them."
---

Argus gives the car up to three USB drives:

| Drive | What it holds | On or off |
|---|---|---|
| TeslaCam | Dashcam and Sentry recordings | Always on |
| Light shows | Light shows, lock chimes, Boombox sounds and wraps | Your choice |
| Music | Your music | Your choice |

## The sizes are automatic

You do not have to choose anything. When Argus makes the drives, on the first start, it looks at how much room there is and
divides it:

- **Light shows** get up to 10 GB, and **Music** up to 32 GB. On a small card they get less.
- **5 GB** stay free for Argus itself.
- **TeslaCam gets all the rest.**

On the card image, Argus first takes over the whole card, whatever its size: you flash the same image to a 64 GB card and to a
512 GB one.

{{< callout >}}
The sizes are chosen once, when the drives are made. After that they never change by themselves, because changing them erases
what is on them.
{{< /callout >}}

## Choose them yourself

There are two ways, and both change the same settings. TeslaCam always gets what the others leave.

### In the web page

Open **Settings, Storage, Drives**. It shows how big each drive is now.

1. Turn **Light shows, chimes and wraps** and **Music** on or off.
2. Write a size, such as `20G` or `500M`. Leave it empty for automatic.
3. Tap **Erase and apply**, and confirm.

{{< callout "warning" >}}
This erases **all** the drives, recordings included, and makes them again. The car has no drives meanwhile. Copy what you want to
keep first.
{{< /callout >}}

If the sizes do not fit on the card, Argus says so and changes nothing.

### In config.yaml

```yaml
setup:
  part2_size: "20G"   # light shows, chimes and wraps
  part3_size: ""      # music. Empty: automatic
  reserve_size: ""    # kept free for Argus. Empty: 5G

disk_images:
  part2_enabled: true
  music_enabled: false
```

- **Before the first start**, Argus makes the drives this way at once. This is the easiest moment: nothing is erased.
- **Later**, nothing happens to the drives by itself. After a restart, **Settings, Storage, Drives** says that `config.yaml`
  asks for other sizes, and you apply them there. That erases the drives.

[Where the file is](../reference/configuration.md)

## Move to a bigger card

The simplest is to install Argus on the new card and set it up again: it makes the drives for that card's size.

If you copied the old card to the bigger one, the drives keep their old sizes. To use the new room, write a size in **Settings,
Storage, Drives** and apply it. That erases them.

## Put files on them

- In the web page: [chimes, light shows, wraps and music](media.md).
- From your computer: [network folders](samba.md).
