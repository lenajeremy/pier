---
title: Quickstart
description: Set up a server, deploy a page to it from your computer, and put it live. It takes about 15 minutes.
---

You need a Linux server you can SSH into, and a domain whose DNS you can change. No server yet? Any provider's smallest one with 2 GB of memory, running Ubuntu, is fine.

1. **Install Pier on the server**

   SSH into the server and run this:

   ```sh title="On the server"
   curl -fsSL {{origin}}/install | sudo sh
   ```

   It downloads Pier, installs Docker if you say yes, and starts the setup.

2. **Answer the questions**

   The setup checks the machine, then asks for an email and password for your account, an address for the dashboard, and the domain your apps will go under.

   ```console title="On the server"
   Your account   the owner's: it can do everything, and invite others
       Email     ada@example.com
       Password  ••••••••••••
     ✓ Account created

   Addresses
       Pier's address pier.example.com
       Base domain    example.com
   ```

3. **Add the DNS records it shows you**

   Open your domain's DNS settings and add the three records. Pier checks them every 10 seconds and carries on when they're right.

   ```console title="On the server"
   Add these records at your DNS provider

       Type  Host              Value
       A     pier              203.0.113.10
       A     *                 203.0.113.10
       NS    _acme-challenge   pier.example.com
   ```

   [Domains and HTTPS](/docs/domains/) explains what each one is for. If they take a while, press Enter to carry on without waiting.

4. **Install the command line on your computer**

   It works on macOS and Linux.

   ```sh title="On your computer"
   curl -fsSL {{origin}}/cli | sh
   ```

5. **Sign in**

   This opens your dashboard and shows a code. Check that the code matches, then press **Approve**.

   ```sh title="On your computer"
   pier login pier.example.com
   ```

6. **Deploy a page**

   Make a folder with one HTML file in it, and deploy the folder.

   ```sh title="On your computer"
   mkdir hello && cd hello
   echo '<h1>Hello from my server</h1>' > index.html
   pier deploy --project hello --create
   ```

   Pier uploads the folder, builds it and prints its address. This is a preview, so nothing is live yet.

   ```console title="What you should see"
   build   static HTML, found in index.html
   deploy  kept as c61bcf: 1 file, 30 bytes, never changed again
   alias   https://hello-c61bcf.example.com
   pier    preview ready in 1.1s
   ```

7. **Put it live**

   ```console title="On your computer"
   $ pier deploy --prod
   alias   https://hello.example.com
   alias   https://hello-140f78.example.com
   pier    production ready in 0.9s
   ```

   Open `https://hello.example.com`. That's your app, on your server, with HTTPS.

> The folder remembers its project in a small file, `.pier/project.json`. From now on, `pier deploy` is all you type.

## Next

:::links
- [How a deploy works](/docs/how-it-works/) Why each deploy has its own address, and what moves when you roll back.
- [Deploy from GitHub](/docs/github/) Push to a branch and Pier does the rest.
- [Deploy an app](/docs/deploy/) Frameworks, servers, build settings and health checks.
- [Add SQLite](/docs/sqlite/) A database for a small project, in one command.
- [Add Postgres](/docs/postgres/) A database server for a busy one.
:::
