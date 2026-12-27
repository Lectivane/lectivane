-- Opaque evidence from a successful upload or folder publication. No credentials.
ALTER TABLE imports ADD COLUMN receipt TEXT;
CREATE INDEX imports_by_receipt ON imports(target,receipt) WHERE receipt IS NOT NULL;
