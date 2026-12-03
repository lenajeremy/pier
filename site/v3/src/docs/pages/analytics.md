---
title: Analytics and events
description: See who visits and what they do. Visits are counted from the start, and your app can add events of its own.
---

Open a project's **Analytics** tab. There's nothing to install and no script to add to your pages, because Pier already handles every request.

## What you see

- **Visitors and page views**, next to the same time before.
- **Error rate and response time**, with every production deploy marked on the chart. When errors jump right after a deploy, you see it.
- **Top pages, referrers, browsers and devices.**
- **The slowest routes.**
- **Bots**, counted on their own so they don't inflate the rest.

Click a page or a referrer to see only that. You can look back 14 days, at production or previews.

Countries show up only when your domain goes through Cloudflare, which is what adds them.

## Privacy

Pier sets no cookies and doesn't store visitors' IP addresses. It counts a visitor with a scrambled code that changes every day, so nobody can be followed from one day to the next. It all stays on your server.

## Count your own events

An event is something that matters to your app, such as a sign-up or an order. It has a name, and it can have a number, a person and some details.

From your server:

:::tabs
```js title="Node"
await fetch(process.env.PIER_EVENTS_URL, {
  method: 'POST',
  headers: { authorization: `Bearer ${process.env.PIER_EVENTS_TOKEN}` },
  body: JSON.stringify({
    name: 'order',
    value: 42.5,
    user: 'u_123',
    props: { plan: 'pro' },
  }),
})
```

```py title="Python"
import os, requests

requests.post(
    os.environ["PIER_EVENTS_URL"],
    headers={"authorization": f"Bearer {os.environ['PIER_EVENTS_TOKEN']}"},
    json={"name": "order", "value": 42.5, "user": "u_123", "props": {"plan": "pro"}},
)
```
:::

Pier sets both variables for you. From a page in the browser, there's no token to send:

```js title="In the browser"
navigator.sendBeacon('/_pier/event', JSON.stringify({ name: 'search' }))
```

| Field | What it is |
| --- | --- |
| `name` | Required. Up to 64 letters, digits and `_ . : / -` |
| `value` | A number to add up, such as an order's total |
| `props` | Up to 20 details to split the event by |
| `user` | Your own ID for the person, so events from your server can be joined up |

You can send a list of up to 50 events at once. A project can send 6,000 a minute, and they're kept for 90 days.

## See where people drop off

Under **Events**, pick a few in order, such as `signup`, then `project_created`, then `paid`. The funnel shows how many people made it from each one to the next.
