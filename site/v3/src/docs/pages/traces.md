---
title: Traces and metrics
description: See where a slow request spent its time, down to the database query.
---

A **trace** is the story of one request. It shows each thing your app did to answer it, and how long each took. **Metrics** are numbers over time, such as requests a minute.

They're off until the owner turns them on, because they use up to 1.6 GB of the server's memory.

## Turn them on

Open **Server**, find **Traces, metrics and app logs** and press **Turn on**. It's one switch for every project.

Pier starts a trace for every request to a server app from then on. You can already see how long each request took, and whether it waited on Pier or on your app.

## See inside your app

To see what happens inside a request, add OpenTelemetry to your app. It's the common standard for this, and it finds most databases and web frameworks by itself.

1. **Add it**

   :::tabs
   ```sh title="Node"
   npm install @opentelemetry/auto-instrumentations-node
   ```

   ```sh title="Python"
   pip install opentelemetry-distro opentelemetry-exporter-otlp
   opentelemetry-bootstrap -a install
   ```

   ```go title="Go"
   // the exporter reads the variables Pier sets
   exp, _ := otlptracehttp.New(ctx)
   otel.SetTracerProvider(trace.NewTracerProvider(trace.WithBatcher(exp)))
   otel.SetTextMapPropagator(propagation.TraceContext{})
   http.ListenAndServe(addr, otelhttp.NewHandler(mux, "server"))
   ```
   :::

2. **Start your app with it**

   For Node and Python, set this as the **Start command** in the project's **Settings**:

   :::tabs
   ```sh title="Node"
   node --require @opentelemetry/auto-instrumentations-node/register server.js
   ```

   ```sh title="Python"
   opentelemetry-instrument python main.py
   ```
   :::

3. **Deploy**

   There's no address or key to set. Pier gives every deploy the [standard variables](/docs/environment/), and OpenTelemetry reads them.

In Python, add what those commands install to your `requirements.txt` too, so the build has it.

## Read a trace

Open **Analytics**, then **Traces**. Above the chart, the service map shows how your app's services, databases and external calls connect; clicking a box filters the traces to it. Below it, each dot is a request, and higher means slower. Click one.

The bars show what happened and when. A long bar is where the time went. Many short bars in a row, all the same, usually mean the app asks the database once per item when it could ask once.

Click a bar for its details, such as the SQL that ran, and for what the app printed during it.

## Draw your own charts

- **Metrics** builds a chart from any number your app sends.
- **Dashboards** keeps charts together on one page, with deploys marked.
- **Grafana** comes with it, at `/grafana/` on your dashboard's address. You're signed in already.

To be told when a number goes wrong, add an [alert rule](/docs/alerts/#alert-on-a-number).

## What it uses

Pier runs Tempo, Loki, Prometheus and Grafana for you. Everything they collect is kept for 14 days on your server. Turning it off stops them and keeps what's there.
