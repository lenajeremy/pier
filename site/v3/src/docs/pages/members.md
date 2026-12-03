---
title: Members
description: Let other people in, and choose what each of them can do.
---

## The three roles

| | Owner | Member | Viewer |
| --- | --- | --- | --- |
| See every project, its logs and analytics | Yes | Yes | Yes |
| Deploy, promote and roll back | Yes | Yes | No |
| Change projects, variables and databases | Yes | Yes | No |
| See a variable's value | Yes | Yes | No |
| Invite people, connect GitHub, update Pier | Yes | No | No |

There's one owner: whoever set up the server. Roles cover the whole server, so a member can change every project on it.

## Invite someone

1. Open **Members** and press **Invite someone**.
2. Choose **Member** or **Viewer**.
3. Send them the link. If you've set up email under **Alerts**, Pier can send it.

The link works once, for 7 days. They choose their own password.

## Change or remove someone

Use the menu next to their name in **Members**. It applies at once, in every browser and on every computer they use.

## Your computers

**Members** also lists each browser and computer that's signed in as you. Sign out the ones you don't recognise or use.

## Forgotten passwords

Pier doesn't send password emails. Someone with access to the server sets a new one:

```sh title="On the server"
sudo pierd reset-password                            # the owner's
sudo pierd reset-password -email grace@example.com   # someone else's
```

This also signs that person out everywhere.
