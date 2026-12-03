---
title: Server options
description: The pierd commands, and the settings you can change on the server.
---

Most settings are in the dashboard. The ones here are for the machine itself.

## Commands

Run these on the server.

| Command | What it does |
| --- | --- |
| `sudo pierd init` | The first setup. [Install Pier](/docs/install/) goes through it. |
| `sudo pierd reset-password` | Set a new password for the owner, or for someone else with `-email` |
| `sudo pierd token` | Print a token that can do anything, for CI |
| `pierd version` | Print the version |

## Change a setting

Pier runs as a system service. To change how it starts, add the setting to the service and restart it:

```sh title="On the server"
sudo systemctl edit pierd
```

```ini title="In the editor that opens"
[Service]
Environment=PIER_SLEEP_AFTER=2h
```

```sh title="Then"
sudo systemctl restart pierd
```

Updates keep what you add this way.

## The settings

| Setting | Starts as | What it does |
| --- | --- | --- |
| `PIER_SLEEP_AFTER` | `30m` | How long a preview runs without a visit. `0` means always. |
| `PIER_PRODUCTION_BRANCH` | `main` | The branch that goes live, for projects that don't choose one |
| `PIER_BUILDER` | `railpack-preview` | `docker` builds previews the older way, if the new one gives you trouble |
| `PIER_IMAGE` | `node:22-slim` | The image that static sites are built in. Change it for another Node version. |
| `PIER_POSTGRES` | `:5432` | Where databases are reached from outside Pier |
| `PIER_DNS` | `:53` | Where Pier answers when it proves that the domain is yours |
| `PIER_SSH` | `:2222` | Where `git push` connects |

## Options for pierd init

Use these to set up a server from a script.

| Option | What it's for |
| --- | --- |
| `-email` | The owner's email |
| `-password-stdin` | Read the password from standard input |
| `-address` | The dashboard's address, or `ip` for the server's IP |
| `-base-domain` | The domain your apps go under, or `none` |
| `-ip` | The public IP address, if the machine can't see it |
| `-yes` | Ask nothing and don't wait for DNS |

The installer has settings of its own. `PIER_VERSION=v0.12.0` installs that version, and `PIER_NO_INIT=1` skips the setup.

## Push with git, without GitHub

Pier is also a git server, so you can push to it directly. Add your public key on the server, and open port 2222 in the firewall:

```sh title="On the server"
echo 'ssh-ed25519 AAAA... ada@laptop' | sudo -u pier pierd keys add -
```

```sh title="On your computer"
git remote add pier ssh://git@pier.example.com:2222/shop
git push pier main
```

The build is printed as you push. Other branches get previews at their own addresses, as they do with GitHub.
