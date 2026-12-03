---
title: Coding agents
description: Let a coding agent such as Claude Code or Cursor deploy to your server and look after your apps.
---

Agents can use the same `pier` command that you do. It never stops to ask a question when an agent runs it, and its output is plain text.

## Tell the agent about it

`pier docs` prints a short guide written for agents, with the version you have installed. Point your agent at it from your project's instructions file, such as `CLAUDE.md` or `AGENTS.md`:

```text title="AGENTS.md"
This project is deployed with Pier. Run `pier docs` to learn how.
Deploy previews with `pier deploy`. Ask me before you use --prod.
```

That's usually enough. Then ask for things in plain words: "Deploy a preview", "Why did the last build fail?" or "Add a Postgres database and use it for sessions".

## Give it access

On your own computer, an agent uses your sign-in, so there's nothing to do.

On another machine, set two variables:

```sh
export PIER_SERVER=https://pier.example.com
export PIER_TOKEN=...          # on the server: sudo pierd token
```

> Careful: An agent can do what you can. With your sign-in or that token it can change production and delete things. For an agent on another machine, invite a **member** for it and sign in there with `pier login`. A member can't change the server or who has access, and you can remove it at any time.

## What it can do

- Make a project and deploy it: `pier deploy --project shop --create`
- Read why something failed: `pier logs --build --once`
- Read what the app prints: `pier logs --runtime --once`
- Set variables, add a database or a bucket, and run a job
- Go back: `pier rollback`

Deleting needs `--yes`, so it doesn't happen by accident.
