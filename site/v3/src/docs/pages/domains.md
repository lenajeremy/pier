---
title: Domains and HTTPS
description: Point a domain at Pier once and every project gets an address. Then give a project a domain of its own.
---

There are two things to set up. The **base domain** is done once, for the whole server. A **custom domain** is optional, for one project.

## The base domain

Every project's address goes under the base domain. With `example.com`, the project `shop` is at `shop.example.com`.

Add these records where you manage the domain's DNS. `pierd init` shows them with your own values.

| Type | Host | Value | What it's for |
| --- | --- | --- | --- |
| A | `pier` | Your server's IP | The dashboard |
| A | `*` | Your server's IP | Every project, now and later |
| NS | `_acme-challenge` | `pier.example.com` | One HTTPS certificate that covers every project |

The `*` record doesn't affect addresses you already use. `www`, your mail and the bare `example.com` keep the records they have.

> If your DNS is on Cloudflare, set the two A records to **DNS only** while you set Pier up.

### Use a subdomain instead

If you'd rather keep apps away from your main domain, use something like `apps.example.com` as the base domain. Projects are then at `shop.apps.example.com`, and the records become `*.apps` and `_acme-challenge.apps`.

This also helps if your DNS provider won't accept an NS record on the main domain.

### Without the NS record

Pier works without it, but each address then needs a certificate of its own. Let's Encrypt limits how many a domain can have in a week, and a busy project makes many previews. Add the record if you can.

## A project's own domain

To put a project at `shop.com`, for example:

1. **Add the domain**

   Open the project's **Domains** tab, type the domain and add it.

2. **Copy the records to your DNS**

   Pier shows what to add, and what the DNS says now. For a bare domain such as `shop.com`, it's an A record to your server, and a `www` record that sends visitors to the bare domain.

3. **Wait for "Live, with HTTPS"**

   Pier checks every 10 seconds and gets the certificate when the records are right. New records can take a few minutes to spread, and sometimes an hour.

The domain follows production from then on, through every deploy, promote and rollback.

## Change a project's address

A project is at its own name under the base domain. To use another name, open **Domains** and press **Change**, or run `pier address NAME`. The old address stops working at once. Previews keep the project's name.

## Rename a project

Open the project's **Settings** and press **Rename**, or run `pier rename NEW` in its folder. Nothing is rebuilt.

| | After a rename |
| --- | --- |
| Production | Moves to the new name, unless you leave it where it is |
| Previews of branches | Move to the new name |
| Deployments made before | Keep their own addresses |
| Your own domains | Don't change |
| Variables, data and logs | Don't change |

The old addresses stop at once. The old name still works for `git push` and linked folders, until you give it to another project.

In traces and metrics, the service keeps the project's first name, so your charts and alert rules go on working.

## How HTTPS works

There's nothing to turn on. Pier gets certificates from Let's Encrypt, renews them, and sends visitors from `http` to `https`.

Without a domain, the dashboard is at the server's IP address. It has HTTPS too, with a certificate that's renewed every few days.

## Move the dashboard or the base domain

1. Add the DNS records for the new names.
2. Open **Settings**, type the new addresses and press **Save addresses**.
3. Press **Check DNS** to see that both names reach the server.
4. Restart Pier on the server: `sudo systemctl restart pierd`.

Projects move to the new base domain. Custom domains stay as they are.
