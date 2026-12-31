---
title: Security
weight: 40
aliases: ["/reference/security/"]
lead: "What protects your clips, and what does not."
---

- **The first visit chooses the web password.** Open the page soon after you install Argus.
- **Every Pi has its own passwords** for the access point and the network folders. None are shared between installations.
- **Whoever has the card has everything:** the recordings and the settings are not encrypted. If you lose it, change your Wi-Fi
  password and revoke the Telegram bot with @BotFather.
- **Do not put Argus on the internet.** It is made for your own network, and it uses `http`. To reach it from outside, use a VPN.
- Behind a reverse proxy with its own domain, add the domain to `web.allowed_hosts`: Argus refuses names it does not know.
- **Downloads are checked** against the SHA-256 published with each release. They are not signed.

Found a security problem? Please report it [privately on GitHub](https://github.com/ulm0/argus/security).
