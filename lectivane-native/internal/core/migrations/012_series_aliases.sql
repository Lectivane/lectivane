-- Reversible aliases. Never rewrite a provider's records or historical requests.
CREATE TABLE series_aliases (
    source TEXT PRIMARY KEY,
    target TEXT NOT NULL,
    shift INTEGER NOT NULL DEFAULT 0 CHECK (shift BETWEEN -2000 AND 2000),
    CHECK (source <> target)
);
CREATE TABLE series_separate (id TEXT PRIMARY KEY);
DELETE FROM series_metadata WHERE outcome='unmatched';
