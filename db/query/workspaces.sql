-- name: CreateWorkspace :one
INSERT INTO workspaces (owner_user_id, name)
VALUES ($1, $2)
RETURNING *;

-- name: GetWorkspaceByID :one
SELECT * FROM workspaces
WHERE id = $1
LIMIT 1;

-- name: ListWorkspacesByOwner :many
SELECT * FROM workspaces
WHERE owner_user_id = $1
ORDER BY created_at DESC, id DESC
LIMIT $2 OFFSET $3;

-- name: CountWorkspacesByOwner :one
SELECT count(*) FROM workspaces
WHERE owner_user_id = $1;

-- name: ListWorkspacesAll :many
SELECT * FROM workspaces
ORDER BY created_at DESC, id DESC
LIMIT $1 OFFSET $2;

-- name: CountWorkspacesAll :one
SELECT count(*) FROM workspaces;

-- name: UpdateWorkspace :one
UPDATE workspaces
SET name = $2, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteWorkspace :exec
DELETE FROM workspaces
WHERE id = $1;

