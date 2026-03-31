-- Ensure tasks always have an assignee.

UPDATE tasks
SET assigned_to_user_id = created_by_user_id
WHERE assigned_to_user_id IS NULL;

-- Replace FK to prevent SET NULL (column will be NOT NULL).
ALTER TABLE tasks
  DROP CONSTRAINT IF EXISTS tasks_assigned_to_user_id_fkey;

ALTER TABLE tasks
  ADD CONSTRAINT tasks_assigned_to_user_id_fkey
  FOREIGN KEY (assigned_to_user_id) REFERENCES users(id) ON DELETE RESTRICT;

ALTER TABLE tasks
  ALTER COLUMN assigned_to_user_id SET NOT NULL;

