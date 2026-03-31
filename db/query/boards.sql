-- name: CreateBoard :one
INSERT INTO boards (workspace_id, name, position)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetBoardByID :one
SELECT * FROM boards
WHERE id = $1
LIMIT 1;

-- name: ListBoardsByWorkspace :many
SELECT * FROM boards
WHERE workspace_id = $1
ORDER BY position ASC, created_at ASC, id ASC
LIMIT $2 OFFSET $3;

-- name: CountBoardsByWorkspace :one
SELECT count(*) FROM boards
WHERE workspace_id = $1;

-- name: ListBoardsAll :many
SELECT * FROM boards
ORDER BY created_at DESC, id DESC
LIMIT $1 OFFSET $2;

-- name: CountBoardsAll :one
SELECT count(*) FROM boards;

-- name: UpdateBoard :one
UPDATE boards
SET name = $2, position = $3, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteBoard :exec
DELETE FROM boards
WHERE id = $1;

