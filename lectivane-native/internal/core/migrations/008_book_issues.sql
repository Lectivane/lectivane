CREATE TABLE book_issues (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id),
    book_id TEXT NOT NULL REFERENCES books(id),
    format TEXT NOT NULL CHECK(format IN ('book','audio')),
    origin TEXT NOT NULL DEFAULT '',
    category TEXT NOT NULL,
    status TEXT NOT NULL CHECK(status IN ('open','working','resolved')),
    created INTEGER NOT NULL,
    updated INTEGER NOT NULL
);
CREATE UNIQUE INDEX one_open_book_issue ON book_issues(user_id,book_id,format,origin) WHERE status <> 'resolved';
CREATE INDEX issues_updated ON book_issues(updated DESC);
CREATE TABLE issue_events (
    id INTEGER PRIMARY KEY,
    issue_id INTEGER NOT NULL REFERENCES book_issues(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id),
    created INTEGER NOT NULL,
    status TEXT,
    message TEXT NOT NULL
);
CREATE INDEX events_by_issue ON issue_events(issue_id,id);
