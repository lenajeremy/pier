---
title: Troubleshooting
description: The problems people meet most, and how to fix them.
---

## My deploy failed

Read the build first. The reason is nearly always in the last lines.

```sh
pier logs --build --once
```

Your visitors still have the version from before, so there's no rush.

### "waiting for the HTTP listener"

The app was built and started, but it never answered. Check these in order:

1. **Does it listen on `0.0.0.0`?** An app on `localhost` or `127.0.0.1` can't be reached from outside its container. This is the usual reason.
2. **Does it use the port in `PORT`?** See [What a server app has to do](/docs/deploy/#what-a-server-app-has-to-do).
3. **Is it slow to start?** It has about a minute to give its first answer.

### "application process is restarting"

The app started and then crashed. The lines marked `app` above it are what it printed, and the error is among them.

The usual reason is a variable that's missing on the server. `pier env` shows what's set, and for which environment.

### "nothing to serve"

Pier didn't find anything it knows in the folder. Run `pier deploy` in the folder that has your `package.json`, `requirements.txt`, `Dockerfile` or `index.html`. If that's further down in a repository, set the **Root directory** in the project's **Settings**.

### The build stops with no error, or says "Killed"

The server ran out of memory. Big JavaScript builds can need more than 2 GB. Add swap, which lets the server use disk when memory is full:

```sh title="On the server"
sudo fallocate -l 4G /swapfile && sudo chmod 600 /swapfile
sudo mkswap /swapfile && sudo swapon /swapfile
echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab
```

### A variable is missing

Variables reach an app when it's built. If you set one after that, deploy again. Check too that it's set for the right place: `pier env` shows whether it's for production, previews or both.

## An address doesn't open

1. **Check the DNS.** `dig +short shop.example.com` should print your server's IP. If it doesn't, look at [the records](/docs/domains/#the-base-domain).
2. **Check the firewall.** Ports 80 and 443 have to be open with your provider, as well as on the server.
3. **Check that Pier is running.** On the server: `sudo systemctl status pierd`.

### The browser warns about the certificate

The certificate isn't there yet. It needs the DNS to be right first, and then a minute or two. If it stays that way, look for the reason in Pier's own log:

```sh title="On the server"
sudo journalctl -u pierd -n 100 | grep -i certificate
```

### It says nothing is deployed there

The address reaches Pier, but nothing has gone live at it. A new project has no production until you run `pier deploy --prod`, or push to its production branch.

### It says "This site isn't answering"

Your app has stopped, or it's still starting. Most often it crashed on a request. Pier starts it again by itself, and the page tries again every 10 seconds, so visitors come back without doing anything. Scripts and API calls get a 502 or a 503. Look for the error:

```sh
pier logs --runtime
```

If it keeps happening, [roll back](/docs/rollbacks/) first and look into it after.

### The first visit to a preview is slow

It was asleep. Previews of server apps stop after 30 minutes without a visit, and the next one waits while it starts. You can [change the time](/docs/server-options/#change-a-setting).

## My DNS provider won't take the NS record

Some don't allow one on the main domain. Either [use a subdomain](/docs/domains/#use-a-subdomain-instead) as the base domain, or [go without it](/docs/domains/#without-the-ns-record).

## Port 80, 443 or 53 is already in use

Find out what has it:

```sh title="On the server"
sudo ss -tlnup | grep -E ':(80|443|53)\b'
```

For 80 and 443 it's usually nginx, Apache or Caddy. Stop it, and stop it from starting again: `sudo systemctl disable --now nginx`.

On Ubuntu, `systemd-resolved` on `127.0.0.53` is normal and doesn't get in the way.

## The disk is full

Clear the caches and old previews under **Server**. [Free up disk space](/docs/maintenance/#free-up-disk-space) says what each one costs you.

## A push to GitHub did nothing

See [If a push doesn't deploy](/docs/github/#if-a-push-doesnt-deploy).

## I forgot my password

On the server, run `sudo pierd reset-password`. See [Members](/docs/members/#forgotten-passwords).

## Can the server be a Mac?

No. The server part needs Linux. A Linux virtual machine on a Mac works, and the `pier` command runs on macOS as it is.

## Something else

Search the [open issues](https://github.com/lenajeremy/pier/issues), or open a new one. Say what you did and what you saw. These two help most:

```sh
pier version
pier logs --build --once
```
