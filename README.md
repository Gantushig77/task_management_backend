## Task Management Backend (Go)

Task management backend service built with Go + Fiber, backed by Postgres and `sqlc`.

## Features
- **Authentication & authorization**: JWT auth with basic RBAC (admin/user)
- **User workflows**: register, login, email verification, password reset (request + confirm)
- **Workspaces**: CRUD, invite members, list members
- **Boards**: CRUD, list/filter by workspace
- **Tasks**: CRUD, list/filter by board, basic task fields (status/priority/due date/assignee)
- **Comments**: CRUD via task comments endpoints, plus admin list comments
- **Validation & errors**: request validation, consistent API error shape
- **Middleware**: request IDs, panic recovery, rate limiting
- **Developer tooling**: Docker Compose (Postgres + migrations + seed + MailHog), Swagger docs, Postman collection

## Stack
- **HTTP**: Fiber
- **DB**: Postgres (`pgx`) + `sqlc`
- **Auth**: JWT
- **Validation**: `go-playground/validator`
- **API docs**: Swagger (Swaggo)
- **Dev email**: MailHog (SMTP + web UI)

## Project structure
- **`cmd/`**: entrypoints
  - **`cmd/api/`**: API server (listens on `HTTP_ADDR`, default `:8080`)
  - **`cmd/migrate/`**: migration CLI (optional; Compose also runs migrations)
- **`internal/`**: application code (private packages)
  - **`internal/config/`**: env-driven configuration (`.env.example`)
  - **`internal/db/`**: Postgres connection pool
  - **`internal/auth/`**: JWT + token utilities + password helpers
  - **`internal/httpserver/`**: Fiber app, middleware, routes, handlers
    - **`internal/httpserver/routes/`**: route registration by resource (`/api/...`)
    - **`internal/httpserver/handlers/`**: HTTP handlers per resource (auth/workspaces/boards/tasks/comments/users)
    - **`internal/httpserver/middleware/`**: auth, error handling, rate limiting
  - **`internal/mailer/`**: SMTP mailer (dev uses MailHog)
  - **`internal/validation/`**: validator setup
- **`db/`**: database layer
  - **`db/migrations/`**: SQL migrations
  - **`db/queries/`**: `sqlc` queries
  - **`db/seed/`**: seed scripts (bootstraps an admin user in dev)
- **`docs/`**: API documentation artifacts
  - **`docs/swagger.json`**, **`docs/swagger.yaml`**: Swagger spec files
  - **`docs/postman/`**: Postman collection/environment
- **`docker-compose.yml`**: local dev dependencies and dev server container
- **`dev.dockerfile`**: dev image used by Compose
- **`k8s/`**: Kubernetes manifests (if/when used)

## Configuration
1. Copy the example env:

```bash
cp .env.example .env
```

2. Important variables in `.env`:
- **`HTTP_ADDR`**: API bind address (default `:8080`)
- **`DATABASE_URL`**: Postgres connection string
- **`JWT_SECRET`**: JWT signing secret (change in production)
- **`SMTP_HOST` / `SMTP_PORT`**: SMTP settings (dev: MailHog)
- **`APP_PUBLIC_URL`**: used to build email verification / password reset links
- **`ADMIN_EMAIL` / `ADMIN_PASSWORD`**: used by the dev seed step

## Run the service

### Option A: Docker Compose (recommended for dev)
This starts Postgres + MailHog, runs migrations + seed, then runs the API.

```bash
cp .env.example .env
docker compose up --build
```

- API: `http://localhost:8080`
- Swagger UI: `http://localhost:8080/swagger/index.html`
- MailHog UI: `http://localhost:8025`

If you only want the DB + MailHog (and run the API locally):

```bash
docker compose up -d postgres mailhog
docker compose up migrate seed
```

### Option B: Run locally (Go)
Prereqs: Go installed, and a running Postgres + migrated schema (use Compose services above).

```bash
cp .env.example .env
go run ./cmd/api
```

## API documentation
- **Swagger UI**: served by the API at `GET /swagger/*` (open `http://localhost:8080/swagger/index.html`)
- **Swagger spec files**: `docs/swagger.json` and `docs/swagger.yaml`
- **Postman docs**: Postman collection and environment live in `docs/postman/`

## Base paths
- **API base path**: `/api`
- **Auth header**: `Authorization: Bearer <token>`

## Deploy (Railway)
The simplest path is to deploy using the repo `Dockerfile`. The container will run DB migrations automatically on startup, then start the API.

### Railway environment variables (minimum)
- **`DATABASE_URL`**: Railway Postgres connection string
- **`JWT_SECRET`**: strong random value
- **`HTTP_ADDR`**: `0.0.0.0:${PORT}` (Railway provides `PORT`)
- **`APP_PUBLIC_URL`**: your Railway public URL (used in email links)

### Optional (email)
If you want email verification / password reset emails to work in production, configure real SMTP:
- **`SMTP_HOST`**, **`SMTP_PORT`**, **`SMTP_USERNAME`**, **`SMTP_PASSWORD`**, **`SMTP_FROM`**

## Testing
- **Run unit tests**:

```bash
go test ./...
```

- **Static checks**:

```bash
go vet ./...
```

## CI/CD
GitHub Actions workflow at `.github/workflows/ci.yml` runs on pushes and pull requests:
- **`go mod download`**
- **`go vet ./...`**
- **`go test ./...`**
- **`go build ./...`**

## TODOs (near-term)
- **More tests**: handlers/services, DB integration tests (with Postgres), auth/permission edge cases
- **Swagger hygiene**: keep `docs/swagger.json`/`docs/swagger.yaml` in sync with handlers; add a CI check to regenerate/verify
- **Observability**: structured logging, request logging, metrics endpoint (Prometheus), tracing hooks
- **Production hardening**: stricter CORS, security headers, config validation, safer defaults
- **Developer experience**: Makefile targets for lint/test/migrate/seed; faster local iteration

## Future iterations / roadmap
- **Role model expansion**: workspace-level roles (owner/admin/member) and permission checks per resource
- **Task workflow**: labels/tags, attachments, activity log, assignee history, recurring tasks
- **Search & filtering**: full-text search, richer filters, sorting, pagination improvements
- **Notifications**: email + in-app notifications, webhooks
- **Performance & scalability**: caching, background jobs, query optimization
- **API evolution**: versioning strategy, OpenAPI v3, better error codes and problem details

