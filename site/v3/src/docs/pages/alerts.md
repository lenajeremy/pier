---
title: Alerts
description: Get a message when something breaks, and another when it's fixed.
---

Pier sends one message when a problem starts, however often it happens, and one when it's over.

## Choose where they go

Open **Alerts** in the main menu. The owner can set up any of these:

| Channel | What you need |
| --- | --- |
| Email | An SMTP server, or a Resend account |
| Slack or Discord | A webhook address from the channel's settings |
| Webhook | An address of your own that takes JSON |

Press **Send a test alert** after you save, so you know it works.

## What you're told about

These are on as soon as a channel is set up:

| You get a message when | And again when |
| --- | --- |
| A production deploy fails | Production builds again |
| A preview fails to build, unless you turn it off | That branch builds again |
| Production fails three health checks in a row | It passes again |
| A database stops answering for three minutes | It answers again |
| A nightly backup fails | The next one works |
| A scheduled job fails | It next succeeds |

Pier also restarts an app that fails its health checks, so the second message often follows soon after the first.

## Alert on a number

With [traces and metrics](/docs/traces/) turned on, you can add rules of your own. Open a project's **Analytics**, then **Alerts**, and press **New rule**. There are four to start from:

- responses are slow
- too many server errors
- the app logged errors
- requests stopped

A rule has a number to watch, a line, and how long the number may stay past it. "Over 2 seconds for 5 minutes" ignores one slow minute and tells you about a real problem. The form draws the number's past, so you can see when the rule would have gone off.

Pier checks rules every minute. Each time one goes off is kept for 90 days, with the traces from that time one click away.

## Use a webhook

Pier sends each alert as JSON. These are the main fields:

```json
{
  "event": "health.failing",
  "project": "shop",
  "title": "shop: production is failing its health check",
  "summary": "shop.example.com failed 3 health checks in a row...",
  "recovered": false,
  "url": "https://pier.example.com/projects/shop/deployments/c19e77",
  "at": "2026-12-03T11:57:10Z"
}
```

The `event` is one of `deploy.failed`, `health.failing`, `database.down`, `backup.failed`, `job.failed` and `rule.firing`. When it's fixed you get the same name ending in `.recovered`, such as `health.recovered`.

Pier shows you a signing secret once, when you save. Use it to check that a request came from your server. The `X-Pier-Signature` header is `sha256=` and the HMAC of the body:

```js
import { createHmac, timingSafeEqual } from 'node:crypto'

function fromPier(body, header) {
  const hmac = createHmac('sha256', process.env.PIER_WEBHOOK_SECRET)
  const ours = Buffer.from('sha256=' + hmac.update(body).digest('hex'))
  const theirs = Buffer.from(header)
  return ours.length === theirs.length && timingSafeEqual(ours, theirs)
}
```

Use the body exactly as it arrived, before anything parses it.

## If alerts don't arrive

The **Alerts** page shows when each channel last worked, and the error if it didn't. Pier sends at most 20 alerts in 10 minutes, so a bad night can't fill your inbox.
