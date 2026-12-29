-- Route zero is the historical instance webhook, including already queued jobs.
ALTER TABLE outbox ADD COLUMN route INTEGER NOT NULL DEFAULT 0;
CREATE INDEX outbox_route ON outbox(route,after,id);
CREATE TABLE notification_watch_pauses(
 user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE
);
CREATE TABLE notification_channels(
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 channel TEXT NOT NULL, config TEXT NOT NULL, synced INTEGER, problem TEXT,
 UNIQUE(user_id,channel)
);
CREATE TRIGGER notification_forget AFTER DELETE ON notification_channels BEGIN
 DELETE FROM outbox WHERE route=old.id;
END;
CREATE TRIGGER notification_demote AFTER DELETE ON community_managers BEGIN
 DELETE FROM notification_channels WHERE user_id=old.user_id;
END;
CREATE TRIGGER notification_promote AFTER INSERT ON community_managers BEGIN
 DELETE FROM notification_channels WHERE user_id=new.user_id;
END;
CREATE TRIGGER notification_role AFTER UPDATE OF admin ON users WHEN old.admin<>new.admin BEGIN
 DELETE FROM notification_channels WHERE user_id=new.id;
END;
CREATE TRIGGER notification_suspend AFTER UPDATE OF enabled ON users WHEN new.enabled=0 BEGIN
 DELETE FROM outbox WHERE route IN (SELECT id FROM notification_channels WHERE user_id=new.id);
END;
-- A new profile address must never inherit delivery of queued messages.
CREATE TRIGGER notification_address AFTER UPDATE OF address ON recipients WHEN old.address<>new.address BEGIN
 DELETE FROM notification_channels WHERE user_id=old.user_id AND channel='email';
END;
CREATE TRIGGER notification_address_removed AFTER DELETE ON recipients BEGIN
 DELETE FROM notification_channels WHERE user_id=old.user_id AND channel='email';
END;

-- Scope is evaluated for both enqueue and delivery, not supplied by the UI.
CREATE VIEW notification_routes AS
 SELECT 0 AS route,0 AS user_id,'webhook' AS channel,config,1 AS central,0 AS manager FROM services WHERE id='webhook'
 UNION ALL
 SELECT n.id,n.user_id,n.channel,n.config,
        u.admin=1 AND (o.user_id IS NULL OR o.user_id=u.id),m.user_id IS NOT NULL AND o.user_id IS NOT NULL
 FROM notification_channels n JOIN users u ON u.id=n.user_id
 LEFT JOIN instance_owner o ON 1 LEFT JOIN community_managers m ON m.user_id=u.id
 WHERE u.enabled=1 AND (n.channel='email' OR (m.user_id IS NOT NULL AND o.user_id IS NOT NULL)
 OR (u.admin=1 AND n.channel<>'webhook' AND (o.user_id IS NULL OR o.user_id=u.id)));
