# Pier, for people and coding agents

Pier runs apps on your own server: it builds a folder or a GitHub push, gives
every build its own address, and keeps production on the one you choose.
Everything below works without a terminal prompt, so an agent can run it.

## Sign in

    pier login pier.example.com      # once; a person approves it in the dashboard

Or, in CI and other machines, set PIER_SERVER (the dashboard's address) and
PIER_TOKEN (a token from pier login, or pierd token on the server).

## Deploy

    pier deploy --project shop --create      # makes the project if it's new, then a preview
    pier deploy                              # the folder remembers its project in .pier/project.json
    pier deploy --prod                       # production

Each deploy prints its address. Pier builds what it finds: plain HTML, a Vite or
other framework site, a server app, or a Dockerfile. A server app listens on
$PORT, on 0.0.0.0. Build settings (root folder, commands, output folder) are on
the project's Settings tab. Output is plain when it isn't a terminal.

    pier deployments          # newest first
    pier logs --runtime --once
    pier logs --build --once
    pier logs --status errors --since 1h --once
    pier restart              # restart production without rebuilding
    pier rollback             # production back to the one before; --undo undoes it
    pier promote ID           # production to a ready deployment

When a server app fails to start, its last printed lines are added to the
end of its build log (tagged app), so pier logs --build --once shows why it
crashed even when nothing is running. While a live app is down, browsers see
an unavailable page that retries every 10 seconds and other callers get 502
or 503; those requests still show up in logs and error counts.

## Rename, move, delete

    pier rename journal           # this folder's project; or: pier rename blog journal
    pier rename journal --keep-address       # production stays at blog.example.com
    pier address                  # where production is
    pier address prep             # move it to prep.example.com; --reset undoes it
    pier delete journal --yes     # the project and everything it has, for good

A rename moves production and previews to the new name at once, and the old
addresses stop. Deployments made before it keep their own addresses. Data,
variables and logs stay, and nothing is rebuilt. The old name keeps working
for git remotes and linked folders until another project takes it.

## Variables

    pier env set API_KEY=sk_123 STRIPE_KEY=... [--env production|preview]
    pier env                  # names and where they reach
    pier env rm API_KEY

A deploy gets variables when it builds; redeploy after a change.

## Databases

Use SQLite for a small project: it's a file, so it takes no memory. Use Postgres when
many people write at once, or for pgvector or connections from outside Pier. A project
has one or the other.

    pier db create --sqlite   # or --postgres: "production" for production,
                              # "preview" for previews, both given as DATABASE_URL
    pier db add analytics --env production --var ANALYTICS_URL
    pier db link preview --env none          # what a database serves
    pier db                   # its databases and how they are
    pier db query "SELECT * FROM users LIMIT 10"
    pier db backup            # back up every database now; nightly ones are automatic
    pier db backups           # list them; pier db backups rm ID --yes deletes one

Apps read DATABASE_URL (or the variable you chose); it reaches the database only
from the project's own apps.

SQLite: the file is at DATABASE_PATH (/data/production/data.db), and DATABASE_URL is
file: and that path. Wait for other writes, as two versions overlap during a deploy.
Node: new Database(process.env.DATABASE_PATH, { timeout: 5000 })   # better-sqlite3
Python: sqlite3.connect(os.environ["DATABASE_PATH"], timeout=5)
Keep only the database in that folder; uploads belong in file storage.

    pier db pull              # save a copy as PROJECT.db on your computer

Postgres, from your computer:

    pier db tunnel --env .env.local          # localhost:5433, and its URL in .env.local
    pier db psql [--db NAME]
    pier db external [--db NAME]             # one URL for a service outside Pier, over TLS

Node: new pg.Pool({ connectionString: process.env.DATABASE_URL })
Python: psycopg.connect(os.environ["DATABASE_URL"])
Prisma, Drizzle and the rest read DATABASE_URL as they are.
Postgres 18 ships with pgvector; app roles can run CREATE EXTENSION IF NOT
EXISTS vector directly.

## File storage

Buckets live on the owner's Cloudflare R2, connected once in the dashboard's
Integrations. Then:

    pier storage add files                   # private; serves production and previews
    pier storage add media --public --env production
    pier storage                             # buckets, what they serve, their files
    pier storage env files                   # its variables, for a local .env

A deploy gets each bucket linked to it as <PREFIX>_BUCKET, _ENDPOINT,
_ACCESS_KEY_ID, _SECRET_ACCESS_KEY, _REGION and, if public, _PUBLIC_URL. The
first bucket's prefix is STORAGE; others take their name (MEDIA_...). The
STORAGE bucket also sets AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY,
AWS_ENDPOINT_URL_S3 and AWS_REGION, so S3 clients work with no setup. Its key
reaches that bucket and no other.

Node (@aws-sdk/client-s3):

    const s3 = new S3Client({
      region: process.env.STORAGE_REGION,
      endpoint: process.env.STORAGE_ENDPOINT,
      credentials: {
        accessKeyId: process.env.STORAGE_ACCESS_KEY_ID,
        secretAccessKey: process.env.STORAGE_SECRET_ACCESS_KEY,
      },
    })
    await s3.send(new PutObjectCommand({ Bucket: process.env.STORAGE_BUCKET, Key: "invoices/1.pdf", Body: data }))

Python (boto3):

    s3 = boto3.client("s3", endpoint_url=os.environ["STORAGE_ENDPOINT"], region_name="auto",
        aws_access_key_id=os.environ["STORAGE_ACCESS_KEY_ID"],
        aws_secret_access_key=os.environ["STORAGE_SECRET_ACCESS_KEY"])

A public bucket's file is at <PREFIX>_PUBLIC_URL + "/" + key, served by
Cloudflare. Private files go to the browser through presigned links your app
makes. From your computer:

    pier storage put ./logo.png media/brand/
    pier storage ls media/brand
    pier storage get files/invoices/1.pdf

## Analytics and events

The dashboard's Analytics tab counts visitors, pages, referrers, browsers,
errors and response times from every request, with nothing to install, and
lists each request in Logs. Apps add their own events, each with a name, an
optional number and properties to split by:

    await fetch(process.env.PIER_EVENTS_URL, {
      method: "POST",
      headers: { authorization: `Bearer ${process.env.PIER_EVENTS_TOKEN}` },
      body: JSON.stringify({ name: "order", value: 42.5, props: { plan: "pro" }, user: "u_123" }),
    })

From a page, post to the app's own address, no token needed:

    navigator.sendBeacon("/_pier/event", JSON.stringify({ name: "search" }))

A body is one event or a list of up to 50. Names are up to 64 letters,
digits and _ . : / -; up to 20 properties of text, numbers or true/false;
user (optional) ties server events to one person for funnels. Events are
kept 90 days.

## Traces, metrics and app logs

When the server's owner turns them on (Server in the dashboard), pierd runs
Tempo, Loki, Prometheus and Grafana together, and every deploy gets the
standard OpenTelemetry variables so any OpenTelemetry SDK sends with no
setup: OTEL_EXPORTER_OTLP_ENDPOINT, OTEL_EXPORTER_OTLP_HEADERS (the token),
OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf, OTEL_SERVICE_NAME (the project)
and OTEL_RESOURCE_ATTRIBUTES (the environment). For Node:

    // otel.js, run with: node --require ./otel.js server.js
    const { NodeSDK } = require("@opentelemetry/sdk-node")
    const { HttpInstrumentation } = require("@opentelemetry/instrumentation-http")
    new NodeSDK({ instrumentations: [new HttpInstrumentation()] }).start()

Pier starts a trace for every request to a server app and passes it on in
the traceparent header, so the app's spans join it. What an app prints is
kept as its logs; a JSON line with trace_id (or traceId, trace) is linked to
that trace, and level is read from level or severity. Everything is kept 14
days.

In Analytics, Traces draws a service map from spans, Metrics queries
Prometheus (PromQL), Dashboards builds PromQL/LogQL panels, and Grafana is
served at /grafana/ on the dashboard's address (signed in with your Pier
session, with data sources already wired per project).

## Alerts

Built-in alerts (failed deploys, failing health checks, database downtime,
failed backups and failed jobs, plus recovery) go to email, Slack, Discord
or a signed webhook set up under Alerts in the dashboard. With traces and
metrics on, a project's Analytics -> Alerts adds alert rules on any PromQL
or LogQL query (over or under a threshold for a chosen number of minutes,
on production, previews or both).

## Jobs

    pier jobs                 # scheduled jobs and their last runs
    pier jobs run NAME        # run one now and print its output

## Deleting

Deletes ask for the name in a terminal; outside one they need --yes:

    pier storage rm files --yes              # every file in it goes too
    pier db rm analytics --yes               # a last backup is kept
