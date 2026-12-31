---
title: Wi-Fi, access point and Bluetooth
weight: 60
aliases: ["/guide/network/"]
lead: "Reach Argus at home and in the car."
---

All of this is in **Settings, Network**.

## Wi-Fi

Scan, connect, and see or forget the saved networks. Changing the Wi-Fi can cut off the page you are on: open it again on the
new network.

## Access point

Away from your Wi-Fi, the Pi makes its own network, so you can open Argus in the car.

- **Name:** `Argus`. **Address:** `http://192.168.4.1`.
- **Password:** each Pi has its own random one. See it with **Show** or **Copy** in Settings, or in `config.yaml` under
  `offline_ap`.

| Mode | What it does |
|---|---|
| Auto | On only while there is no Wi-Fi |
| Always on | On next to your Wi-Fi |
| Always off | Never. Without Wi-Fi you then cannot reach Argus |

While the access point is on, Argus tries your saved Wi-Fi again every few minutes.

## Internet from your phone

In the car the Pi can use your phone's internet over Bluetooth, for example to send alerts:

1. Turn on the personal hotspot (Bluetooth tethering) on your phone.
2. In **Bluetooth Tethering**, scan, pair your phone and connect.

**Share internet to clients** passes that internet on to the devices on the Pi's own network.
