# todo-core

A small Go REST API for todos, backed by PostgreSQL. The app itself is
deliberately simple; it exists to exercise the full platform in this repo:
CloudNativePG, PgBouncer, Gateway API on Traefik, Argo CD sync waves, and a
Jenkins → registry → GitOps delivery loop on a bare-metal kubeadm cluster.

## API

All responses are JSON. Errors always have the shape `{"error": "..."}`.

| Method   | Path          | Description                                   | Success                   |
| -------- | ------------- | --------------------------------------------- | ------------------------- |
| `GET`    | `/todos`      | List todos, newest first (`[]` when empty)    | `200`                     |
| `POST`   | `/todos`      | Create a todo: `{"text": "buy milk"}`         | `201` + `Location` header |
| `GET`    | `/todos/{id}` | Get one todo                                  | `200`                     |
| `PATCH`  | `/todos/{id}` | Update `text` and/or `done`: `{"done": true}` | `200`                     |
| `DELETE` | `/todos/{id}` | Delete a todo                                 | `204`                     |
| `GET`    | `/healthz`    | Liveness: the process is serving HTTP         | `200`                     |
| `GET`    | `/readyz`     | Readiness: the database answers a ping        | `200` / `503`             |
| `GET`    | `/debug`      | Goroutine count                               | `200`                     |

```bash
curl -s -X POST localhost:8080/todos -d '{"text":"buy milk"}'
# {"id":1,"text":"buy milk","done":false}

curl -s -X PATCH localhost:8080/todos/1 -d '{"done":true}'
# {"id":1,"text":"buy milk","done":true}
```

**Validation:** `text` is trimmed, required and at most 500 characters.
Request bodies are limited to 64 KiB (`413` above that), and unknown fields
are rejected, so `{"txt": "..."}` returns `unknown field "txt"` instead of
being silently ignored.

**Error handling:** mistakes in the client's own input get a specific
message. Server-side failures return only `internal server error`; the real
cause (SQL error, hostname, driver message) is written to the JSON log, never
to the response.

## Run locally

Requires Go 1.26+ and Docker.

```bash
# PostgreSQL
docker run -d --name todo-pg -p 5432:5432 \
  -e POSTGRES_USER=todo -e POSTGRES_PASSWORD=todo -e POSTGRES_DB=todo \
  postgres:17-alpine

# API on :8080 (migrations run automatically at startup)
DB_USER=todo DB_PASSWORD=todo DB_NAME=todo go run ./cmd/server
```

Tests use an in-memory store and need no database:

```bash
go vet ./... && go test ./...
```

Build the container image:

```bash
docker build -t todo-core .   # ~16 MB, distroless, runs as non-root
```

## Configuration

| Variable      | Default     | Notes                                                    |
| ------------- | ----------- | -------------------------------------------------------- |
| `DB_HOST`     | `localhost` | In Kubernetes: the PgBouncer pooler, `todo-db-pooler-rw` |
| `DB_PORT`     | `5432`      |                                                          |
| `DB_USER`     | `postgres`  | In Kubernetes: from the CNPG Secret `todo-db-app`        |
| `DB_PASSWORD` | `postgres`  | In Kubernetes: from the CNPG Secret `todo-db-app`        |
| `DB_NAME`     | `todo`      | In Kubernetes: from the CNPG Secret `todo-db-app`        |
| `DB_SSLMODE`  | `disable`   | Kubernetes sets `require`                                |

The connection string is built with `net/url`, so passwords containing
spaces, `@`, `/` or quotes work without escaping.

## Code layout

```text
cmd/server/              main: config, startup, HTTP server, graceful shutdown
internal/db/             connection pool with retry/backoff
internal/migrations/     versioned *.sql files, embedded in the binary
internal/repository/     SQL for the todos table
internal/handlers/       HTTP routing, validation, JSON responses (+ tests)
internal/models/         Todo type
```

Handlers depend on a small `TodoStore` interface rather than on the
database directly, which is what lets the tests run against an in-memory
fake.

## Design notes

### Migrations

SQL files in `internal/migrations/` (`001_...sql`, `002_...sql`) are embedded
with `go:embed` and applied in order at startup. Each file runs in its own
transaction together with its row in `schema_migrations`, so a failed
migration leaves nothing half-applied. A PostgreSQL advisory lock makes this
safe when several replicas start at once: one applies the migration, the
others wait and then skip it.

### Graceful shutdown

On `SIGTERM` (sent by the kubelet when a pod is terminated) the server stops
accepting new connections, lets in-flight requests finish for up to 20
seconds, then closes the database pool. The Kubernetes timeline:

