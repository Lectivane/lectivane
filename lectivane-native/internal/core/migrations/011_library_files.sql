-- Keep acquisition URLs separate from every public book projection.
CREATE TABLE library_files (
    origin TEXT NOT NULL,
    book_id TEXT NOT NULL,
    format TEXT NOT NULL,
    extension TEXT NOT NULL,
    url TEXT NOT NULL,
    PRIMARY KEY (origin,book_id,format,extension),
    FOREIGN KEY (origin,book_id,format) REFERENCES library(origin,book_id,format) ON DELETE CASCADE
);
UPDATE services SET refresh_series=1 WHERE id IN ('calibre','grimmory','booklore','bookorbit','komga','kavita')
  AND sync_minutes>0 AND synced IS NOT NULL AND sync_failed IS NULL AND json_extract(config,'$.enabled')=1;
