---
title: Framework guides
description: The smallest working app for each kind Pier builds. Copy one to start, or compare it with yours.
---

Each example here deploys as it is, with `pier deploy` and no settings.

## Next.js

Next.js runs as a server, so server components, API routes and the rest all work.

```json title="package.json"
{
  "scripts": { "build": "next build", "start": "next start" },
  "dependencies": { "next": "^16", "react": "^19", "react-dom": "^19" }
}
```

For a site with no server, set `output: 'export'` in `next.config.js`. Pier then serves the files it exports.

## Vite, React, Vue and Svelte

Pier runs your `build` script and serves the `dist` folder.

```json title="package.json"
{
  "scripts": { "build": "vite build" },
  "devDependencies": { "vite": "^7" }
}
```

Variables are read while the site builds. Vite only passes on the ones that start with `VITE_`, and they end up in the page for anyone to read. Don't put secrets in them.

## Astro, SvelteKit and Eleventy

These are served as static sites, from each one's usual folder: `dist` for Astro, `build` for SvelteKit, `_site` for Eleventy. In SvelteKit, use the static adapter.

To run one of them as a server, choose the **Railpack web server** preset in **Settings**, and give the project a `start` script.

## Node and Express

Add a `start` script, and listen on `PORT`.

:::tabs
```json title="package.json"
{
  "scripts": { "start": "node server.js" },
  "dependencies": { "express": "^5.0.0" }
}
```

```js title="server.js"
const express = require('express')
const app = express()

app.get('/', (req, res) => res.send('Hello from Pier'))
app.listen(process.env.PORT, '0.0.0.0')
```
:::

## Python

A `requirements.txt` and a `main.py` are enough. FastAPI needs nothing else. Flask has to start itself, as the last two lines do.

:::tabs
```py title="FastAPI"
# main.py, with fastapi and uvicorn in requirements.txt
from fastapi import FastAPI

app = FastAPI()

@app.get("/")
def home():
    return {"hello": "pier"}
```

```py title="Flask"
# main.py, with flask and gunicorn in requirements.txt
import os
from flask import Flask

app = Flask(__name__)

@app.get("/")
def home():
    return "Hello from Pier"

if __name__ == "__main__":
    app.run(host="0.0.0.0", port=int(os.environ["PORT"]))
```
:::

`app.run` is Flask's development server. For production, set the **Start command** in **Settings** to something like `gunicorn -b 0.0.0.0:$PORT main:app`.

## Go

```go title="main.go"
package main

import (
	"fmt"
	"net/http"
	"os"
)

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "Hello from Pier")
	})
	http.ListenAndServe("0.0.0.0:"+os.Getenv("PORT"), nil)
}
```

Pier builds the package in the folder that holds `go.mod`.

## Anything with a Dockerfile

Pier builds the image and runs it. If the image has one `EXPOSE`, Pier uses that port, so the app doesn't have to read `PORT`.

```docker title="Dockerfile"
FROM python:3.13-slim
COPY server.py .
EXPOSE 9000
CMD ["python", "server.py"]
```

Docker Compose files aren't read. To deploy one service from a Compose project, set the **Root directory** to the folder with its Dockerfile.

## Plain HTML

A folder with an `index.html` is served as it is.

```html title="index.html"
<h1>Hello from Pier</h1>
```

## Other languages

Ruby, PHP, Rust, Java, Elixir, Deno and Gleam are found by their usual files and built with Railpack. If one needs a nudge, Railpack's own `railpack.json` goes in the project's folder. Its settings are in [Railpack's docs](https://railpack.com).
