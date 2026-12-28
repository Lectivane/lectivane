-- One revocable, read-only grant per receiving installation. No plaintext key here.
CREATE TABLE library_shares (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 label TEXT NOT NULL COLLATE NOCASE UNIQUE,
 token_hash TEXT NOT NULL UNIQUE,
 files INTEGER NOT NULL CHECK(files IN (0,1)),
 created INTEGER NOT NULL
);
