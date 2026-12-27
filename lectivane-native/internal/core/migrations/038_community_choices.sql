ALTER TABLE community_managers ADD COLUMN local_issues INTEGER NOT NULL DEFAULT 0 CHECK(local_issues IN (0,1));

-- A preference belongs to the responsible account and one destination.
CREATE TABLE reception_choices (
  target TEXT PRIMARY KEY,
  manager INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  mode TEXT NOT NULL CHECK(mode IN ('inherit','ask','auto','off')),
  notify INTEGER NOT NULL CHECK(notify IN (0,1))
);
-- A successful explicit copy blocks a second transfer before the next scan.
CREATE TABLE library_transfers (
  target TEXT NOT NULL,
  book_id TEXT NOT NULL,
  format TEXT NOT NULL,
  updated INTEGER NOT NULL,
  PRIMARY KEY(target,book_id,format)
);
