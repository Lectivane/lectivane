CREATE TABLE IF NOT EXISTS native_sync(id TEXT PRIMARY KEY, skipped INTEGER DEFAULT 0);
CREATE INDEX IF NOT EXISTS by_owner_status ON requests(user_id,status);
CREATE INDEX IF NOT EXISTS by_updated ON requests(updated DESC);
CREATE TABLE IF NOT EXISTS library_public(book_id TEXT PRIMARY KEY REFERENCES books(id) ON DELETE CASCADE, data TEXT NOT NULL, path TEXT NOT NULL);
CREATE TRIGGER IF NOT EXISTS refresh_public AFTER UPDATE OF data ON books WHEN NEW.data <> OLD.data BEGIN
 DELETE FROM library_public WHERE book_id=NEW.id;
END;
