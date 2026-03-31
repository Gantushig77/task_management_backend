-- name: CreateWorkspaceMember :one
INSERT INTO workspace_members (workspace_id, user_id, role)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetWorkspaceMember :one
SELECT * FROM workspace_members
WHERE workspace_id = $1 AND user_id = $2
LIMIT 1;

-- name: IsWorkspaceMember :one
SELECT EXISTS (
  SELECT 1
  FROM workspace_members
  WHERE workspace_id = $1 AND user_id = $2
) AS exists;

-- name: ListWorkspaceMembers :many
SELECT
  wm.workspace_id,
  wm.user_id,
  wm.role,
  wm.created_at,
  u.email,
  u.name,
  u.role AS user_role,
  u.email_verified_at,
  u.created_at AS user_created_at,
  u.updated_at AS user_updated_at
FROM workspace_members wm
JOIN users u ON u.id = wm.user_id
WHERE wm.workspace_id = $1
ORDER BY wm.created_at ASC, wm.user_id ASC;

-- name: ListWorkspaceMembersPaginated :many
SELECT
  wm.workspace_id,
  wm.user_id,
  wm.role,
  wm.created_at,
  u.email,
  u.name,
  u.role AS user_role,
  u.email_verified_at,
  u.created_at AS user_created_at,
  u.updated_at AS user_updated_at
FROM workspace_members wm
JOIN users u ON u.id = wm.user_id
WHERE wm.workspace_id = $1
ORDER BY wm.created_at ASC, wm.user_id ASC
LIMIT $2 OFFSET $3;

-- name: CountWorkspaceMembers :one
SELECT count(*) FROM workspace_members
WHERE workspace_id = $1;

