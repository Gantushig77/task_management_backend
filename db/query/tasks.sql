-- name: CreateTask :one
INSERT INTO tasks (
  board_id, title, description, status, priority, due_at, created_by_user_id, assigned_to_user_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: GetTaskByID :one
SELECT * FROM tasks
WHERE id = $1
LIMIT 1;

-- name: GetTaskByIDWithAssignee :one
SELECT
  t.*,
  u.id AS assignee_id,
  u.email AS assignee_email,
  u.name AS assignee_name
FROM tasks t
JOIN users u ON u.id = t.assigned_to_user_id
WHERE t.id = $1
LIMIT 1;

-- name: ListTasksByBoard :many
SELECT * FROM tasks
WHERE board_id = $1
ORDER BY created_at DESC, id DESC
LIMIT $2 OFFSET $3;

-- name: ListTasksByBoardWithAssignee :many
SELECT
  t.*,
  u.id AS assignee_id,
  u.email AS assignee_email,
  u.name AS assignee_name
FROM tasks t
JOIN users u ON u.id = t.assigned_to_user_id
WHERE t.board_id = $1
ORDER BY t.created_at DESC, t.id DESC
LIMIT $2 OFFSET $3;

-- name: CountTasksByBoard :one
SELECT count(*) FROM tasks
WHERE board_id = $1;

-- name: ListTasksAll :many
SELECT * FROM tasks
ORDER BY created_at DESC, id DESC
LIMIT $1 OFFSET $2;

-- name: ListTasksAllWithAssignee :many
SELECT
  t.*,
  u.id AS assignee_id,
  u.email AS assignee_email,
  u.name AS assignee_name
FROM tasks t
JOIN users u ON u.id = t.assigned_to_user_id
ORDER BY t.created_at DESC, t.id DESC
LIMIT $1 OFFSET $2;

-- name: CountTasksAll :one
SELECT count(*) FROM tasks;

-- name: UpdateTask :one
UPDATE tasks
SET
  title = $2,
  description = $3,
  status = $4,
  priority = $5,
  due_at = $6,
  assigned_to_user_id = $7,
  updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteTask :exec
DELETE FROM tasks
WHERE id = $1;

