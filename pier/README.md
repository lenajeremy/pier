# pier

The product: `pierd`, the daemon that runs on your Linux server, and `pier`, the CLI for macOS and Linux. Deploy from a connected GitHub repository, upload a folder with `pier deploy`, or push over SSH with `git push`.

For a quick five-minute walkthrough, see the [root README](../README.md). For the concise CLI and coding-agent reference printed by `pier docs`, see [cmd/pier/guide.md](cmd/pier/guide.md).

## Install

On your Linux server (`amd64` or `arm64`, with `systemd`, `git`, and Docker Engine + Buildx):

```sh
curl -fsSL https://raw.githubusercontent.com/lenajeremy/pier/main/pier/install/get.sh | sudo sh
```

On your computer (macOS or Linux):

```sh
curl -fsSL https://raw.githubusercontent.com/lenajeremy/pier/main/pier/install/cli.sh | sh
pier login pier.example.com
```

The server installer detects your architecture, checks `SHA256SUMS`, creates the `pier` service user, enables `pierd.service` and `pierd-upgrade.path`, and runs `pierd init` to check Docker, ports 80/443/53, disk space, and swap, create the owner account, and verify DNS records.

## Core workflow

1. `pierd init` checks the machine, creates the owner's account, configures Pier's dashboard address and base domain, and checks the DNS records (`A pier`, `A *`, and `NS _acme-challenge`). `pierd reset-password` is the way back in; Pier sends no password-reset email.
2. `pierd` runs embedded Caddy to serve the dashboard and every project over HTTPS—using one wildcard certificate when `_acme-challenge` is delegated over port 53, per-host HTTP-01 certificates otherwise, or a short-lived IP certificate when started without a domain.
3. Deploy from GitHub (one-click GitHub App in **Integrations**), upload a local folder with `pier deploy` (stored in `.pier/project.json`), or push over SSH (`git push pier main` on port 2222 after `pierd keys add`).
4. Every build is immutable. Promoting a preview or rolling production back points Caddy at an existing deployment without rebuilding.
5. `pier login ADDRESS` prints a code and opens the dashboard to approve the computer; its token appears under **Members**.

## Interactive CLI

Run `pier` in a terminal to open the cockpit: every project on the left, and the chosen one on the right with its addresses and deployments. It opens on the project the folder is linked to, and refreshes on its own, every few seconds while something builds. Tab moves between the panes, ↑ and ↓ move within one, and Enter opens a deployment. What can be done is listed as rows to run with Enter or a click: deploying the folder and rolling production back on the project, promoting, rolling back, opening, copying the address, logs, restarting and building again on a deployment. Each row shows its single key too: `d` deploys the folder as a preview and `D` to production, `p` promotes the selected deployment, `r` rolls production back, `l` opens logs, `b` shows the board, `J` shows the project's scheduled jobs, `/` finds a project or deployment, and `?` lists every key. The jobs screen lists each job's schedule in words, how its last run went and when it runs next; a job shows what it runs and its runs, newest first, with Run now (`n`) for members and the owner. A run's output opens like a log, followed live while it runs and ending with how it went. Jobs are added and changed in the dashboard's Jobs tab, which the screen offers to open. A click selects a row, and a second click or a double click runs it; the wheel scrolls lists. The mouse is off on the logs so their lines can be selected and copied. `pier deploy`, `pier board` and `pier deployments` open the same screens. Below 90 columns the projects pane hides and Tab picks a project instead. Piped output and `--plain` stay plain text for scripts, and `NO_COLOR=1` shows the screens without colour.

## Versions & upgrading

`pier version` shows the CLI's release and, when you're signed in, the release of the `pierd` it talks to, and says when a newer release is out. When one is behind, it prints the command that updates it. `pier --version` prints only the CLI's, without asking the server. On the server, `pierd version` prints its release, and the dashboard shows it in the account menu and on the Server page. A build from source reports the commit it came from, like `dev-3f9a2c1`.

- `pier upgrade` replaces the CLI with the latest release: it downloads the bundle for your computer from GitHub, checks it against the `SHA256SUMS` inside, makes sure it runs, and puts it in place of the running `pier`. If `pier` is in a folder you can't write to, it says so and prints the `sudo` command.
- `pier upgrade --server` asks `pierd` to update itself to the latest release, and follows it until the new `pierd` answers. Only the owner can. The owner can also press **Update to v…** on the dashboard's **Server** page, which shows when a new release is out (`pierd` asks GitHub every few hours).
- `pierd` runs as the `pier` user and can't replace its own binary, so the update itself is done by a small root helper the installer sets up (`pierd-upgrade.path` and `pierd-upgrade.service`). On a server installed before self-upgrades shipped, run the installer once more to turn it on; until then, the Server page and `pier upgrade --server` say so, with the command.

