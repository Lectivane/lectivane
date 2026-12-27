-- Existing device links stay transfer-only until the reader opts in.
ALTER TABLE kobo_devices ADD COLUMN progress_enabled INTEGER NOT NULL DEFAULT 0 CHECK(progress_enabled IN (0,1));
ALTER TABLE kobo_items ADD COLUMN file_ref TEXT NOT NULL DEFAULT '';
ALTER TABLE kobo_items ADD COLUMN cleared_at INTEGER NOT NULL DEFAULT 0;
-- The time of a page turn is independent of edits to notes and settings.
ALTER TABLE reading_positions ADD COLUMN place_changed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE reading_positions ADD COLUMN via_kobo INTEGER NOT NULL DEFAULT 0;
ALTER TABLE reading_positions ADD COLUMN locator TEXT NOT NULL DEFAULT '';
UPDATE reading_positions SET place_changed=revision/1000;
