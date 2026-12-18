---
title: SQLite
description: A database that's one file. It takes no memory and almost no disk, which suits a small project.
---

1. **Add it**

   ```console
   $ pier db create --sqlite
   ✓ shop has SQLite: production and preview get a database each.
   ```

   Or open the project's **Database** tab, press **Add a database** and choose **SQLite**.

2. **Open the file in your app**

   Pier puts its path in `DATABASE_PATH`, and the same as a URL in `DATABASE_URL`.

   :::tabs
   ```js title="Node"
   import Database from 'better-sqlite3'

   const db = new Database(process.env.DATABASE_PATH, { timeout: 5000 })
   ```

   ```py title="Python"
   import os, sqlite3

   db = sqlite3.connect(os.environ["DATABASE_PATH"], timeout=5)
   ```

   ```ts title="Drizzle"
   import { drizzle } from 'drizzle-orm/libsql'

   export const db = drizzle(process.env.DATABASE_URL!)
   ```

   ```prisma title="Prisma"
   datasource db {
     provider = "sqlite"
     url      = env("DATABASE_URL")
   }
   ```
   :::

3. **Deploy**

   ```sh
   pier deploy --prod
   ```

The file stays when you deploy again. Only the project's own apps can open it.

## SQLite or Postgres

| | SQLite | Postgres |
| --- | --- | --- |
| Good for | A small project: a blog, a bot, an internal tool | Many people writing at once, `pgvector`, tools that connect from outside |
| Memory | None of its own | About 45 MB when idle, up to the limit you set |
| Disk when empty | 8 KB | About 45 MB |
| Backups, **Data** and **Query** | Yes | Yes |
| From your computer | Save a copy with `pier db pull` | Connect with `pier db tunnel` |

A project has one or the other. Pier doesn't convert between them: to change, save your data, delete the database and create the other kind.

## Two databases to start with

| Database | Who uses it | Where it is |
| --- | --- | --- |
| `production` | Production | `/data/production/data.db` |
| `preview` | Every preview | `/data/preview/data.db` |

Your code is the same in both, and a preview can't open production's file. [Add another](/docs/postgres/#add-another-database) the same way as with Postgres. One added as `EVENTS_URL` also gives `EVENTS_PATH`.

## Let writes wait their turn

SQLite takes one write at a time. During a deploy the old and the new version run together for a moment, so two may write at once. Set a timeout of 5 seconds, as in the examples above, and a write waits for the other instead of failing. In plain SQL it's:

```sql
PRAGMA busy_timeout = 5000;
```

## Run migrations

Run them when the app starts, before it begins to listen. The file isn't there during the build.

```json title="package.json"
{
  "scripts": { "start": "prisma migrate deploy && node server.js" }
}
```

## Rails and Django

They write a SQLite URL their own way. Set `DATABASE_URL` yourself in **Variables**, and yours is used:

| Framework | `DATABASE_URL` for production |
| --- | --- |
| Rails | `sqlite3:/data/production/data.db` |
| Django, with `dj-database-url` | `sqlite:////data/production/data.db` |

## Look at the data

The **Database** tab shows your tables and runs SQL. So does the CLI:

```sh
pier db query "SELECT * FROM users LIMIT 10"
pier db pull                       # save production's as shop.db on this computer
pier db pull --db preview --output preview.db
```

`pier db pull` takes a clean copy while the app runs. It doesn't send changes back.

## Backups

They work as they do [with Postgres](/docs/postgres/#backups): every night at 03:00, the last 7 kept, and one before a restore or a delete. A backup you download is a database file, ready to open.

A restore replaces the data while the app stays connected.

> Careful: Backups are kept on the same server as the database. If you lose the server, you lose both. Download one now and then from the **Database** tab, or turn on your provider's snapshots.

## Keep only the database there

The folder is for the database. Backups don't include other files you put in it, and deleting the database deletes them. For uploads, use [file storage](/docs/storage/).
