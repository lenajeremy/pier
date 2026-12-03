---
title: Scheduled jobs
description: Run a command or call your app on a schedule, such as a nightly cleanup or an hourly sync.
---

Open the project's **Jobs** tab and press **Add job**. Give it a name, what to do, and when.

## What a job can do

| Choose | What happens | Good for |
| --- | --- | --- |
| Run a command | Pier starts a fresh copy of production's app and runs your command in it, with production's variables and database. | Scripts you already have, such as `npm run cleanup` |
| Call a path | Pier sends a request to your app, such as `POST /api/cron`. Any 2xx answer is a success. | Work that's already in the app, and static sites |

A static site has no server to run a command in, so it can only call a path.

## When it runs

The schedule is five fields: minute, hour, day of the month, month, day of the week. The form says in words what you typed, and when the next run is.

| Schedule | Runs |
| --- | --- |
| `*/15 * * * *` | Every 15 minutes |
| `0 * * * *` | Every hour, on the hour |
| `0 3 * * *` | Every day at 03:00 |
| `0 9 * * 1-5` | At 09:00, Monday to Friday |
| `0 0 1 * *` | At midnight on the first of each month |

Times are UTC unless you choose a place, such as `Europe/London`.

## Check that a call came from Pier

Anyone can request a path on your app. Pier sends a secret with each call, and your app has the same one in `CRON_SECRET`. Compare them:

:::tabs
```js title="Node"
app.post('/api/cron', async (req, res) => {
  if (req.headers.authorization !== `Bearer ${process.env.CRON_SECRET}`) {
    return res.sendStatus(401)
  }
  await syncOrders()
  res.sendStatus(200)
})
```

```py title="Python"
@app.post("/api/cron")
def cron(request: Request):
    if request.headers.get("authorization") != f"Bearer {os.environ['CRON_SECRET']}":
        raise HTTPException(401)
    sync_orders()
    return {"ok": True}
```
:::

Redirects count as a failure, so use the exact path.

## Run one now

```sh
pier jobs                  # every job, its last run and its next
pier jobs run cleanup      # run it and follow what it prints
```

The **Jobs** tab has **Run now** too. Each run's output is kept for 30 days.

## Good to know

- **One at a time.** If a run is still going when the next is due, the next is skipped.
- **Missed runs aren't made up.** If the server was off at 03:00, the job waits for the next 03:00.
- **A run stops after 15 minutes.** You can choose 1, 5, 15, 30 or 60 minutes.
- **A failure sends an alert**, with the end of the job's output, and another when it next succeeds. See [Alerts](/docs/alerts/).
