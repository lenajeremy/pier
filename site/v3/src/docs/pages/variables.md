---
title: Environment variables
description: Give your app its keys and settings, with different values for production and previews.
---

Set one or more from the command line:

```console
$ pier env set STRIPE_KEY=sk_live_456 --env production
✓ Set STRIPE_KEY for production.
  Deploys get it from their next build.
```

Or open the project's **Variables** tab, where you can also paste a whole `.env` file.

Your app reads them as ordinary environment variables:

:::tabs
```js title="Node"
const key = process.env.STRIPE_KEY
```

```py title="Python"
key = os.environ["STRIPE_KEY"]
```

```go title="Go"
key := os.Getenv("STRIPE_KEY")
```
:::

## Deploy again to use a change

A deployment gets its variables when it's built, and they never change after that. So after you set one, deploy again. This also means that a rollback goes back to the old variables with the old code.

## Production and previews

Each variable is for production, for previews, or for both. Both is the default. A name can have a different value in each.

```sh
pier env set API_URL=https://api.example.com --env production
pier env set API_URL=https://staging.example.com --env preview
```

## See and remove them

```sh
pier env                 # the names, and where each one applies
pier env rm STRIPE_KEY
```

Values are stored encrypted. Members can look at one in the dashboard. Viewers see only the names.

## Share one between projects

When several projects need the same value, set it once. Open **Shared variables**, add it, and choose the projects. If a project has its own variable of the same name, that one wins.

## Variables in a static site

A static site has no server to read variables, so they're used while it builds. They end up in files anyone can read, so never put a secret in one.

## Names to leave alone

Pier sets some variables itself, such as `PORT` and `DATABASE_URL`. [Variables Pier sets](/docs/environment/) lists them. If you set `DATABASE_URL` yourself, yours wins, which is how to use a database from somewhere else.

A value can be up to 64 KB.
