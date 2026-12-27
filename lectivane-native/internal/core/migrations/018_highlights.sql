CREATE TABLE highlight_art (
  origin TEXT NOT NULL CHECK(origin IN ('gallery','feed')),
  book_id TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
  hash TEXT NOT NULL,
  mime TEXT NOT NULL,
  picture BLOB NOT NULL,
  focus_x INTEGER NOT NULL DEFAULT 70 CHECK(focus_x BETWEEN 0 AND 100),
  focus_y INTEGER NOT NULL DEFAULT 50 CHECK(focus_y BETWEEN 0 AND 100),
  brightness INTEGER NOT NULL DEFAULT 100 CHECK(brightness BETWEEN 50 AND 120),
  PRIMARY KEY(origin,book_id)
);
CREATE INDEX highlight_hash ON highlight_art(hash);
CREATE TABLE highlight_feed (
  id INTEGER PRIMARY KEY CHECK(id=1),
  source TEXT NOT NULL DEFAULT 'auto',
  url TEXT NOT NULL DEFAULT '',
  attempted INTEGER NOT NULL DEFAULT 0,
  refreshed INTEGER NOT NULL DEFAULT 0,
  problem TEXT NOT NULL DEFAULT ''
);
INSERT INTO highlight_feed(id) VALUES(1);
