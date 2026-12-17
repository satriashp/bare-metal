# todo-web

Web frontend for [todo-core](../todo-core/), and the only public way in: the
backend has no route of its own and is reachable only inside the cluster. It
is a React + TypeScript single-page app built with Vite and served by
unprivileged nginx. There is no authentication yet: every visitor sees and
edits the same list.

Features: add todos, mark them done or not done, edit with a double-click
(Enter saves, Esc cancels, an empty text deletes), delete them, filter
(All / Active / Completed) and clear completed todos.

## How it talks to the API

The browser only ever calls its own origin:

```text
browser ──► todo.satriashp.site ──► frontend-todo (nginx)
                                     ├─ /            static SPA (index.html fallback)
                                     ├─ /healthz     probe for this container only
                                     └─ /api/todos*  ──► backend-todo:8080/todos*
```

nginx removes the `/api` prefix and forwards the request. Because the browser
never makes a cross-origin call, todo-core needs no CORS support. Only the
`/todos` endpoints are exposed. todo-core's `/healthz`, `/readyz` and `/debug`
remain reachable only inside the cluster. Any other `/api/*` path returns `404`.

When the backend is down, the app still loads and shows a "service
unavailable" message with a Retry button. The frontend's own probes never
depend on the backend.

## Run locally

Start todo-core on `:8080` first (see its README), then:

```bash
npm install
npm run dev          # http://localhost:5173, /api proxied to localhost:8080
API_TARGET=http://host:port npm run dev   # use a different backend
```

Without a local Node.js, run the same commands with Docker:

```bash
docker run --rm -it -v "$PWD":/src -w /src -p 5173:5173 node:24-alpine \
  sh -c 'npm install && npx vite --host'
```

Checks run by CI:

```bash
npm run typecheck && npm test
```

Build and run the container image:

```bash
docker build -t todo-web .
docker run --rm -p 8081:8080 -e API_UPSTREAM=host.docker.internal:8080 todo-web
```

## Configuration

| Variable       | Default            | Notes                                       |
| -------------- | ------------------ | ------------------------------------------- |
| `API_UPSTREAM` | `backend-todo:8080` | `host:port` that `/api/todos` is proxied to |

`nginx/default.conf.template` is rendered at startup by the nginx image's
envsubst step, which only substitutes variables that are set, so nginx's own
`$host`, `$uri` and similar variables are left alone.

## Code layout

```text
src/api.ts               fetch wrapper for todo-core; surfaces its {"error": ...} messages
src/todos.ts             pure list helpers (filter, add/replace/remove) + tests
src/App.tsx              UI components
nginx/                   server config: SPA, caching, security headers, API proxy
```

## Deployment

The manifest is [`gitops/argocd/apps/todo/frontend.yaml`](../../gitops/argocd/apps/todo/frontend.yaml),
part of the same `todo` Argo CD app as the backend. It defines:

- 2 replicas, a PodDisruptionBudget, uid 101, a read-only root filesystem and all
  capabilities dropped. emptyDirs on `/etc/nginx/conf.d` and `/tmp` give
  nginx the only places it writes to.
- `HTTPRoute`s at `todo.satriashp.site` (HTTPS, with an HTTP → HTTPS redirect). The
  wildcard certificate already covers the hostname, and external-dns creates the
  DNS record from the route.

## CI/CD

[`CI/Jenkinsfile.todo-web`](../../CI/Jenkinsfile.todo-web) matches the backend
pipeline (Test → Build & push → Deploy, with the same rules for when each stage
runs and how images are tagged). It runs for changes under `demo/todo-web/**` and
pushes to `registry.satriashp.site/frontend-todo`. Create it as a second
Multibranch Pipeline job with **Script Path** `CI/Jenkinsfile.todo-web`.

Both pipelines write their tag into the same `kustomization.yaml`. Each one
only rewrites the `newTag` line directly below its own image name.
