---
title: Monorepos
description: Deploy several apps from one repository, and build only the ones a push changes.
---

Make one project for each app. They share the repository, and each has its own address, variables, domains and logs.

```text title="An example"
my-repo/
  apps/web      →  the project "web"
  apps/api      →  the project "api"
  packages/ui   →  used by web
```

## Set it up

1. Press **New project** and choose the repository.
2. Set the **Root directory** to the app's folder, such as `apps/web`. Pier lists the folders and suggests the ones that look like apps.
3. Deploy it.
4. Do the same for the next app, with the same repository.

## Which projects build

A push builds a project when it changes one of these:

- a file in the project's root directory
- a workspace package that the app uses, such as `packages/ui`
- a file that affects the whole repository, such as the lockfile

The other projects are skipped. To build a project on every push, whatever it changes, open its **Settings** and tick **Build on every push**.

## Let one app call another

Give each app the other's address as a variable:

```sh
pier env set API_URL=https://api.example.com --project web
```

## Without GitHub

Run `pier deploy` inside each app's folder. Each folder remembers its own project.

If an app needs packages from outside its folder, deploy from the top of the repository instead, and set the root directory in the project's **Settings**.