## Builds & HTTP applications

The default `pierd serve -builder railpack-preview` uses Railpack and Docker Buildx to build projects from Git, GitHub, and the CLI. Docker pulls the pinned Railpack frontend on first use. Static sites (plain HTML, Vite, Astro, SvelteKit, Eleventy, Create React App, Next.js static exports) export their static files directly to embedded Caddy. Node, Next.js SSR, Go, Python, Rust, Ruby, PHP, Deno, Elixir, Gleam, and Java applications build into isolated containers; use `railpack.json` or the project's **Settings → Build** tab for provider-specific or custom build overrides. Use `-builder docker` or `PIER_BUILDER=docker` to return new previews to the legacy Docker builder.

Server applications should listen on `0.0.0.0` and `PORT` (for example `process.env.PORT`). Pier also detects a `Dockerfile` in the selected project root and builds it directly, reading the HTTP port from the project's `PORT` variable, the image's `PORT`, or a single TCP `EXPOSE` (default `8080`). A Compose repository can deploy an individual HTTP service by selecting a root directory with its own `Dockerfile`.

Use `pier deploy` for a preview or `pier deploy --prod` for production. Pier publishes one loopback port per container and forwards requests through Caddy. The startup probe accepts an HTTP response below 500 at `/` so an API can return 404 at its root. Set `PIER_HEALTH_PATH` (or **Healthcheck path** in Settings) to require a 2xx or 3xx response from a dedicated endpoint such as `/healthz`. Pier also waits for any image-defined Docker `HEALTHCHECK`. A failed startup leaves the previous deployment serving, and the build log ends with what the app printed.

Each retained server deployment runs its own container, including older versions with immutable URLs. Promotion and rollback point production at that deployment with the environment it received when it was built and started. Deploy with `--prod` to use production variables. Docker restarts crashed containers on exit, and live health checks restart unhealthy production containers automatically. Treat container files as ephemeral across deployments. View process `stdout`/`stderr` in the deployment's **Runtime logs** panel or with `pier logs <project> --runtime` (`--once` for a snapshot).

While an app is down, browsers get a page that says so and tries again every 10 seconds, and everything else gets a 502 or 503 with one line of text. Those requests are in **Logs** and count towards the error rate.

## Deploy from GitHub

1. Sign in to the dashboard and open **Integrations**. Confirm the public HTTPS webhook URL ending in `/github/events`, then choose **Create GitHub App**.
2. Name the App on GitHub and install it on the repositories you want Pier to build. In **New project**, select **Import**, choose the production branch and any build overrides, then deploy.
3. Push to the production branch to update production. Other branches get previews. Pull requests also get a `pr-N--` address and a comment with the built deployment's URL. Approve fork commits in **Integrations** after reviewing their code and the preview variables they will receive.

GitHub needs to reach the webhook. An HTTPS tunnel to that route works for local testing. Pier retains the source archive for redeploy. Source archives containing symlinks are rejected.

Every deployment gets three kinds of address:

```text
blog.pier.example.com                 production
feat-search--blog.pier.example.com    the latest deployment of a branch
blog-c19e77.pier.example.com          one deployment, forever
```

A failed build changes nothing: the address keeps serving what it served.

A server app's container keeps running only while it actively serves production. As soon as a new deployment replaces it (or production moves on a rollback or promote), the old container is killed immediately (ending its process and any open sessions/WebSockets) while its Docker image stays on disk so a rollback or a visit can start it again without rebuilding. A preview's container sleeps after 30 minutes without a visit. The next visit to any stopped deployment's address starts it again: that visit waits as long as the app takes to boot, up to a minute. Change the idle time with `PIER_SLEEP_AFTER=2h` (or `pierd serve -sleep-after 2h`), or keep previews awake with `0`.

## Monorepos

One GitHub repository can deploy several projects: import it once per app, and choose each one's root directory (Pier lists the repo's folders and suggests the apps it finds). Every project has its own address, variables, domains and logs. A push builds only the projects it changes: a project builds when the push touches its root directory, a workspace package it depends on, or a repo-wide file such as a lockfile. Turn on **Build on every push** in a project's Build settings to build it regardless.

## Production's address & custom domains

A project's production address under the base domain is its name, `blog.pier.example.com`. To use another name, open **Domains** and choose **Change**. The old address stops working at once; previews and each deployment's own address keep the project's name.

