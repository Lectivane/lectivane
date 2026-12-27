-- Un signalement résolu reste conservé tant que son responsable ne l'archive pas.
ALTER TABLE book_issues ADD COLUMN purge_at INTEGER
    CHECK (purge_at IS NULL OR (status = 'resolved' AND purge_at > 0));
CREATE INDEX issue_archive_expiry ON book_issues(purge_at) WHERE purge_at IS NOT NULL;
