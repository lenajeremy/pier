# Pier

Pier is a self-hosted deploy platform for one Linux server that you own. Push from GitHub, deploy a folder from the CLI, or run `git push`—Pier builds your app in Docker, gives every branch and commit its own HTTPS address, and lets you promote or roll back without rebuilding.

No Kubernetes cluster, no separate reverse proxy to configure, and no per-seat billing. Everything runs from one Go binary (`pierd`) with embedded Caddy, SQLite, and Docker.

## Quickstart

### Requirements

- **Server:** Any Linux VPS (`amd64` or `arm64`) with `systemd`, `git`, and Docker Engine + Buildx. On Debian/Ubuntu, the installer offers to install Docker for you.
  - 1 GB RAM + swap works for static sites and small Go/Node apps.
  - 2 GB RAM and 20 GB+ disk is comfortable for Next.js builds and Postgres.
  - 4 GB RAM is recommended if you turn on the optional Traces, Metrics, and Loki stack.
- **Your computer:** macOS (Apple Silicon or Intel) or Linux for the `pier` CLI.
- **Domain:** Recommended for `app.example.com` addresses and wildcard HTTPS (you can also start on your server's IP and add a domain later in Settings).

> **Note on macOS:** The `pier` CLI runs natively on macOS, and contributors can run `pierd` locally with Docker/OrbStack during development (`make pier-dev`). Production server hosting currently targets Linux with `systemd`.

### 1. Install Pier on your Linux server

SSH into your server and run:

```sh
curl -fsSL https://raw.githubusercontent.com/lenajeremy/pier/main/pier/install/get.sh | sudo sh
```

The installer detects your CPU architecture, verifies the release checksum, creates the `pier` service user, enables `pierd.service` and `pierd-upgrade.path`, and runs `pierd init`.

During `pierd init`, Pier checks Docker, ports 80/443/53, disk space, and swap (offering to add 4 GB of swap if none exists), creates the owner account, and asks for your dashboard address (e.g. `pier.example.com`) and base domain (e.g. `example.com`).

### 2. Point DNS at your server

Add these records at your DNS provider (replacing `203.0.113.10` with your server's public IP and `example.com` with your base domain):

| Type | Host | Value | Purpose |
| --- | --- | --- | --- |
| `A` | `pier` | `203.0.113.10` | Dashboard and API address |
| `A` | `*` | `203.0.113.10` | Every project, branch, and deployment URL |
| `NS` | `_acme-challenge` | `pier.example.com` | Lets Pier issue one wildcard `*.example.com` HTTPS certificate |

- **Cloudflare:** Keep these records DNS-only (grey cloud) while Pier manages certificates directly.
- **Namecheap / apex `NS` restrictions:** If your registrar does not allow an `NS` record at the apex, either use a subdomain as your base domain (for example `apps.example.com` with `NS _acme-challenge.apps`) or skip the `NS` record—Pier falls back to automatic per-host HTTPS over ports 80 and 443.
- **Ubuntu `systemd-resolved`:** You do not need to disable `systemd-resolved`; when `:53` is busy locally, `pierd` automatically binds `<public-ip>:53`.

### 3. Open firewall ports

If your VPS provider or `ufw` runs a firewall, allow inbound traffic on:

| Port | Protocol | Required | Used for |
| --- | --- | --- | --- |
| `80, 443` | TCP | Yes | Websites, dashboard, and Let's Encrypt HTTP-01 |
| `53` | UDP & TCP | Wildcard HTTPS | Built-in ACME DNS-01 responder for `*.domain` certificates |
| `5432` | TCP | Optional | External TLS Postgres URLs (`pier db external`) |
| `2222` | TCP | Optional | Direct `git push` deploys over SSH |

### 4. Install the CLI and sign in

On your laptop (macOS or Linux):

```sh
curl -fsSL https://raw.githubusercontent.com/lenajeremy/pier/main/pier/install/cli.sh | sh
pier login pier.example.com
```

`pier login` displays a code and opens your dashboard so you can approve your computer.

### 5. Deploy your first app

In any project folder (HTML, Vite, Astro, SvelteKit, Next.js, Node, Go, Python, Rust, Ruby, PHP, Deno, or a `Dockerfile`):

```sh
pier deploy --project my-site --create   # creates the project and deploys a preview
pier deploy --prod                       # deploys to production
```

Every deployment gets three predictable HTTPS URLs:

```text
my-site.example.com                 production (follows promotions and rollbacks)
feat-nav--my-site.example.com       latest deployment of a branch (or pr-42--my-site)
my-site-c19e77.example.com          one immutable deployment, forever
```

To deploy automatically on pushes and pull requests instead, open **Integrations** in the dashboard and create a GitHub App in one click.

## What's included

- **Automatic builds & previews:** Builds static sites (plain HTML, Vite, Astro, SvelteKit, Eleventy, Next.js static export), server apps via Railpack (Next.js SSR, Express/Node, Go, Python, Rust, Ruby, PHP, Deno, Elixir, Gleam, Java), and custom `Dockerfile`s. Supports monorepos with selective push builds, PR preview comments, and fork approval.
- **Instant promotions & rollbacks:** Deployments remain immutable on disk; switching production updates embedded Caddy with zero rebuilds. Idle server previews sleep after 30 minutes (`-sleep-after`) and wake automatically on first visit; production never sleeps.
- **Interactive terminal cockpit & scriptable CLI:** Run `pier` for a split-pane terminal UI (`d`/`D` deploy, `p` promote, `r` rollback, `l` live logs, `b` board, `J` jobs, `/` filter, mouse support). Every command switches to plain text automatically in pipes and CI (`PIER_SERVER` + `PIER_TOKEN`).
- **Encrypted variables & shared secrets:** AES-GCM encrypted variables scoped to Production, Preview, or Both, with bulk `.env` import, multiline secrets, and Shared variables across projects.
- **SQLite for small projects (`pier db create --sqlite`):** A file per database, mounted into the project's own containers (`DATABASE_PATH`, `DATABASE_URL`), with no server and no memory of its own. Same nightly backups, restores and dashboard Data/SQL browser, plus `pier db query` and `pier db pull`.
- **Per-project Postgres 18 (`pier db create --postgres`):** Isolated container per project with `pgvector` included, separate `production` and `preview` databases (`DATABASE_URL`), memory tuning (128 MB–4 GB), nightly zstd `pg_dump` backups at 03:00, atomic restores, dashboard Data/SQL browser, `pier db tunnel --env .env.local`, `pier db psql`, and revocable TLS external URLs (`db.<base>:5432`).
- **Cloudflare R2 file storage (`pier storage`):** Connect your R2 account once, then create private or public buckets per project with scoped credentials, auto-injected `STORAGE_*` and `AWS_*` env vars, custom domain serving (`files-<project>-<name>.<base>`), dashboard file browser, and `pier storage put/ls/get`.
- **Zero-config analytics & OpenTelemetry observability:** Privacy-preserving request analytics (daily-salted visitor hash, no IPs stored) and custom events (`PIER_EVENTS_URL` / `/_pier/event`) built in. Turn on the optional one-click observability stack on the **Server** page for Grafana Tempo, Loki, Prometheus, and Grafana SSO (`/grafana/`) with auto-injected `OTEL_*` variables, trace waterfalls, service maps, unified app + request logs, and PromQL/LogQL dashboards.
- **Operations & teams:** Scheduled cron jobs (`pier jobs`), health checks, email/Slack/Discord/webhook alerts (with rules on any metric once observability is on), Owner/Member/Viewer roles with 7-day invite links, resource monitoring & Buildx cache pruning, and in-place self-upgrades (`pier upgrade` and `pier upgrade --server`).

## Built for coding agents

Run `pier docs` to print a concise, offline playbook embedded directly in the CLI—covering deploys, env vars, SQLite, Postgres, R2 storage, analytics events, OpenTelemetry, jobs, and copy-paste Node/Python snippets. Every command supports headless execution (`--create`, `--once`, `--yes`, and `PIER_SERVER`/`PIER_TOKEN`).

See [pier/cmd/pier/guide.md](pier/cmd/pier/guide.md) to read the agent guide directly.

## Documentation

- **Full documentation site:** Built in [`site/v3`](site/v3) and served at `/docs/` on the Pier website: setting up the server, deploying, databases, storage and jobs, watching your apps, looking after the server, and a reference. Each page is a Markdown file in [`site/v3/src/docs/pages`](site/v3/src/docs/pages).
- **Operator & architecture reference:** [pier/README.md](pier/README.md)
- **CLI & coding-agent reference:** [pier/cmd/pier/guide.md](pier/cmd/pier/guide.md)
- **Releases & changelog:** [GitHub Releases](https://github.com/lenajeremy/pier/releases)

### Common operations

```sh
pier version                              # compare local CLI and server versions
pier upgrade                              # update the pier CLI locally
pier upgrade --server                     # update pierd on your server (owner only)
sudo /usr/local/bin/pierd reset-password  # reset a forgotten password over SSH
sudo journalctl -u pierd -f               # follow pierd daemon logs on your server
```

## Repository layout

```text
pier/    The product: pierd (daemon), pier (CLI), and embedded React dashboard (pier/web)
site/    The website and its /docs/ pages (site/v3), and the Go server that serves them (site/server)
```

## Developing from source

You need Go, Node.js, `git`, and Docker with Buildx (Docker Desktop or OrbStack works on macOS). Run `make help` for every target:

```sh
make pier-web-deps   # first time: install dashboard dependencies
make pier-dev        # build dashboard + pierd/pier and run locally on :8088 / :7777
make pier-test       # go vet, Go unit tests, and dashboard typecheck
make pier-e2e        # end-to-end tests against real Docker builds and Caddy
make site-deps       # first time: install website dependencies
make site-run        # build and serve the website and /docs/ on http://localhost:8080
make test            # run all product and website tests
```

See [pier/README.md](pier/README.md) and [site/README.md](site/README.md) for development details.

## Licence

Pier is open source under the [MIT licence](LICENSE). The fonts it ships with, Schibsted Grotesk and Red Hat Mono, are under the SIL Open Font License, which is next to them in [`pier/internal/router/pages`](pier/internal/router/pages).
