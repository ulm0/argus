---
title: Webhooks
weight: 50
aliases: ["/guide/webhook/"]
lead: "Call your own web address at each event."
---

Argus can call a web address of yours at each event, for example Home Assistant or your own script. Set it in **Settings,
Alerts**, then restart Argus.

It sends a `POST` with this body:

```json
{
  "event_name": "2026-12-30_12-09-30",
  "timestamp": "2026-12-30T15:09:35Z",
  "cameras": 40
}
```

`timestamp` is when Argus saw the event, and `cameras` is how many video files it has.

With a **signing secret**, the header `X-Argus-Signature` is the HMAC-SHA256 of the body in hexadecimal. Compare it before you
trust the call.
