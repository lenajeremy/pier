---
title: Postgres
description: Give a project its own database. Your app finds it in DATABASE_URL, and Pier backs it up every night.
---

1. **Add it**

   ```console
   $ pier db create --postgres
   ✓ shop has Postgres, with 256 MB of memory: production and preview get a database each.
   ```

   Or open the project's **Database** tab, press **Add a database** and choose **Postgres**.

2. **Read `DATABASE_URL` in your app**

   :::tabs
   ```js title="Node"
   import pg from 'pg'

   const db = new pg.Pool({ connectionString: process.env.DATABASE_URL })
   ```

   ```py title="Python"
   import os, psycopg

   db = psycopg.connect(os.environ["DATABASE_URL"])
   ```

   ```ts title="Drizzle"
   import { drizzle } from 'drizzle-orm/node-postgres'

   export const db = drizzle(process.env.DATABASE_URL!)
   ```

   ```prisma title="Prisma"
   datasource db {
     provider = "postgresql"
     url      = env("DATABASE_URL")
   }
   ```
   :::

3. **Deploy**

   ```sh
   pier deploy --prod
   ```

That's all. There's no password to copy, and nothing outside the project can reach the database.

For a small project, [SQLite](/docs/sqlite/) does the same with no server to run, so it takes almost no memory or disk.

## Two databases to start with

A project's Postgres is one server that can hold many databases. It starts with two:

| Database | Who uses it | Given as |
| --- | --- | --- |
| `production` | Production | `DATABASE_URL` |
| `preview` | Every preview | `DATABASE_URL` |

Your code is the same in both. A preview can change or delete anything without touching production's data.

To have previews use production's data instead, link them to it:

```sh
pier db link preview --env none
pier db link production --env production,preview
```

## Run migrations

Run them when the app starts, before it begins to listen. Each deploy then brings its database up to date, and a migration that fails stops the deploy.

```json title="package.json"
{
  "scripts": { "start": "prisma migrate deploy && node server.js" }
}
```

Use the same idea with your own migration tool. Don't run migrations in the build. The database can't be reached from there.

## Extensions and pgvector

Postgres 18 comes with `pgvector` installed, along with Postgres's standard extensions. Enable it from a migration or in **Query**:

```sql
CREATE EXTENSION IF NOT EXISTS vector;
```

App roles own their databases and can enable `vector` and other trusted extensions without superuser access. Backups and restores preserve them.

## Use it from your computer

Open a tunnel, and your own tools can connect:

```sh
pier db tunnel                     # on localhost:5433, until you press Ctrl-C
pier db tunnel --env .env.local    # and write its URL into that file
pier db psql                       # or go straight to a SQL prompt
```

These use production's database. Add `--db preview` for the other one.

The **Database** tab also shows your tables and runs SQL, with nothing to install.

## Backups

Pier backs up every database at 03:00 each night, in the server's time, and keeps the last 7. It also takes one before a restore or a delete.

```sh
pier db backup      # take one now
pier db backups     # list them
```

> Careful: Backups are kept on the same server as the database. If you lose the server, you lose both. Download one now and then from the **Database** tab, or turn on your provider's snapshots.

### Restore a backup

Open the **Database** tab, find the backup, and choose **Restore** from its menu. Pier backs up what's there first, loads the old one beside it, and then swaps them. If loading fails, nothing changes.

## Add another database

```sh
pier db add analytics --env production --var ANALYTICS_URL
```

Production now gets `ANALYTICS_URL` as well as `DATABASE_URL`, from its next deploy.

## Connect something outside Pier

A tool that isn't on your server, such as a reporting service, needs an external URL:

```sh
pier db external
```

It prints a URL with its own password, over an encrypted connection. Port 5432 has to be open in your provider's firewall. You can revoke the URL in the **Database** tab, which closes its connections.

## Size

A database gets 256 MB of memory, which is plenty for most small apps. Give it more when you create it, or later with **Change memory** in the **Database** tab:

```sh
pier db create --memory 1024
```

The choices are 128, 256, 512, 1024, 2048 and 4096 MB.

## Delete it

Deleting a database takes one last backup. Deleting a whole project keeps its last backups for 30 days, in `/var/lib/pier/backups/deleted` on the server.
