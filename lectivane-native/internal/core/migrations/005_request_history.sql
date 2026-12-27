-- Never reuse an ID that can still occur in download paths or open browser tabs.
CREATE TABLE removed_request_id (
    singleton INTEGER PRIMARY KEY CHECK(singleton=1),
    highest INTEGER NOT NULL
);
INSERT INTO removed_request_id VALUES(1,0);

-- Only the account and timestamp are needed until the daily limit resets.
CREATE TABLE removed_request_times (
    user_id INTEGER NOT NULL,
    created INTEGER NOT NULL
);
CREATE INDEX removed_by_user ON removed_request_times(user_id,created);