```text
SIGTERM ─► preStop sleep 5s ─► app drains requests (≤20s) ─► exit 0
           (Traefik drops the      │
            pod from endpoints)    └─ total stays under terminationGracePeriodSeconds: 30
```

The server also sets read, write and idle timeouts, so slow or stuck clients
cannot hold connections open forever.

### Waiting for the database

The app must not start before PostgreSQL is ready, and it should not
crash-loop while it waits. Two mechanisms cover this:

1. **Argo CD sync waves (first deploy).** The CNPG `Cluster` is wave 0, the
   `Pooler` wave 1 and the app wave 2. Argo CD's built-in CNPG health check
   holds the sync until the cluster reports "Cluster in healthy state".
2. **`wait-for-db` init container (every pod start).** Rollouts and
   rescheduling after a node failure also start pods, so an init container
   loops on `pg_isready` against both the primary and the pooler. The app
   container only starts once both accept connections.

The app itself still retries its first connection with exponential backoff,
but only to absorb short blips such as a failover at the same moment.

### Liveness vs readiness

`/healthz` ignores the database on purpose: a database outage should take
pods out of the Service (`/readyz` returns `503`), not make Kubernetes
restart every replica.

## Deployment

Manifests live in [`gitops/argocd/apps/todo/`](../../gitops/argocd/apps/todo/)
and are deployed by Argo CD into the `todo` namespace:

- **PostgreSQL:** a 2-instance CloudNativePG cluster (primary and streaming
  replica on different nodes) on Longhorn storage. CNPG generates the
  credentials into the Secret `todo-db-app`, so no password is stored in git.
- **PgBouncer:** a CNPG `Pooler` in session mode. `lib/pq` sends Parse and
  Bind in separate round trips, which breaks under transaction pooling.
- **App:** 2 replicas, a PodDisruptionBudget, resource limits, non-root, a
  read-only root filesystem and all capabilities dropped.
- **Routing:** internal only. The API is not exposed through the gateway; it
  is reachable in the cluster as the ClusterIP Service `backend-todo:8080`.
  Public traffic arrives through the [todo-web](../todo-web/) frontend, whose
  nginx forwards only `/api/todos*` to it. For ad-hoc access use
  `kubectl -n todo port-forward svc/backend-todo 8080`.

## CI/CD

[`CI/Jenkinsfile`](../../CI/Jenkinsfile) runs as a Multibranch Pipeline job:

```text
push to main ─► Test ─► Build & push image ─► Deploy (GitOps)
               gofmt     kaniko → registry      commit newTag=<short sha>
               go vet    tags: see below        to kustomization.yaml
               go test                                │
                                                      ▼
                                    Argo CD syncs and rolls the Deployment
```

**When stages run:**

| Trigger                    | Branch | Test | Build & push | Deploy |
| -------------------------- | ------ | ---- | ------------ | ------ |
| Push, `demo/todo-core/**` changed | `main` | ✅ | ✅ | ✅ |
| Push, `demo/todo-core/**` changed | other  | ✅ | — | — |
| Push, other files only     | any    | —    | —            | —      |
| Manual **Build Now**       | `main` | ✅   | ✅           | ✅     |
| Manual **Build Now**       | other  | ✅   | ✅           | —      |

A manual run ignores the changeset (it has none), so it always tests and
builds. Only `main` ever changes what runs in the cluster.

**Image tags** pushed to `registry.satriashp.site/backend-todo`:

| Tag            | When                                                        |
| -------------- | ----------------------------------------------------------- |
| `<short sha>`  | Always. Immutable; this is the tag Deploy writes to git.    |
| `<branch>`     | Always, sanitized for Docker (`feature/login` → `feature-login`). |
| `<git tag>`    | When the built commit has a git tag (highest version if several). |
| `latest`       | Only together with `<git tag>`.                             |

To publish a release image, push the git tag and then run **Build Now** on
that branch; pushing a tag alone does not start a build:

```bash
git tag v1.2.0 && git push origin v1.2.0
```

The deploy commit only touches `gitops/`, so it does not trigger another
build.

**Webhooks:** `jenkins.satriashp.site` resolves only on the local network,
so GitHub cannot reach Jenkins directly. Push events go through a
[smee.io](https://smee.io) channel, and a `gosmee` client in the cluster
([`smee-client.yaml`](../../gitops/argocd/apps/jenkins/smee-client.yaml))
forwards them to Jenkins at `/github-webhook/`. The connection is outbound
only; no port is exposed.

**Credentials:** the Jenkins credential `github-push` needs a GitHub token
with **Contents: read/write** (fetch tags, push the deploy commit) and
**Commit statuses: read/write** (build status on commits) on
`satriashp/bare-metal`.
