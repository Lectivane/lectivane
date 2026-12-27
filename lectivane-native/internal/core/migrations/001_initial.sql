CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY, name TEXT UNIQUE COLLATE NOCASE NOT NULL,
  password TEXT NOT NULL, admin INTEGER NOT NULL, enabled INTEGER DEFAULT 1
);
CREATE TABLE IF NOT EXISTS sessions (
  token TEXT PRIMARY KEY, user_id INTEGER REFERENCES users(id), expires INTEGER
);
CREATE TABLE IF NOT EXISTS oidc_identities (
  issuer TEXT NOT NULL, subject TEXT NOT NULL, user_id INTEGER UNIQUE NOT NULL REFERENCES users(id),
  managed INTEGER NOT NULL, PRIMARY KEY(issuer,subject)
);
CREATE TABLE IF NOT EXISTS oidc_sessions (
  token TEXT PRIMARY KEY REFERENCES sessions(token) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS recipients (
  user_id INTEGER PRIMARY KEY REFERENCES users(id), address TEXT NOT NULL, automatic INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS books (
  id TEXT PRIMARY KEY, data TEXT NOT NULL, work TEXT NOT NULL, isbn TEXT NOT NULL, updated INTEGER
);
CREATE INDEX IF NOT EXISTS works ON books(work);
CREATE INDEX IF NOT EXISTS isbns ON books(isbn);
CREATE TABLE IF NOT EXISTS discovery_feeds (
  id TEXT PRIMARY KEY, ids TEXT NOT NULL DEFAULT '[]',
  refreshed INTEGER, attempted INTEGER NOT NULL, failed INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS discovery_layouts (
  owner INTEGER PRIMARY KEY, layout TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS reading_languages (
  user_id INTEGER PRIMARY KEY REFERENCES users(id), language TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS favorites (
  user_id INTEGER REFERENCES users(id),book_id TEXT REFERENCES books(id),PRIMARY KEY(user_id,book_id)
);
CREATE TABLE IF NOT EXISTS library (
  origin TEXT,book_id TEXT REFERENCES books(id), format TEXT,
  PRIMARY KEY(origin,book_id,format)
);
CREATE INDEX IF NOT EXISTS lib_book ON library(book_id);
CREATE TABLE IF NOT EXISTS library_versions (origin TEXT PRIMARY KEY, revision INTEGER NOT NULL);
CREATE TRIGGER IF NOT EXISTS library_added AFTER INSERT ON library BEGIN
  INSERT INTO library_versions VALUES(NEW.origin,1)
    ON CONFLICT(origin) DO UPDATE SET revision=revision+1;
END;
CREATE TRIGGER IF NOT EXISTS library_removed AFTER DELETE ON library BEGIN
  INSERT INTO library_versions VALUES(OLD.origin,1)
    ON CONFLICT(origin) DO UPDATE SET revision=revision+1;
END;
CREATE TRIGGER IF NOT EXISTS library_metadata AFTER UPDATE OF data ON books
WHEN NEW.data <> OLD.data BEGIN
  INSERT INTO library_versions SELECT DISTINCT origin,1 FROM library WHERE book_id=NEW.id
    ON CONFLICT(origin) DO UPDATE SET revision=revision+1;
END;
CREATE TABLE IF NOT EXISTS requests (
  id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id),
  book_id TEXT NOT NULL REFERENCES books(id), format TEXT NOT NULL,
  status TEXT NOT NULL, note TEXT DEFAULT '', reason TEXT DEFAULT '',
  source TEXT, options TEXT, remote TEXT, progress REAL DEFAULT 0, bytes INTEGER DEFAULT 0,
  error TEXT, filename TEXT, created INTEGER, updated INTEGER
);
CREATE UNIQUE INDEX IF NOT EXISTS active_request ON requests(book_id,format) WHERE status IN ('pending','waiting','queued','running','failed');
CREATE TABLE IF NOT EXISTS request_languages (
  request_id INTEGER PRIMARY KEY REFERENCES requests(id) ON DELETE CASCADE, language TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS services (
  id TEXT PRIMARY KEY, config TEXT NOT NULL, synced INTEGER, problem TEXT
);
CREATE TABLE IF NOT EXISTS outputs (
  request_id INTEGER PRIMARY KEY REFERENCES requests(id), client_path TEXT
);
CREATE TABLE IF NOT EXISTS checksums (
  request_id INTEGER PRIMARY KEY REFERENCES requests(id), digest TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS imports (
  request_id INTEGER REFERENCES requests(id), target TEXT, destination TEXT NOT NULL,
  status TEXT NOT NULL, error TEXT, updated INTEGER NOT NULL, file_override TEXT,
  PRIMARY KEY(request_id,target)
);
CREATE TABLE IF NOT EXISTS policies (
  user_id INTEGER PRIMARY KEY REFERENCES users(id), rules TEXT NOT NULL, daily INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS autoselect (
  request_id INTEGER PRIMARY KEY REFERENCES requests(id), phase TEXT NOT NULL, label TEXT
);
CREATE TABLE IF NOT EXISTS proposals (
  request_id INTEGER PRIMARY KEY REFERENCES requests(id), label TEXT NOT NULL,
  data TEXT NOT NULL, expires INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS outbox (
  id INTEGER PRIMARY KEY, payload TEXT NOT NULL, attempts INTEGER DEFAULT 0, after INTEGER DEFAULT 0
);
