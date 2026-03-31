-- Revert assignee requirement.

ALTER TABLE tasks
  ALTER COLUMN assigned_to_user_id DROP NOT NULL;

ALTER TABLE tasks
  DROP CONSTRAINT IF EXISTS tasks_assigned_to_user_id_fkey;

ALTER TABLE tasks
  ADD CONSTRAINT tasks_assigned_to_user_id_fkey
  FOREIGN KEY (assigned_to_user_id) REFERENCES users(id) ON DELETE SET NULL;

