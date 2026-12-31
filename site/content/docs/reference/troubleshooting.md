---
title: Troubleshooting
weight: 30
aliases: ["/reference/troubleshooting/"]
lead: "The usual problems and how to solve them."
---

Start with **Logs** in the web page, or `argus logs`. On the card image the logs are in memory: tap **Download** before the
Pi loses power.

## The page does not open

- Use `http://`, not `https://`.
- If `argus.local` does not work, use the Pi's address from your router.
- Away from your Wi-Fi, join the network **Argus** and open `http://192.168.4.1`.
- After the first start, wait a few minutes: Argus prepares the card.

## I forgot the web password

Set `auth_password: ""` in `config.yaml` and restart. The next visit asks for a new one.

## The page only shows an error in config.yaml

Fix the line it names and restart. YAML is strict about spaces: line up a setting with the ones around it.

## The car does not record

See [If the car does not see the drive](../start/in-the-car.md#if-the-car-does-not-see-the-drive). If the drive is full, set
up [Cleanup](../guide/videos.md#cleanup).

## A clip says "Encrypted or unreadable"

- The car encrypted it: see [Settings in the car](../start/in-the-car.md#settings-in-the-car).
- Or the power went while it was being recorded. Try **Repair** in **Analytics**.

## No Telegram alert

**Settings, Alerts** shows why the last one failed. The most common reasons are no internet in the car, and a chat ID of someone
who never wrote to the bot.

## Report a problem

[Open an issue](https://github.com/ulm0/argus/issues) with your version, card image or Raspberry Pi OS, and the log. Remove
passwords, tokens and network names first.
