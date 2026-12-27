-- An independent device credential, never a Lectivane login session.
CREATE TABLE kobo_devices (
 user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 token_hash TEXT NOT NULL UNIQUE,
 paired INTEGER NOT NULL,
 synced INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE kobo_items (
 id TEXT PRIMARY KEY,
 user_id INTEGER NOT NULL REFERENCES kobo_devices(user_id) ON DELETE CASCADE,
 origin TEXT NOT NULL,
 book_id TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
 edition TEXT NOT NULL,
 file_hash TEXT NOT NULL,
 size INTEGER NOT NULL CHECK(size > 0),
 created INTEGER NOT NULL,
 sent INTEGER NOT NULL DEFAULT 0,
 cover BLOB,
 UNIQUE(user_id,origin,book_id),
 UNIQUE(user_id,edition),
 UNIQUE(user_id,file_hash)
);
