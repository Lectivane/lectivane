-- A route is resolved by the server, never by a download ticket's caller.
-- Existing users retain the old access until their owner or manager opts out.
CREATE TABLE legacy_downloads(user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE);
INSERT INTO legacy_downloads SELECT id FROM users WHERE id>0 AND EXISTS(SELECT 1 FROM instance_owner);
CREATE TABLE sponsorship(
 user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 manager INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 accepted INTEGER NOT NULL CHECK(accepted IN (0,1))
);
CREATE INDEX sponsor_manager ON sponsorship(manager,accepted);
CREATE TABLE manager_resources(
 manager INTEGER PRIMARY KEY REFERENCES community_managers(user_id) ON DELETE CASCADE,
 revision INTEGER NOT NULL DEFAULT 0,
 state TEXT NOT NULL DEFAULT 'off' CHECK(state IN ('off','pending','active','suspended')),
 prowlarr TEXT NOT NULL DEFAULT '{}', torrent TEXT NOT NULL DEFAULT '{}',
 daily INTEGER NOT NULL DEFAULT 30, volume_mb INTEGER NOT NULL DEFAULT 4096,
 reader_mb INTEGER NOT NULL DEFAULT 4096,
 max_daily INTEGER NOT NULL DEFAULT 30, max_mb INTEGER NOT NULL DEFAULT 4096
);
CREATE TABLE manager_handoffs(
 server TEXT PRIMARY KEY REFERENCES community_servers(id) ON DELETE CASCADE,
 recipient INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, revision INTEGER NOT NULL
);
CREATE TABLE manager_links(
 server TEXT PRIMARY KEY REFERENCES community_servers(id) ON DELETE CASCADE,
 manager INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 base TEXT NOT NULL, subject TEXT NOT NULL, login TEXT NOT NULL
);
ALTER TABLE requests ADD COLUMN responsible INTEGER NOT NULL DEFAULT 0;
ALTER TABLE requests ADD COLUMN resource_revision INTEGER NOT NULL DEFAULT 0;
CREATE INDEX request_group ON requests(responsible,status,created);

-- Zero denotes the original services. A negative value denotes no sponsor.
CREATE VIEW acquisition_access AS
WITH links AS (
 SELECT u.id AS uid,u.enabled AS active,
 CASE WHEN o.user_id IS NULL OR o.user_id=u.id THEN 0
 WHEN m.user_id IS NOT NULL THEN u.id
 WHEN s.id IS NOT NULL THEN CASE WHEN s.retired OR NOT s.approved THEN -1 ELSE s.manager END
 WHEN l.provider IS NOT NULL THEN o.user_id
 WHEN p.manager IS NOT NULL THEN CASE WHEN p.accepted THEN p.manager ELSE -1 END
 WHEN g.user_id IS NOT NULL THEN 0 ELSE -1 END AS sponsor,
 o.user_id AS owner,g.user_id AS legacy
 FROM users u LEFT JOIN instance_owner o ON 1
 LEFT JOIN community_managers m ON m.user_id=u.id
 LEFT JOIN library_accounts l ON l.user_id=u.id
 LEFT JOIN community_servers s ON s.id=l.provider
 LEFT JOIN sponsorship p ON p.user_id=u.id
 LEFT JOIN legacy_downloads g ON g.user_id=u.id
)
SELECT uid,sponsor,CASE WHEN NOT active THEN -1
 WHEN sponsor=0 OR sponsor=owner THEN 0
 WHEN NOT EXISTS(SELECT 1 FROM users h JOIN community_managers n ON n.user_id=h.id WHERE h.id=sponsor AND h.enabled=1) THEN -1
 WHEN legacy IS NOT NULL AND NOT EXISTS(SELECT 1 FROM manager_resources WHERE manager=sponsor AND state<>'off') THEN 0
 ELSE sponsor END AS responsible FROM links;

CREATE TRIGGER manager_admission AFTER INSERT ON community_managers BEGIN
 DELETE FROM sponsorship WHERE user_id=NEW.user_id;
 DELETE FROM legacy_downloads WHERE user_id=NEW.user_id;
END;
CREATE TRIGGER manager_release AFTER DELETE ON community_managers BEGIN
 DELETE FROM sponsorship WHERE manager=OLD.user_id;
 DELETE FROM manager_handoffs WHERE recipient=OLD.user_id;
 DELETE FROM manager_links WHERE manager=OLD.user_id;
 DELETE FROM legacy_downloads WHERE user_id=OLD.user_id;
END;
CREATE TRIGGER server_release AFTER UPDATE OF manager,retired ON community_servers
WHEN NEW.retired OR NEW.manager<>OLD.manager BEGIN
 DELETE FROM manager_links WHERE server=OLD.id;
 DELETE FROM manager_handoffs WHERE server=OLD.id;
 DELETE FROM reception_choices WHERE target=OLD.id;
END;
