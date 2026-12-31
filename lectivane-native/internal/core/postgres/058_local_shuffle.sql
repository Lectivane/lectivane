ALTER TABLE highlight_feed ADD COLUMN shuffle_local INTEGER NOT NULL DEFAULT 0 CHECK(shuffle_local IN (0,1));
