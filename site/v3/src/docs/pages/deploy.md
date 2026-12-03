---
title: Deploy an app
description: How Pier works out what your app is, what a server app has to do, and how to change the way it builds.
---

Deploy the folder you're in:

```sh
pier deploy --project shop --create   # the first time: makes the project
pier deploy                           # a preview
pier deploy --prod                    # live
```

Or [connect GitHub](/docs/github/) and push. Both build the same way.

## What Pier builds

You don't write a config file. Pier looks at your files, in this order, and uses the first that fits.

| It finds | It builds |
| --- | --- |
| A `Dockerfile` | Your image, exactly as you wrote it |
| A `railpack.json` | A server, with the settings in that file |
| A `package.json` with a `build` script | A static site for Vite, Astro, Next.js exports, SvelteKit, Eleventy and Create React App. Otherwise a Node server. |
| `go.mod`, `requirements.txt`, `pyproject.toml`, `Gemfile`, `composer.json`, `Cargo.toml` and others | A server in that language |
| An `index.html`, or one in `public` | A static site, with nothing to build |
| A `package.json` with a `start` script | A Node server |

Each build says what it found in its first lines, so you can check:

```console
build   next 16, found in package.json
```

[Framework guides](/docs/frameworks/) has a working example of each.

## What a server app has to do

Two things. They're the cause of most first deploys that fail.

- **Listen on the port in `PORT`.** Pier sets this variable. It's 8080 unless you choose another.
- **Listen on `0.0.0.0`, not `localhost`.** An app on `localhost` can only be reached from inside its own container.

```js title="server.js"
app.listen(process.env.PORT, '0.0.0.0')
```

Files an app writes to its own disk are gone with the next deploy. Keep data in [Postgres](/docs/postgres/) and uploads in [file storage](/docs/storage/).

## Health checks

Before a new version goes live, Pier asks it for `/` and waits for an answer. Anything below a 500 counts, so a 404 is fine. If nothing answers, the deploy fails and your visitors keep the old version.

Pier asks again every 30 seconds while the app serves production. After three failures in a row it restarts the app and [sends an alert](/docs/alerts/).

To check something better than `/`, make a path that answers 200 only when the app really works. Then set it as **Health check path** in the project's **Settings**. With a path of your own, only a 2xx or 3xx answer counts.

## Change how it builds

Open the project's **Settings**. Each field shows what Pier found, and what you type replaces it.

| Setting | Use it when |
| --- | --- |
| Preset | Pier guessed the wrong kind of app |
| Root directory | The app is in a folder of the repository, such as `apps/web` |
| Install command | You don't use the usual one for your package manager |
| Build command | Your build script has another name |
| Output folder | The built site isn't in the usual folder |
| Start command | The app starts another way than the image says |

Changes apply from the next deploy.

## Memory and CPU

A server app can use up to 1 GB of memory. Change it under **Settings**, from 256 MB to 8 GB, or with no limit. An app that goes over its limit is stopped and started again.

There's no CPU limit unless you set one.

## What gets uploaded

`pier deploy` sends what Git would keep, so anything in `.gitignore` stays on your computer. It never sends `node_modules`, `.git` or `.env` files. Put secrets in [variables](/docs/variables/) instead.

It sends the files as they are now, including changes you haven't committed.

## Deploy from CI

Give the job two variables and it can deploy without signing in:

```sh
export PIER_SERVER=https://pier.example.com
export PIER_TOKEN=...          # on the server: sudo pierd token
pier deploy --project shop --prod
```

The command exits with an error if the build fails, so the job fails too.

> Careful: That token can do anything on the server. Keep it in your CI's secrets.
