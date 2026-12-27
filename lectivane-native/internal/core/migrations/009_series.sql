-- Overrides live outside provider metadata so synchronisation cannot erase them.
CREATE TABLE series_catalog (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    author TEXT NOT NULL,
    total INTEGER NOT NULL CHECK (total BETWEEN 0 AND 2000)
);
CREATE TABLE series_links (
    book_id TEXT PRIMARY KEY REFERENCES books(id),
    series_id TEXT NOT NULL REFERENCES series_catalog(id) ON DELETE CASCADE,
    position TEXT NOT NULL
);
CREATE INDEX series_by_position ON series_links(series_id,position);
CREATE INDEX books_by_position ON books(json_extract(data,'$.seriesId'),json_extract(data,'$.seriesNumber'));

-- Re-read pre-upgrade catalogues once, keeping the previous successful snapshot
-- and respecting both a manual schedule and the backoff after an error.
ALTER TABLE services ADD COLUMN refresh_series INTEGER NOT NULL DEFAULT 0;
UPDATE services SET refresh_series=1 WHERE id IN ('calibre','grimmory','booklore','bookorbit','komga','kavita')
  AND sync_minutes>0 AND synced IS NOT NULL AND sync_failed IS NULL AND json_extract(config,'$.enabled')=1;
