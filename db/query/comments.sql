-- name: CreateComment :one
INSERT INTO comments (task_id, author_user_id, body)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetCommentByID :one
SELECT * FROM comments
WHERE id = $1
LIMIT 1;

-- name: ListCommentsByTask :many
SELECT * FROM comments
WHERE task_id = $1
ORDER BY created_at ASC, id ASC
LIMIT $2 OFFSET $3;

-- name: ListCommentsByTaskWithAuthor :many
SELECT
  c.*,
  u.id AS author_id,
  u.email AS author_email,
  u.name AS author_name
FROM comments c
JOIN users u ON u.id = c.author_user_id
WHERE c.task_id = $1
ORDER BY c.created_at ASC, c.id ASC
LIMIT $2 OFFSET $3;

-- name: CountCommentsByTask :one
SELECT count(*) FROM comments
WHERE task_id = $1;

-- name: ListCommentsAll :many
SELECT * FROM comments
ORDER BY created_at DESC, id DESC
LIMIT $1 OFFSET $2;

-- name: CountCommentsAll :one
SELECT count(*) FROM comments;

-- name: UpdateComment :one
UPDATE comments
SET body = $2, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteComment :exec
DELETE FROM comments
WHERE id = $1;

