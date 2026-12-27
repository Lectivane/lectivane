-- Single owner bound during deployment. 0.9 installations stay in standalone mode until then.
CREATE TABLE instance_owner (
 singleton INTEGER PRIMARY KEY CHECK(singleton=1),
 user_id INTEGER NOT NULL UNIQUE REFERENCES users(id)
);
CREATE TABLE community_managers (
 user_id INTEGER PRIMARY KEY REFERENCES users(id),
 quota INTEGER NOT NULL DEFAULT 3 CHECK(quota BETWEEN 0 AND 50)
);
CREATE TABLE community_servers (
 id TEXT PRIMARY KEY, provider TEXT NOT NULL, label TEXT COLLATE NOCASE NOT NULL,
 manager INTEGER NOT NULL REFERENCES users(id), url TEXT NOT NULL, approved INTEGER NOT NULL DEFAULT 0,
 receive INTEGER NOT NULL DEFAULT 0, retired INTEGER NOT NULL DEFAULT 0,
 revision INTEGER NOT NULL DEFAULT 1
);
CREATE UNIQUE INDEX community_names ON community_servers(label) WHERE retired=0;
CREATE UNIQUE INDEX community_urls ON community_servers(url) WHERE retired=0;
CREATE INDEX community_responsible ON community_servers(manager, retired);
CREATE TABLE community_followers (
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 request_id INTEGER NOT NULL REFERENCES requests(id) ON DELETE CASCADE,
 created INTEGER NOT NULL, PRIMARY KEY(user_id,request_id)
);
CREATE TABLE community_file_requests (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 origin TEXT NOT NULL REFERENCES community_servers(id),
 book_id TEXT NOT NULL, format TEXT NOT NULL,
 state TEXT NOT NULL CHECK(state IN ('pending','allowed','denied')),
 expires INTEGER NOT NULL,
 FOREIGN KEY(origin,book_id,format) REFERENCES library(origin,book_id,format) ON DELETE CASCADE,
 UNIQUE(user_id,origin,book_id,format)
);
CREATE INDEX community_file_origin ON community_file_requests(origin,expires);
CREATE TABLE community_events (
 id INTEGER PRIMARY KEY, happened INTEGER NOT NULL, actor INTEGER NOT NULL,
 action TEXT NOT NULL, subject TEXT NOT NULL
);
