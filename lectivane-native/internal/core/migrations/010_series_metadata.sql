-- Unverified searches must never modify the imported records or manual links.
ALTER TABLE series_catalog ADD COLUMN hardcover_ref TEXT NOT NULL DEFAULT '';
CREATE TABLE series_metadata (
    series_id TEXT NOT NULL,
    language TEXT NOT NULL,
    identity TEXT NOT NULL,
    data TEXT NOT NULL,
    checked INTEGER NOT NULL,
    retry INTEGER NOT NULL,
    outcome TEXT NOT NULL,
    PRIMARY KEY (series_id,language)
);
