---
title: How a deploy works
description: Every deploy is kept at its own address, and production is a pointer to one of them. Previews, promotes and rollbacks all follow from that.
---

A deploy makes a new **deployment** and never touches an old one. An **address** points at a deployment. Going live, promoting and rolling back only move that pointer.

Try it. Each button is something you'd do for real, and the board shows which deployment every address serves after it.

:::figure addresses

## From a push to a live address

1. **The code arrives.** You push to GitHub, or run `pier deploy` in a folder.

2. **Pier looks at what it is.** A `package.json`, a `requirements.txt`, a `Dockerfile` or plain HTML each tell it how to build. [Deploy an app](/docs/deploy/) lists what it knows.

3. **It builds.** You can follow the output as it happens, in the dashboard or the terminal.

4. **It checks that the app answers.** A server app has to respond before anything points at it.

5. **The address moves.** Visitors get the new deployment from their next request. The old one stays where it is.

If the build fails, or the app doesn't answer, step 5 never happens. Your visitors keep the version they had.

## The three kinds of address

| Address | What it serves |
| --- | --- |
| `shop.example.com` | Production. It moves when you deploy, promote or roll back. |
| `feat-search--shop.example.com` | The newest deployment of the branch `feat/search`. It moves with each push to the branch. |
| `shop-c19e77.example.com` | One deployment, for as long as it's kept. It never moves. |

A pull request also gets an address with its number: `pr-42--shop.example.com`.

Branch and pull request addresses come from GitHub. A preview from `pier deploy` has only its own address, the third kind.

## Static sites and server apps

Pier treats two kinds of app differently.

- **A static site** is a folder of files once it's built. Pier serves the files itself, and nothing has to keep running.
- **A server app** is a program that answers requests. Each deployment runs in a container of its own.

## When an app sleeps

Production never sleeps. A preview of a server app stops after 30 minutes without a visit, so old previews don't use up memory. The next visit starts it again, and that one request waits while the app boots.

Static sites have nothing to stop, so they're always there. To change the 30 minutes, see [Server options](/docs/server-options/).

## Which variables a deployment gets

A deployment gets its variables, and its database, when it's built. A preview gets the preview ones. If you promote that preview, production runs with the preview's variables.

So when production needs its own values, deploy with `pier deploy --prod` or push to the production branch. Promote when the two are the same. [Environment variables](/docs/variables/) has more.