To attach a custom domain, open a project's **Domains** tab and enter the hostname. Copy the records shown into your DNS provider. For a registrable apex, Pier also checks the `www` CNAME and redirects that hostname to the apex. The page shows the current DNS answers and rechecks pending domains every ten seconds.

Once DNS matches, the hostname follows the project's production deployment, including promotions and rollbacks. With HTTPS enabled, the dashboard checks the certificate served by the local site listener before showing **Live, with HTTPS**.

## Operating Pier

- **Variables & Shared variables:** Per-project variables are AES-GCM encrypted and scoped to Production, Preview, or Both, with bulk `.env` / raw import and multiline secret support. In **Shared variables**, add an encrypted value and link the projects that need it; a project's own variable overrides the shared one in that scope. Redeploy to apply a change.
- **Activity:** Shows server events and build history, filterable by project.
- **Server:** Samples CPU, memory and disk every minute (7 days retained), shows service status and disk usage, and cleans up Docker Buildx / package caches, inactive previews (replaced previews immediately; failed or unaliased previews after a day), or old production deployments (keeping live production and the latest 3 per project).
- **Alerts:** Sends notifications via email, Slack, Discord, or signed webhooks when a deploy, health check, database, nightly backup or scheduled job fails, and again when it recovers. With traces and metrics on, a project's **Analytics → Alerts** adds rules on its own numbers, such as response time or server errors.
- **Settings:** Saves the dashboard hostname and project base domain, checks DNS, and changes your password. Restart `pierd` to apply saved addresses. Explicit `-address` and `-domain` flags take precedence. Changing the password signs you out on every browser and linked computer.
- **Members:** Lists everyone who can sign in. The owner invites people with a link that works once for 7 days (emailed when SMTP is configured in Alerts), as a **Member** (deploys and changes every project) or a **Viewer** (read-only; variable values and database rows are hidden), and can change a role or remove someone at any time—applying immediately across every browser and CLI. `pierd reset-password -email ada@example.com` resets someone else's password on the server and signs them out.

### Terminal logs

In a terminal, `pier logs` opens a live tail for the linked project. Request logs start with recent traffic from the last 24 hours. Runtime logs show the production container (or the latest ready server). Build logs open the latest deployment and end after its last line.

Use **Space** to pause and resume (missed lines are counted while paused), **↑/↓** or **Page Up/Page Down** to scroll, **End** to jump back to live, and **Esc** to close. Set `NO_COLOR=1` for monochrome. Pipes receive one plain snapshot by default; use `--follow` to stream or `--once` for a terminal snapshot.

```sh
pier logs docs --since 1h --status 404 --path /guide
pier logs docs --runtime
pier logs docs --build --deployment abc123
pier logs docs --follow | tee requests.log
```

## Databases

A project has SQLite or Postgres, picked in the dashboard's **Database** tab or with `pier db create --sqlite` / `--postgres`. Both hold any number of databases linked to environments, with the same backups, **Data** and **Query**. An empty Postgres server takes about 45 MB of disk and 45 MB of memory; SQLite takes 8 KB and no memory.

### SQLite

Each database is a file, `sqlite/<project>/<name>/data.db` in the data folder, mounted into the containers it's linked to at `/data/<name>`. Apps get its path as `DATABASE_PATH` and the same as a URL in `DATABASE_URL`. It uses WAL mode, so reading doesn't wait for writing. `pierd` never opens an app's file in its own process: each read, query, backup and restore runs in a short-lived `pierd sqlite-worker` that can't open any other file. Backups are compressed copies taken while the app runs, and a restore replaces the data in place. `pier db query` runs SQL and `pier db pull` saves a copy on your computer. Memory limits, tunnels and external URLs are Postgres's alone, and Pier doesn't convert one into the other.

### Postgres

Give a project its own Postgres server from the dashboard's **Database** tab or with `pier db create --postgres`. Pier runs Postgres 18 with `pgvector` (`pgvector/pgvector:pg18`) in a container with its data on a Docker volume, on a network only that project's apps and jobs join. Database owners can enable `pgvector` directly with `CREATE EXTENSION vector` (existing `postgres:18-alpine` servers upgrade in place automatically). The server holds any number of databases, each linked to the environments it serves (production, previews, both or neither) and injected as `DATABASE_URL` unless you choose another name. A new server starts with `production` for production and `preview` for previews, so a preview's migrations never touch production's data; link previews to `production` if you want them to share it. Add more with `pier db add NAME --env production --var ANALYTICS_URL`. A variable of the same name that you set yourself wins. Deployments pick up changes when they next start.

