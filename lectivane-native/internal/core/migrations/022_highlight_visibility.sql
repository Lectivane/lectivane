ALTER TABLE highlight_feed ADD COLUMN enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1));
ALTER TABLE highlight_feed ADD COLUMN max_titles INTEGER NOT NULL DEFAULT 5 CHECK(max_titles BETWEEN 1 AND 24);
ALTER TABLE highlight_feed ADD COLUMN provider TEXT NOT NULL DEFAULT '';
ALTER TABLE highlight_feed ADD COLUMN renewal TEXT NOT NULL DEFAULT 'daily' CHECK(renewal IN ('daily','manual'));
ALTER TABLE highlight_feed ADD COLUMN local_ids TEXT NOT NULL DEFAULT '[]';
ALTER TABLE highlight_feed ADD COLUMN frozen_ids TEXT NOT NULL DEFAULT '[]';
ALTER TABLE highlight_feed ADD COLUMN frozen_at INTEGER NOT NULL DEFAULT 0;
CREATE TABLE highlight_captions (
  book_id TEXT PRIMARY KEY REFERENCES books(id) ON DELETE CASCADE,
  title TEXT NOT NULL,
  author TEXT NOT NULL,
  description TEXT NOT NULL
);
