---
title: Logs
description: Read every request, what your app prints, and the output of each build.
---

There are three kinds of log.

| Log | What's in it | Kept for |
| --- | --- | --- |
| Requests | Every request to your app: the address, the answer and how long it took | 14 days |
| App output | What your app prints while it runs | While its container exists, or 14 days with [traces turned on](/docs/traces/) |
| Build | What was printed while it was built | As long as the deployment |

## In the terminal

In a project's folder, `pier logs` follows requests as they come in:

```console
$ pier logs
2026-12-03T11:57:10Z  200  GET "/"  10.6 ms  6b3c2c
2026-12-03T11:58:15Z  404  GET "/nope"  1.9 ms  2e384d
```

The last part is the deployment that answered. Add an option for the others:

```sh
pier logs --runtime     # what the app prints
pier logs --build       # the latest build
```

Press **Space** to pause and **Esc** to leave. If a server app fails to start during a deploy, its last printed lines are added to the end of the build log, tagged `app`.

## Find something

```sh
pier logs --status errors              # only failed requests
pier logs --status 404 --path /guide   # one kind of answer, on one path
pier logs --since 1h                   # from the last hour
pier logs --runtime --deployment c19e77
```

## In the dashboard

Open **Analytics**, then **Logs**. The fields on the left show their most common values. Click one to see only those lines, and click a line to see everything recorded about it.

Each deployment's page has its own build log and app output.

## Make your app's logs easier to search

Print one JSON object per line, with a `level` and a `message`. With traces turned on, Pier reads the level, so you can look at errors alone.

```js
const line = { level: 'error', message: 'Payment failed', order: 1042 }
console.log(JSON.stringify(line))
```

If a line has a `trace_id`, you can click from it to [the request it belongs to](/docs/traces/).

## Save or pipe them

When the output isn't a terminal, `pier logs` prints what's there and stops. Add `--follow` to keep going:

```sh
pier logs --since 24h > requests.log
pier logs --follow | grep checkout
```
