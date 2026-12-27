-- A sync rebuilds library rows. Keep the edition separately, tied to the
-- permanent source record and format, never the transient inventory rowid.
CREATE TABLE library_editions (
    origin TEXT NOT NULL, book_id TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    format TEXT NOT NULL CHECK(format IN ('book','audio')),
    revision TEXT NOT NULL, data TEXT NOT NULL,
    PRIMARY KEY(origin,book_id,format)
);
CREATE TRIGGER edition_added AFTER INSERT ON library_editions BEGIN
    UPDATE library_versions SET revision=revision+1 WHERE origin=NEW.origin;
END;
CREATE TRIGGER edition_changed AFTER UPDATE ON library_editions BEGIN
    UPDATE library_versions SET revision=revision+1 WHERE origin=NEW.origin;
END;
CREATE TRIGGER edition_removed AFTER DELETE ON library_editions BEGIN
    UPDATE library_versions SET revision=revision+1 WHERE origin=OLD.origin;
END;
