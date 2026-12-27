CREATE TABLE profile_avatars (
    user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    avatar TEXT NOT NULL,
    photo BLOB CHECK(photo IS NULL OR length(photo) <= 65536)
);
CREATE UNIQUE INDEX profile_photo_key ON profile_avatars(avatar) WHERE photo IS NOT NULL;
