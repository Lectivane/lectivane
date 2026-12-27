-- Keep the physical format (and its permissions) separate from the import category.
ALTER TABLE requests ADD COLUMN category TEXT NOT NULL DEFAULT '' CHECK(category IN ('','book','manga','audio'));
UPDATE requests SET category=format;
