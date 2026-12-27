CREATE TABLE IF NOT EXISTS site_access (
    id INTEGER PRIMARY KEY CHECK(id=1),
    require_login INTEGER NOT NULL CHECK(require_login IN (0,1))
);
INSERT OR IGNORE INTO site_access(id,require_login) VALUES(1,0);
