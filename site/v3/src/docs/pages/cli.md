---
title: Commands
description: Every pier command, and what it does.
---

A command works on the project that the folder is linked to. To choose another, put its name at the end, or add `--project NAME`. Most commands explain themselves with `-h`.

## The interactive view

```sh
pier
```

With nothing after it, `pier` opens a view of all your projects in the terminal. Move with the arrow keys or the mouse, and press **Enter** to open something. Every key is listed when you press `?`.

## Deploy

| Command | What it does |
| --- | --- |
| `pier deploy [FOLDER]` | Build a preview |
| `pier deploy --prod` | Build and put it live |
| `pier deploy --project NAME --create` | Make the project first, if it's new |
| `pier promote ID` | Put a deployment that's already built live |
| `pier rollback` | Go back to what was live before |
| `pier rollback --undo` | Undo that |
| `pier restart` | Restart the app without building |

## Projects

| Command | What it does |
| --- | --- |
| `pier rename NEW` | Rename this folder's project. `pier rename OLD NEW` renames any. |
| `pier rename NEW --keep-address` | Rename it, and leave production where it is |
| `pier address` | Print where production is |
| `pier address NAME` | Move production to another name. `--reset` goes back. |
| `pier delete PROJECT` | Delete a project and everything it has |

[Renaming a project](/docs/domains/#rename-a-project) says what moves and what stays.

## Look

| Command | What it does |
| --- | --- |
| `pier board` | Every address on the server and what it serves |
| `pier deployments` | A project's deployments, newest first |
| `pier logs` | Follow requests |
| `pier logs --runtime` | Follow what the app prints |
| `pier logs --build` | Read the latest build |

`pier logs` also takes `--since 1h`, `--status 404`, `--path /guide`, `--deployment ID`, `--limit 500`, `--once` and `--follow`. [Logs](/docs/logs/) has examples.

## Variables

| Command | What it does |
| --- | --- |
| `pier env` | List them |
| `pier env set NAME=VALUE` | Set one or more |
| `pier env rm NAME` | Remove one or more |

Add `--env production` or `--env preview` to change only one. [More about variables](/docs/variables/).

## Databases

| Command | What it does |
| --- | --- |
| `pier db` | The project's databases |
| `pier db create --sqlite` | Give the project SQLite, for a small one |
| `pier db create --postgres` | Give it Postgres. `--memory 1024` sets its size. |
| `pier db add NAME` | Add a database. `--env` and `--var` say who gets it, and as what. |
| `pier db link NAME` | Change who gets it |
| `pier db query "SQL"` | Run SQL and print the result |
| `pier db pull` | SQLite: save a copy on your computer. `--output` names the file. |
| `pier db tunnel` | Postgres: reach it from your computer. `--env .env.local` writes its URL to a file. |
| `pier db psql` | Postgres: open a SQL prompt |
| `pier db url` | Print the URL that apps on Pier use |
| `pier db external` | Postgres: make a URL for something outside Pier |
| `pier db backup` | Back up every database now |
| `pier db backups` | List the backups |
| `pier db rm NAME` | Delete one, after a last backup |

Add `--db NAME` to choose a database. More about [SQLite](/docs/sqlite/) and [Postgres](/docs/postgres/).

## File storage

| Command | What it does |
| --- | --- |
| `pier storage` | The project's buckets |
| `pier storage add NAME` | Add one. `--public` lets anyone read its files. |
| `pier storage link NAME` | Change who gets it |
| `pier storage env NAME` | Print its variables for a local `.env` file |
| `pier storage ls NAME` | List files |
| `pier storage put FILE NAME` | Upload a file |
| `pier storage get NAME/KEY` | Download a file |
| `pier storage rm NAME` | Delete the bucket and every file in it |

[More about file storage](/docs/storage/).

## Jobs

| Command | What it does |
| --- | --- |
| `pier jobs` | Every scheduled job, its last run and its next |
| `pier jobs run NAME` | Run one now and follow it |

## Your account and versions

| Command | What it does |
| --- | --- |
| `pier login ADDRESS` | Sign this computer in |
| `pier logout` | Sign it out |
| `pier version` | The versions here and on the server |
| `pier upgrade` | Update the command line |
| `pier upgrade --server` | Update the server |
| `pier docs` | A short guide, in the terminal |

## In scripts

When the output isn't a terminal, it's plain text. `--plain` asks for that anywhere, and `NO_COLOR=1` takes out the colours. A command that fails exits with an error, and deleting something needs `--yes`.

To sign in without a browser, set `PIER_SERVER` and `PIER_TOKEN`. See [Deploy from CI](/docs/deploy/#deploy-from-ci).
