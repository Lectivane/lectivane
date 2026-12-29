-- One outstanding private fallback per server. No Plex credential or clear link.
CREATE TABLE plex_invitations (
 source TEXT PRIMARY KEY REFERENCES community_servers(id) ON DELETE CASCADE,
 manager INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 token_hash TEXT NOT NULL UNIQUE,
 expires INTEGER NOT NULL
);
CREATE TRIGGER plex_revoke_invite AFTER UPDATE OF retired,approved,manager,url ON community_servers
 WHEN NEW.retired OR NOT NEW.approved OR NEW.manager<>OLD.manager OR NEW.url<>OLD.url
 BEGIN
 DELETE FROM plex_invitations WHERE source=NEW.id;
 END;
CREATE TRIGGER plex_pause_invites AFTER UPDATE OF enabled ON users WHEN NOT NEW.enabled
 BEGIN
 DELETE FROM plex_invitations WHERE manager=NEW.id;
 END;
