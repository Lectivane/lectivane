-- Only a fresh installation has neither accounts nor a seeded catalogue.
-- An existing owner may have explicitly chosen the original 'auto' mode.
UPDATE highlight_feed
SET source = 'local'
WHERE id = 1 AND source = 'auto' AND enabled = 1
  AND NOT EXISTS (SELECT 1 FROM users)
  AND NOT EXISTS (SELECT 1 FROM books);
