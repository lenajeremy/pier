---
title: Previews
description: A working copy of your app for every branch and pull request, so you can look before you put it live.
---

A preview is any deployment that isn't production. It's a real one: it runs the same way, at a real address with HTTPS.

## Make one

| You do this | The preview is at |
| --- | --- |
| Push to a branch on GitHub | `feat-search--shop.example.com` |
| Open a pull request | `pr-42--shop.example.com` |
| Run `pier deploy` | `shop-c19e77.example.com` |

The first two follow the branch, so the link you shared shows each new push. Every deployment also keeps an address of its own, like the third.

## Give previews their own data

Previews have separate variables from production. Set a test key for previews and the real one for production:

```sh
pier env set STRIPE_KEY=sk_test_123 --env preview
pier env set STRIPE_KEY=sk_live_456 --env production
```

Pier's databases do this for you. Previews get a database called `preview`, so trying out a migration never touches production's data. For files, [add a bucket](/docs/storage/#keep-previews-files-apart) for previews.

## Who can see a preview

Anyone with its address. Branch names can be guessed, so don't rely on the address being secret. If a preview shows something private, put a sign-in in the app.

## Sleeping previews

A preview of a server app stops after 30 minutes without a visit and starts again on the next one. That first request waits while it boots. Static previews are always there.

## Clean up old ones

Every preview stays until you remove it. When the disk fills up, open **Server**, find **Inactive previews** and press **Remove**. It removes replaced previews right away, plus failed or unaliased previews older than a day, along with their containers and Docker images. Active branch previews and production are never touched.

## Put a preview live

Promote it. Nothing is built again, so what you tested is what goes live. See [Promote and roll back](/docs/rollbacks/).
