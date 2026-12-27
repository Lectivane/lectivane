-- Reuse lookups without changing the books managed by the library synchronizer.
CREATE TABLE book_summaries (
  book_id TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
  language TEXT NOT NULL,
  identity TEXT NOT NULL, description TEXT NOT NULL, source TEXT NOT NULL,
  expires INTEGER NOT NULL,
  PRIMARY KEY(book_id,language)
);
CREATE INDEX summary_expiration ON book_summaries(expires);