A server is sized from its memory limit (256 MB default; 128 MB to 4 GB): a quarter for Postgres's cache, modest background workers, JIT off, compressed WAL capped at 256 MB, and lz4 for large values. An idle server uses about 15–30 MB RAM and 40 MB disk. Backups are a zstd-compressed `pg_dump` of each database, run nightly at 03:00 server time, manually (`pier db backup`), before a restore, and before a delete; the last 7 nightly and 10 manual backups are kept in `backups/`. Restores load into a fresh database and swap it in atomically, so a failed restore changes nothing. Deleting a project keeps its final backups for 30 days.

The **Database** tab's **Data** view browses tables (sorted, filtered with a `WHERE` clause, and paged in a read-only transaction), and **Query** runs SQL as the database owner. From your computer, `pier db tunnel` reaches a database on `localhost:5433` (`--env .env.local` writes `DATABASE_URL` there), and `pier db psql` opens `psql` through a tunnel. Viewers see server state only, not data or passwords.

A database can have one external URL (`pier db external` or the database's panel): a dedicated role reachable at `db.<base-domain>:5432` over TLS so services outside Pier can connect. `pierd` routes connections to the right project's server by username and never sees the password. Revoking it closes active connections. Ensure TCP port 5432 is open on your firewall (`-postgres` / `PIER_POSTGRES` changes the port, and an empty value disables external URLs).

## File storage

Pier gives projects buckets on your own Cloudflare R2. Connect it once:

1. In Cloudflare, open **Storage & databases → R2 Object Storage** once so R2 is enabled for the account.
2. Go to **Manage account → Account API tokens → Create token → Start from scratch**. Grant **Workers R2 Storage: Edit** and **Account API Tokens: Edit** on the account. If your base domain is on Cloudflare in the same account, add a second policy for **All domains** with **Zone: Read** and **DNS: Edit** so public buckets serve from your domain. Create the token and copy it.
3. Copy your **Account ID** from the R2 overview page (`dash.cloudflare.com/<account ID>/…`).
4. In Pier, open **Integrations → Cloudflare R2**, paste both, and press **Connect**. Pier verifies the token before sealing it encrypted.

Then add buckets from a project's **Storage** tab or with `pier storage add NAME` (`--public`, `--env`, `--prefix`). Each bucket gets a scoped key reaching that bucket alone. A deployment receives `<PREFIX>_BUCKET`, `_ENDPOINT`, `_ACCESS_KEY_ID`, `_SECRET_ACCESS_KEY`, `_REGION` and (if public) `_PUBLIC_URL`; the first bucket uses prefix `STORAGE` and also sets `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_ENDPOINT_URL_S3`, and `AWS_REGION` so S3 SDKs work out of the box. Public buckets serve at `files-<project>-<name>.<base-domain>` when the base domain is on Cloudflare, and on `r2.dev` otherwise. The **Files** browser explores folders, uploads, previews images/video/audio/PDFs via signed links, and deletes files/folders. Deleting a bucket or project empties and deletes the bucket.

## Analytics & Observability

A project's **Analytics** tab reads requests Pier already logs: visitors, page views, error rate, p95 response time, requests and errors over time, production deploy markers, top pages, referrers, countries (when Cloudflare is in front), browsers and devices, slowest routes, and bots separately. **Logs** lists every request with a field filter browser. Visitors are counted using a daily-salted hash; raw IP addresses are never stored.

Apps can send custom events shown under **Events** with property breakdowns and funnels. Every deploy gets `PIER_EVENTS_URL` and `PIER_EVENTS_TOKEN` for server events, and browsers can post to `/_pier/event` on the app's own origin without a token. Events are kept 90 days (up to 6,000/minute per project).

### Traces, metrics and app logs

The owner can enable full OpenTelemetry observability on the **Server** page. `pierd` then runs Grafana Tempo, Loki, Prometheus, and Grafana as pinned containers on an internal loopback-only network (capped at 1.6 GB RAM, 14-day retention). Grafana is served at `/grafana/` on the dashboard address with Pier SSO auth proxy headers and pre-provisioned per-project data sources.

Every deploy receives standard `OTEL_*` variables pointing at `pierd`'s `/otlp/v1/{traces,metrics,logs}` with a project/environment token; `pierd` enforces project tenancy on every signal. Caddy initiates a trace on every request (`traceparent`), and `pierd` streams container stdout/stderr into Loki alongside request logs. Analytics gains **Traces** (scatter plot, span waterfalls, and auto-generated service map), **Metrics** (query builder + project-scoped PromQL), **Dashboards** (PromQL/LogQL time series, bars, heatmaps, histograms, states, tables, logs), and unified **Logs** backed by Loki. Turning them off stops the containers while preserving their data.

## For coding agents

`pier docs` prints a concise guide offline with no network required: deploying (`pier deploy --project NAME --create`), variables (`pier env set`), renaming and deleting projects (`pier rename`, `pier delete`), SQLite and Postgres (`pier db`), R2 buckets (`pier storage`), injected env vars, and copy-paste Node/Python examples. Source: [cmd/pier/guide.md](cmd/pier/guide.md). Every command works without a TTY (plain output automatically, `--yes` for deletes, `PIER_SERVER` and `PIER_TOKEN` for auth).

## Building releases & manual installation

To install or upgrade a VPS directly from a local checkout (auto-detecting `amd64` vs `arm64`):

```sh
./pier/scripts/vps-install.sh root@YOUR_VPS_IP
# or: make pier-vps HOST=ubuntu@YOUR_VPS_IP
```

To build a release tarball manually from the repository root, run `make pier-web-deps` once, then `make pier-release ARCH=amd64` (or `ARCH=arm64`). Copy the archive from `pier/bin/releases` to the Linux server:

```sh
tar -xzf pier-linux-arm64.tar.gz
cd pier-linux-arm64
./install.sh --check
sudo ./install.sh
sudo /usr/local/bin/pierd init
```

Custom server flags can be set via `sudo systemctl edit pierd` (for example `Environment=PIER_SLEEP_AFTER=2h`). All server data lives under `/var/lib/pier`:

```text
pier.db                  SQLite database (projects, users, encrypted variables, sessions)
repos/<project>.git      bare git repositories
deployments/<id>/        immutable build outputs
logs/<id>.log            deployment build logs
authorized_keys          SSH keys allowed to push (pierd keys add)
api.token                API token (pierd token)
ssh_host_ed25519_key     SSH host key
pierd.sock               local socket for git post-receive hooks
caddy/                   TLS certificates and Caddy storage
sqlite/<project>/<name>/ SQLite databases (data.db), mounted into their apps
backups/<project>/       zstd pg_dump and gzipped SQLite backups (deleted/ retains final backups 30 days)
```

## Layout

```text
cmd/pierd          the daemon: SSH, API, dashboard, builds, routing, init
cmd/pier           the CLI and interactive terminal cockpit
web                the dashboard (React + Vite), embedded into internal/web
internal/names     addresses and deployment IDs
internal/store     SQLite persistence
internal/build     framework detection, Railpack, and Docker builds
internal/deploy    deployments, rollbacks, and cleanup
internal/router    embedded Caddy configuration and fallbacks
internal/database  per-project SQLite and Postgres, backups, and SQL browser
internal/storage   Cloudflare R2 integration and file browser
internal/telemetry Tempo, Loki, Prometheus, Grafana, and OTLP ingest
internal/jobs      cron-scheduled project jobs
internal/alerts    email, Slack, Discord, and signed webhook notifications
internal/rules     alert rules on a project's own metrics
internal/gitssh    SSH git server
internal/hook      git post-receive hook
internal/board     live server board
internal/api       HTTP API and local hook socket
internal/auth      passwords, sessions, RBAC, and sign-in lockouts
internal/bundle    safe folder packing/unpacking for pier deploy
internal/dnscheck  DNS record verification during init and custom domains
internal/web       serves the embedded dashboard
scripts/e2e.sh     end-to-end verification suite
```

## Developing

You need Go, Node.js, `git`, and Docker with Buildx (OrbStack or Docker Desktop works on macOS).

```sh
make pier-web-deps                 # first time only
make pier-dev                      # pierd with embedded Caddy, data in pier/.data
./pier/bin/pierd init -data pier/.data -address pier.localhost -base-domain pier.localhost
./pier/bin/pierd keys add -data pier/.data ~/.ssh/id_ed25519.pub
./pier/bin/pier login --token "$(./pier/bin/pierd token -data pier/.data)"
```

Then, in any project:

```sh
git remote add pier ssh://git@localhost:2222/blog
git push pier main
open http://blog.pier.localhost:8088
```

Existing installations running a standalone Caddy can keep using it with `pierd serve -caddy-admin http://127.0.0.1:2019` (`PIER_CADDY_ADMIN`). The local dashboard runs at `http://pier.localhost:8088` (or `http://127.0.0.1:7777`). `make pier-web-dev` serves the dashboard with live reload on `:5175`. `make pier-e2e` runs the full suite with throwaway data and ports.
