-- Deleting the highest SQLite rowid must not give an old identity to the
-- next registration. Historical audit entries keep their numeric subject.
CREATE TABLE removed_user_id (
    singleton INTEGER PRIMARY KEY CHECK(singleton=1),
    highest INTEGER NOT NULL
);
INSERT INTO removed_user_id VALUES(1,0);
CREATE TRIGGER reserve_user_id AFTER DELETE ON users WHEN OLD.id>0
BEGIN
    UPDATE removed_user_id SET highest=max(highest, OLD.id) WHERE singleton=1;
END;

-- Several people may have reported the same book before leaving. Keep all
-- those reports open independently under the anonymous history reference.
DROP INDEX one_open_book_issue;
CREATE UNIQUE INDEX one_open_book_issue ON book_issues(user_id,book_id,format,origin)
  WHERE status<>'resolved' AND user_id>0;
