-- Leave earlier genre-based pictures in the cache, but only display a
-- panorama found for the current title and author.
ALTER TABLE automatic_art ADD COLUMN work TEXT NOT NULL DEFAULT '';
