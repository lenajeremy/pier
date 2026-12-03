---
title: Update Pier
description: Update the server and the command line. Your data and settings stay as they are.
---

There are two things to update: Pier on the server, and the `pier` command on each computer. They work best when they're the same version.

See what you have, and whether there's something newer:

```sh
pier version
```

## The server

Open **Server** in the dashboard. When a new version is out, it says so and has an **Update** button. Or from your computer:

```sh
pier upgrade --server
```

Only the owner can do this. It takes a few seconds. The server apps keep running, but Pier itself restarts, so a visitor in that moment may have to load the page again.

## The command line

```sh
pier upgrade
```

If `pier` is somewhere you can't write to, it prints the command to run instead.

## What's new

Each version's changes are on [the releases page](https://github.com/lenajeremy/pier/releases).

## If the Update button isn't there

A server that was set up with an old version doesn't have the part that updates it. Run the installer once more. It keeps everything, and the button works from then on.

```sh title="On the server"
curl -fsSL {{origin}}/install | sudo sh
```
