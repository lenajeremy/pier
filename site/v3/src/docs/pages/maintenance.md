---
title: Disk, backups and cleanup
description: Keep the server healthy. Where the disk goes, what to clear, and how to have a copy of everything somewhere else.
---

**Server** in the dashboard shows the CPU, memory and disk for the last 7 days, and what is using the disk.

## Free up disk space

Every deployment is kept so that you can go back to it. On a small disk, that adds up. These are safe to clear, and each has a button under **Server**:

| Clear this | What you lose |
| --- | --- |
| Build cache | The next build of each project downloads its packages again |
| Docker build cache | The next build of each server app starts from the beginning, and dangling images are removed |
| Inactive previews | Replaced previews (and failed or unaliased previews older than a day), along with their containers, images, sources and logs |
| Old deployments | Production deployments beyond the latest 3 per project, along with their containers, images, sources and logs |

Live production, the latest 3 production deployments per project, active branch previews and databases are never touched.

## Keep a copy somewhere else

Pier's database backups are on the server itself. That covers a mistake, such as a bad migration. It doesn't cover losing the server.

The simplest answer is your provider's snapshots or automatic backups. They copy the whole machine, so they cover your apps, databases, variables and certificates together.

To copy only the databases, take this folder to another machine on a schedule:

```text
/var/lib/pier/backups
```

## What's on the server

Everything is in `/var/lib/pier`:

| Path | What it is |
| --- | --- |
| `pier.db` | Projects, deployments, members and settings |
| `secret.key` | What your variables are encrypted with. Without it they can't be read. |
| `deployments/` | The built files of static sites |
| `logs/` | Build logs |
| `sqlite/` | SQLite databases |
| `backups/` | Database backups |

Postgres databases are in Docker volumes. To copy a SQLite database, use `pier db pull` or a backup: the file on its own can miss the newest changes.

## Check that Pier is running

```sh title="On the server"
sudo systemctl status pierd        # is it running?
sudo journalctl -u pierd -f        # what is it saying?
sudo systemctl restart pierd       # start it again
```

Server apps run in their own containers and keep running while Pier restarts. Requests come in through Pier, so for a second or two nothing answers.

## If the server restarts

Pier starts by itself, and so do your apps and databases.
