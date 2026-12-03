---
title: Connect GitHub
description: Push to a repository and Pier builds it. The main branch goes live, and every other branch gets a preview.
---

Once GitHub is connected, you deploy by pushing. Pier sets the status on each commit, and comments on pull requests with a link to the preview.

## Connect it once

Only the owner can do this, and only once for the server.

1. **Open Integrations in the dashboard, then GitHub**

   Pier needs a GitHub App of its own. It lives in your GitHub account, so you own it and can remove it.

2. **Check the address that GitHub will call**

   It's your dashboard's address, ending in `/github/events`. GitHub has to be able to reach it.

3. **Press Create GitHub App**

   GitHub opens with everything filled in. Name the App, then choose which repositories it can see. GitHub brings you back to Pier.

The App can read your code and write two things: commit statuses, and comments on pull requests. It can't change your code or settings.

## Import a repository

1. Press **New project** and choose the repository.
2. Choose the branch that goes live. It's the repository's default branch unless you change it.
3. Check the build settings. Pier fills in what it finds, so there's usually nothing to change.
4. Press **Deploy**. The first build starts, and goes live when it's done.

If the repository holds several apps, import it once for each. [Monorepos](/docs/monorepos/) explains how.

## What happens on a push

| You do this | Pier does this |
| --- | --- |
| Push to the production branch | Builds it and puts it live |
| Push to another branch | Builds a preview at `branch-name--shop.example.com` |
| Open a pull request | Builds a preview at `pr-42--shop.example.com` and comments with the link |
| Push again | Builds again. The same addresses show the new version. |

## Pull requests from forks

A fork is someone else's copy of your repository. Building it runs their code on your server, with your preview variables. So Pier waits for you to say yes.

Read the changes on GitHub first. Then open **Integrations**, find the commit, and press **Approve and build**. That covers the one commit. If they push again, Pier asks again.

## If a push doesn't deploy

- **Look at Integrations, then GitHub.** It lists what GitHub sent lately and whether it arrived.
- **Check that the App can see the repository.** Repositories you add later have to be ticked in the App's settings on GitHub.
- **In a monorepo, the push may not have touched this project.** See [which projects build](/docs/monorepos/#which-projects-build).
- **Symbolic links aren't supported yet.** A repository that contains one can't be built from GitHub.

## Stop using it

Under **Integrations**, choose **Disconnect**. Pushes stop deploying, and your projects and their deployments stay. The App stays in your GitHub account, so delete it there too if you won't use it again.
