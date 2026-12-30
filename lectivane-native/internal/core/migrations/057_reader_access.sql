-- No automatic permission is granted by migration. Existing library access
-- continues to follow the category rules until an explicit profile is saved.
CREATE TABLE reader_import_profiles (
 manager INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 provider TEXT NOT NULL, server TEXT NOT NULL, profile TEXT NOT NULL,
 PRIMARY KEY(manager,provider)
);
ALTER TABLE manager_resources ADD COLUMN reader_auto INTEGER NOT NULL DEFAULT 0 CHECK(reader_auto IN(0,1));
CREATE TABLE reader_automation (
 user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 manager INTEGER NOT NULL REFERENCES manager_resources(manager) ON DELETE CASCADE,
 revision INTEGER NOT NULL, grant_key TEXT NOT NULL
);
CREATE INDEX reader_automation_manager ON reader_automation(manager);

-- A fresh owner decision is needed after suspension, reconfiguration or
-- centralisation. A reader never takes a delegation to a different group.
CREATE TRIGGER stop_reader_automation AFTER UPDATE ON manager_resources
WHEN NEW.reader_auto=0 OR NEW.state<>'active' OR OLD.revision<>NEW.revision
BEGIN
 DELETE FROM reader_automation WHERE manager=NEW.manager;
END;
CREATE TRIGGER release_reader_auto AFTER DELETE ON sponsorship
BEGIN
 DELETE FROM reader_automation WHERE user_id=OLD.user_id;
END;
CREATE TRIGGER reassign_reader_auto AFTER UPDATE ON sponsorship
BEGIN
 DELETE FROM reader_automation WHERE user_id=OLD.user_id;
END;
CREATE TRIGGER move_reader_auto AFTER UPDATE OF manager,retired ON community_servers
WHEN OLD.manager<>NEW.manager OR NEW.retired
BEGIN
 DELETE FROM reader_automation WHERE user_id IN (SELECT user_id FROM library_accounts WHERE provider=OLD.id);
 DELETE FROM reader_import_profiles WHERE provider=OLD.id;
END;
CREATE TRIGGER invalidate_reader_auto AFTER UPDATE OF enabled ON users WHEN NEW.enabled=0
BEGIN
 DELETE FROM reader_automation WHERE user_id=NEW.id OR manager=NEW.id;
END;
CREATE TRIGGER unlink_reader_auto AFTER DELETE ON library_accounts
BEGIN
 DELETE FROM reader_automation WHERE user_id=OLD.user_id;
END;
-- Return unclaimed automatic work to the group for manual approval. Never
-- cancel a claimed client transfer or affect a manual file selection.
CREATE TRIGGER review_revoked_grant AFTER DELETE ON reader_automation
BEGIN
 DELETE FROM autoselect WHERE request_id IN (
  SELECT id FROM requests WHERE user_id=OLD.user_id AND responsible=OLD.manager
   AND status IN ('waiting','queued') AND CASE WHEN json_valid(options) THEN json_extract(options,'$.delegatedGrant') END=OLD.grant_key
 );
 UPDATE requests SET status='pending',source=NULL,options=NULL,updated=updated+1
  WHERE user_id=OLD.user_id AND responsible=OLD.manager AND status IN ('waiting','queued')
   AND CASE WHEN json_valid(options) THEN json_extract(options,'$.delegatedGrant') END=OLD.grant_key;
END;
