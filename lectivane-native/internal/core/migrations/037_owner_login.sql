-- Remember the deployment setting independently from the local login.
-- Only instance_owner.user_id grants ownership. This value is never a login alias.
ALTER TABLE instance_owner ADD COLUMN deployment_name TEXT NOT NULL DEFAULT '';
UPDATE instance_owner SET deployment_name = (SELECT name FROM users WHERE id=instance_owner.user_id);
