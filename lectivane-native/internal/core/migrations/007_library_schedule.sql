-- A failure postpones the next attempt without invalidating the last good catalogue.
ALTER TABLE services ADD COLUMN sync_minutes INTEGER NOT NULL DEFAULT 60
    CHECK (sync_minutes = 0 OR sync_minutes BETWEEN 5 AND 10080);
ALTER TABLE services ADD COLUMN sync_failed INTEGER;
