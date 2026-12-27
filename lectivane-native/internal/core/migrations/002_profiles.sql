CREATE TABLE IF NOT EXISTS profiles (
    user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    display_name TEXT NOT NULL DEFAULT '',
    color TEXT NOT NULL DEFAULT 'sunset',
    theme TEXT NOT NULL DEFAULT 'device',
    format TEXT NOT NULL DEFAULT 'all',
    seen INTEGER NOT NULL DEFAULT 0
);
