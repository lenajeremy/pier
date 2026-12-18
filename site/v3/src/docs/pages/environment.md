---
title: Variables Pier sets
description: The environment variables your app finds without you setting them.
---

If you set one of these yourself, yours is used.

## Every server app

| Variable | What it is |
| --- | --- |
| `PORT` | The port to listen on. 8080, unless your image or your own `PORT` says otherwise. |
| `PIER_EVENTS_URL` | Where to send [events](/docs/analytics/#count-your-own-events) |
| `PIER_EVENTS_TOKEN` | The token to send with them |
| `CRON_SECRET` | What a [scheduled job](/docs/jobs/#check-that-a-call-came-from-pier) sends when it calls your app. Production only. |

## With a database

| Variable | What it is |
| --- | --- |
| `DATABASE_URL` | The database for this environment |
| `DATABASE_PATH` | The path of its file. [SQLite](/docs/sqlite/) only. |

A database you add with `--var` uses the name you gave it. With SQLite, `EVENTS_URL` also gives `EVENTS_PATH`.

## With file storage

Each bucket sets these. The first bucket's start with `STORAGE_`, and later ones with their own name.

| Variable | What it is |
| --- | --- |
| `STORAGE_BUCKET` | The bucket's name at Cloudflare |
| `STORAGE_ENDPOINT` | The address an S3 client uses |
| `STORAGE_ACCESS_KEY_ID` | The key |
| `STORAGE_SECRET_ACCESS_KEY` | The key's secret |
| `STORAGE_REGION` | Always `auto` |
| `STORAGE_PUBLIC_URL` | Where its files are, if it's public |

The `STORAGE_` bucket also sets `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_ENDPOINT_URL_S3` and `AWS_REGION`. Many S3 clients read those, so they work with no setup.

## With traces and metrics on

| Variable | What it is |
| --- | --- |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Where to send traces, metrics and logs |
| `OTEL_EXPORTER_OTLP_HEADERS` | The token to send with them |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | Always `http/protobuf` |
| `OTEL_SERVICE_NAME` | The project's name |
| `OTEL_RESOURCE_ATTRIBUTES` | The environment |

[OpenTelemetry](/docs/traces/) reads these by itself.

## Ones you can set

| Variable | What it does |
| --- | --- |
| `PIER_HEALTH_PATH` | The path for [health checks](/docs/deploy/#health-checks). The **Health check path** in **Settings** does the same. |

## Names you can't use

Some names change how builds run, so Pier won't take them: `PATH`, `HOME`, `PWD`, `CI`, `NODE_OPTIONS`, `NO_COLOR`, the proxy settings such as `HTTP_PROXY`, and anything that starts with `DOCKER_`, `LD_`, `COREPACK_` or `npm_config_`.
