-- Plex is an identity provider. A manager owns the registration, with the
-- same approval, quota and revocation as other managed connections. No
-- Plex tokens, passwords, media server addresses or library entries.
CREATE TABLE plex_requests (
 id TEXT PRIMARY KEY, source TEXT NOT NULL REFERENCES community_servers(id),
 subject TEXT NOT NULL, login TEXT NOT NULL, expires INTEGER NOT NULL,
 UNIQUE(source,subject)
);
CREATE INDEX plex_expiry ON plex_requests(expires);
CREATE TRIGGER plex_retire AFTER UPDATE OF retired ON community_servers
 WHEN NEW.retired=1 AND NEW.provider='plex'
 BEGIN
 DELETE FROM plex_requests WHERE source=NEW.id;
 END;
