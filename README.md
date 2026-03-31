## Task Management Backend (Go)

Go-idiomatic backend skeleton for a task management system.

### Stack
- **HTTP**: Fiber
- **DB**: Postgres (`pgx`) + `sqlc`
- **Auth**: JWT + RBAC (admin/user)
- **Validation**: `go-playground/validator`
- **Rate limiting**: Fiber middleware
- **Migrations**: SQL files in `db/migrations/`

### Project layout
- `cmd/api/`: service entrypoint
- `internal/`: private application code (handlers, services, middleware, db)
- `db/migrations/`: SQL migrations (also used by `sqlc`)
- `db/queries/`: `sqlc` queries

### Quick start (Docker)
1. Copy env file:

```bash
cp .env.example .env
```

2. Start Postgres:

```bash
docker compose up -d db
```

3. Apply migrations (choose a tool later; migrations are in place):
- `db/migrations/*.sql`

4. Run API:

```bash
go run ./cmd/api
```

### API groups (planned)
- `POST /auth/register`
- `POST /auth/login`
- `POST /auth/reset-password`
- `GET/POST/PUT/DELETE /workspaces`
- `GET/POST/PUT/DELETE /boards`
- `GET/POST/PUT/DELETE /tasks`
- `GET/POST/PUT/DELETE /comments`

