CREATE TABLE reader_shelf (
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 book_id TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
 state TEXT NOT NULL CHECK(state IN ('want','read')),
 updated INTEGER NOT NULL,
 PRIMARY KEY(user_id,book_id)
);
CREATE INDEX reader_shelf_books ON reader_shelf(book_id);
CREATE TABLE availability_watches (
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 book_id TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
 format TEXT NOT NULL CHECK(format IN ('book','audio')),
 created INTEGER NOT NULL, next_try INTEGER NOT NULL DEFAULT 0,
 attempts INTEGER NOT NULL DEFAULT 0, sent INTEGER,
 PRIMARY KEY(user_id,book_id,format)
);
CREATE INDEX availability_due ON availability_watches(sent,next_try);
