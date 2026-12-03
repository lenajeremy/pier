---
title: Install Pier
description: What the installer does, each question it asks, and how to set up a server without any questions.
---

One command installs Pier, and the same command updates it later:

```sh title="On the server"
curl -fsSL {{origin}}/install | sudo sh
```

## Before you start

- **The system** is 64-bit Linux with systemd, on Intel/AMD or ARM. Ubuntu and Debian are the easiest, because the installer can add Docker there.
- **Git** is installed. Most servers have it. If not, run `sudo apt install git`.
- **Nothing else uses ports 80 and 443.** Stop nginx, Apache or Caddy if they run there. Pier answers those ports itself.

If your provider has a firewall, open these ports in it:

| Port | What uses it | Needed |
| --- | --- | --- |
| 80, 443 (TCP) | Your apps and the dashboard | Always |
| 53 (TCP and UDP) | Proving that the domain is yours, for one HTTPS certificate that covers every project | With a domain |
| 5432 (TCP) | Reaching a database from [outside Pier](/docs/postgres/#connect-something-outside-pier) | Only for that |

## What the installer does

1. Checks the machine, and downloads the newest release for it.
2. Installs Docker, if it's missing and you say yes.
3. Adds a user called `pier`, and a system service that starts Pier when the server starts.
4. Runs `pierd init`, the setup below.

Everything Pier keeps goes in `/var/lib/pier`.

## The setup, question by question

| It asks for | What to answer |
| --- | --- |
| The server's public IP | Only asked if the machine can't see its own. Your provider's page shows it. |
| More swap | Say yes on a small server. Big JavaScript builds can use more memory than a small server has. |
| Email and password | Your account. It's the owner's, so it can do everything. The password needs 12 characters. |
| Pier's address | Where you'll open the dashboard, such as `pier.example.com`. Press Enter to use the server's IP address. |
| Base domain | The domain your apps go under, such as `example.com`. You can leave it out and set it later, but apps have no address until you do. |

Then it shows the DNS records to add, and checks them until they're right. [Domains and HTTPS](/docs/domains/) goes through them. You don't have to wait: press Enter to finish, and check them later under **Settings**.

When it's done, it prints where to sign in:

```console title="What you should see"
Pier is ready.
    Dashboard   https://pier.example.com
    Sign in as  ada@example.com
```

## Install the command line

Run this on your own computer, not the server. It works on macOS and Linux.

```sh title="On your computer"
curl -fsSL {{origin}}/cli | sh
pier login pier.example.com
```

`pier login` opens the dashboard with a code. Check that it matches the one in your terminal and press **Approve**. Each computer gets its own access, which you can take away under **Members**.

## Install without questions

For a script, give the answers as options. The password comes from standard input, so it stays out of your shell's history.

```sh title="On the server"
curl -fsSL {{origin}}/install | sudo PIER_NO_INIT=1 sh

printf %s "$PASSWORD" | sudo pierd init -yes \
  -email ada@example.com -password-stdin \
  -address pier.example.com -base-domain example.com
```

[Server options](/docs/server-options/) lists them all.

## If it doesn't work

| You see | What to do |
| --- | --- |
| Ports 80 or 443 are in use | Find what uses them with `sudo ss -tlnp`, and stop it. |
| Docker isn't running | Start it with `sudo systemctl enable --now docker`, then run the installer again. |
| Buildx is missing | Install the `docker-buildx-plugin` package. Pier builds with it. |
| The dashboard doesn't open | Check the firewall first. Then read the service's log: `sudo journalctl -u pierd -n 50`. |

More answers are in [Troubleshooting](/docs/troubleshooting/).
