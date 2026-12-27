-- A size limit is an expected delivery outcome. No mail is queued by this migration.
UPDATE imports SET status='oversize', error=NULL
WHERE target='email' AND status='failed' AND error='Pièce jointe trop volumineuse.';

CREATE TABLE mail_links (
    token_hash TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    recipient_hash TEXT NOT NULL,
    request_id INTEGER REFERENCES requests(id) ON DELETE CASCADE,
    file_ref TEXT NOT NULL,
    expires INTEGER NOT NULL
);
CREATE INDEX mail_links_expiry ON mail_links(expires);
