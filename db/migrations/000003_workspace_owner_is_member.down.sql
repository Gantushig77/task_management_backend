-- Best-effort revert: remove owner memberships that match current workspace owner.

DELETE FROM workspace_members wm
USING workspaces w
WHERE wm.workspace_id = w.id
  AND wm.user_id = w.owner_user_id
  AND wm.role = 'owner';

