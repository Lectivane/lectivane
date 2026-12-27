-- Analysis works exclusively on Lectivane's own metadata and review queue.
-- Existing suggestions have no score, so keep NULL distinct from zero.
ALTER TABLE mcp_annotations ADD COLUMN confidence INTEGER CHECK(confidence BETWEEN 0 AND 100);
ALTER TABLE mcp_annotations ADD COLUMN engine TEXT NOT NULL DEFAULT 'mcp';
ALTER TABLE mcp_annotations ADD COLUMN snapshot TEXT NOT NULL DEFAULT '';
ALTER TABLE mcp_annotations ADD COLUMN evidence TEXT NOT NULL DEFAULT '{}';
CREATE INDEX mcp_by_status ON mcp_annotations(approved, confidence DESC, id DESC);

CREATE TABLE analysis_dismissals (
  origin TEXT NOT NULL, book_id TEXT NOT NULL, format TEXT NOT NULL,
  signature TEXT NOT NULL, PRIMARY KEY(origin,book_id,format)
);
CREATE TABLE analysis_summary (
  singleton INTEGER PRIMARY KEY CHECK(singleton=1), data TEXT NOT NULL
);
