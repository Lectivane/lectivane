-- Separate from server credentials and from imported records. No sync triggers.
CREATE TABLE mcp_access (
  singleton INTEGER PRIMARY KEY CHECK(singleton=1), token_hash TEXT NOT NULL, proposals INTEGER NOT NULL
);
CREATE TABLE mcp_annotations (
  id INTEGER PRIMARY KEY AUTOINCREMENT, origin TEXT NOT NULL, book_id TEXT NOT NULL,
  format TEXT NOT NULL, fingerprint TEXT NOT NULL, changes TEXT NOT NULL,
  approved INTEGER NOT NULL DEFAULT 0, created INTEGER NOT NULL,
  UNIQUE(origin,book_id,format,approved)
);
