ALTER TABLE highlight_feed ADD COLUMN auto_art INTEGER NOT NULL DEFAULT 0 CHECK(auto_art IN (0,1));
ALTER TABLE highlight_feed ADD COLUMN openverse_retry INTEGER NOT NULL DEFAULT 0;
CREATE TABLE openverse_queries (
  query TEXT PRIMARY KEY, data TEXT NOT NULL, expires INTEGER NOT NULL
);
CREATE TABLE automatic_art (
  book_id TEXT PRIMARY KEY REFERENCES books(id) ON DELETE CASCADE,
  hash TEXT, picture BLOB, credit TEXT, page TEXT, attempted INTEGER NOT NULL
);
CREATE INDEX automatic_hash ON automatic_art(hash);
CREATE TABLE edition_jackets (
  isbn TEXT NOT NULL, format TEXT NOT NULL, source TEXT NOT NULL,
  picture BLOB, expires INTEGER NOT NULL, PRIMARY KEY(isbn,format)
);
