-- Expand the original CHECK constraint without rebuilding the request graph.
ALTER TABLE requests RENAME COLUMN category TO old_category;
ALTER TABLE requests ADD COLUMN category TEXT NOT NULL DEFAULT '' CHECK(category IN ('','book','manga','bd','audio','review'));
UPDATE requests SET category=coalesce(nullif(old_category,''),format);
ALTER TABLE requests DROP COLUMN old_category;
ALTER TABLE requests ADD COLUMN classification TEXT NOT NULL DEFAULT '';
ALTER TABLE requests ADD COLUMN classified_by TEXT NOT NULL DEFAULT '';
