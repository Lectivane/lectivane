-- Absent on older requests, which continue to use the account preference.
CREATE TABLE IF NOT EXISTS request_mail (
    request_id INTEGER PRIMARY KEY REFERENCES requests(id) ON DELETE CASCADE,
    wanted INTEGER NOT NULL CHECK(wanted IN (0,1)),
    address_digest TEXT NOT NULL
);
