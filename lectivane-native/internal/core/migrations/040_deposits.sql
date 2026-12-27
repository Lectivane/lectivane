-- Upload permission is independent from policies that a delegated manager can edit.
CREATE TABLE deposit_grants (
 user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 extensions TEXT NOT NULL
);
-- A private draft is never a book or a request. Unclaimed files expire too.
CREATE TABLE deposit_drafts (
 token TEXT PRIMARY KEY,
 user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
 extension TEXT NOT NULL, label TEXT NOT NULL,
 bytes INTEGER NOT NULL DEFAULT 0, digest TEXT NOT NULL DEFAULT '',
 metadata TEXT NOT NULL DEFAULT '{}', choices TEXT NOT NULL DEFAULT '[]',
 cover BLOB, jacket_isbn TEXT NOT NULL DEFAULT '', expires INTEGER NOT NULL
);
CREATE INDEX draft_owner ON deposit_drafts(user_id,expires);
CREATE UNIQUE INDEX draft_digest ON deposit_drafts(user_id,digest) WHERE digest<>'';
CREATE INDEX local_digest ON checksums(digest);
CREATE TABLE deposit_covers (
 book_id TEXT PRIMARY KEY REFERENCES books(id) ON DELETE CASCADE,
 jpeg BLOB NOT NULL
);
-- Commit the intent with the local copy. Resume after an interrupted restart.
CREATE TABLE deposit_dispatch (
 request_id INTEGER PRIMARY KEY REFERENCES requests(id) ON DELETE CASCADE
);
