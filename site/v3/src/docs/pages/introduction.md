---
title: What Pier is
description: Pier builds and runs your apps on a server you own. This page explains the idea and the words the rest of the docs use.
---

Pier turns a Linux server into a place to deploy apps. You push code or run one command. Pier builds it, starts it, and gives it an address with HTTPS.

It does the job of a hosting service such as Vercel or Railway, on one machine that you control. Pier is open source under the [MIT licence](https://github.com/lenajeremy/pier/blob/main/LICENSE), with no seats or usage to pay for, only the server.

:::links
- [Deploy your first app](/docs/quickstart/) From an empty server to a live page, in about 15 minutes.
- [See how a deploy works](/docs/how-it-works/) The one idea that makes the rest easy.
:::

## What you get

- **An address for every deploy.** Each build keeps its own link, so you can look at any version at any time.
- **Previews.** Every branch and pull request gets a working copy of the app before it goes live.
- **Instant rollbacks.** The last version is still there, so going back takes a second and builds nothing.
- **SQLite or Postgres, file storage and scheduled jobs**, added to a project when you need them.
- **Analytics, logs, traces and alerts**, without sending your visitors' data to anyone else.

## What you need

| You need | Details |
| --- | --- |
| A Linux server | Any provider, or your own machine. 64-bit, Intel/AMD or ARM, with systemd. 2 GB of memory is a good start. |
| 10 GB of free disk | 20 GB is comfortable. Every build you keep takes some space. |
| A domain | One you can add DNS records to. Your apps' addresses go under it. |
| An app | Plain HTML, a frontend framework, or a server in any language. See [Deploy an app](/docs/deploy/). |

Pier needs Docker on the server. The installer offers to install it for you on Ubuntu and Debian.

## The parts

| Part | What it does | Where it runs |
| --- | --- | --- |
| `pierd` | Builds your apps, runs them, and answers every request to them. | The server |
| The dashboard | Where you see and change everything. `pierd` serves it at an address you choose. | Your browser |
| `pier` | The command line, for deploying and reading logs from your own computer. | Your computer |

Most things can be done in the dashboard or on the command line. These docs show both.

## Words used here

| Word | What it means |
| --- | --- |
| Project | One app. It has a name, such as `shop`, and everything below belongs to it. |
| Deployment | One build of a project. It never changes, and keeps its own address. |
| Production | The deployment your visitors get, at the project's main address. |
| Preview | Any deployment that isn't production. |
| Promote | Point production at a deployment that's already built. |
| Roll back | Point production at the deployment it had before. |
| Base domain | The domain your projects' addresses go under. With `example.com`, the project `shop` is at `shop.example.com`. |

The examples use `example.com` as the base domain, `pier.example.com` for the dashboard and a project called `shop`. Put your own in their place.
