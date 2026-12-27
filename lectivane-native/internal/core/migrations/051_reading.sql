-- Positions are private to a Lectivane account and an exact downloadable copy.
CREATE TABLE reading_positions (
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 origin TEXT NOT NULL,
 book_id TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
 ref TEXT NOT NULL,
 revision INTEGER NOT NULL,
 progress INTEGER NOT NULL CHECK(progress BETWEEN 0 AND 100),
 position TEXT NOT NULL,
 PRIMARY KEY (user_id,origin,book_id,ref)
);
CREATE INDEX recent_readings ON reading_positions(user_id,revision DESC);
CREATE TABLE reading_settings (
 user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 settings TEXT NOT NULL
);
