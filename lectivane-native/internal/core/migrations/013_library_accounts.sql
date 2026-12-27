CREATE TABLE library_accounts (
    user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    server TEXT NOT NULL,
    subject TEXT NOT NULL,
    UNIQUE (provider,server,subject)
);
