-- Existing keys stay offline until the instance owner opts in.
ALTER TABLE mcp_access ADD COLUMN online INTEGER NOT NULL DEFAULT 0 CHECK(online IN (0,1));
-- A lookup must never overwrite a shared book or change a library inventory.
CREATE TABLE mcp_lookups (
  record TEXT PRIMARY KEY, data TEXT NOT NULL, expires INTEGER NOT NULL
);
