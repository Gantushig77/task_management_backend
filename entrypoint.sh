#!/bin/sh
set -eu

if [ -n "${DATABASE_URL:-}" ]; then
  # Run migrations on startup (safe to run multiple times).
  # If the schema is already up to date, migrate exits successfully.
  export MIGRATIONS_PATH="${MIGRATIONS_PATH:-/app/db/migrations}"
  /app/migrate up
fi

exec /app/api

