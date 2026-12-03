---
title: Promote and roll back
description: Move production to another deployment in a second. Nothing is built again.
---

Both do the same thing: they point production at a deployment that already exists. Promoting moves it to one you choose. Rolling back moves it to the one it had before.

## Roll back

When a release goes wrong, go back first and find out why later.

```console
$ pier rollback
✓ shop.example.com serves 140f78 now, rolled back from db1a63.
  New production builds won't go live until you promote one, or run: pier rollback --undo
```

In the dashboard, open the project and press **Roll back**.

### Production waits after a rollback

As the message says, new production builds are still made, but they don't go live. Otherwise the next push would bring the broken version back.

When you're ready, do one of these:

- **Promote the build with the fix.** It goes live, and later builds go live on their own again.
- **Undo the rollback** with `pier rollback --undo`, if the old version wasn't the problem.

## Promote

Look at a preview, then put that exact build live:

```console
$ pier promote 6b3c2c
✓ shop.example.com serves 6b3c2c now.
```

The ID is the last part of the deployment's own address, and `pier deployments` lists them. In the dashboard, open the deployment and press **Promote to production**.

> Careful: A promoted preview keeps the variables and database it was built with, which are the preview ones. If production has its own, run `pier deploy --prod` instead.

## What doesn't go back

A rollback changes which code runs. It doesn't change your data. If the new version altered a database table, the old one has to cope with it.

The safe way is to change the database in small steps that both versions can live with. Add the new column in one release, and remove the old one in a later release.

If you need the old data too, [restore a backup](/docs/postgres/#restore-a-backup).

## Restart without changing anything

This stops the app's container and starts it again, with the same code and variables:

```sh
pier restart
```
