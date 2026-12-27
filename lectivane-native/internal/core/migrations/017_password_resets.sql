CREATE TABLE password_resets (
  user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  token_hash TEXT NOT NULL, expires INTEGER NOT NULL
);

-- Also consume the one-time code on an administrator's manual reset.
CREATE TRIGGER invalidate_reset_account AFTER UPDATE OF password, name, enabled ON users
WHEN NEW.password <> OLD.password OR NEW.name COLLATE BINARY <> OLD.name OR NEW.enabled <> OLD.enabled
BEGIN
  DELETE FROM password_resets WHERE user_id = OLD.id;
END;
CREATE TRIGGER invalidate_reset_recipient AFTER DELETE ON recipients
BEGIN
  DELETE FROM password_resets WHERE user_id = OLD.user_id;
END;
CREATE TRIGGER invalidate_reset_address AFTER UPDATE OF address ON recipients
WHEN NEW.address <> OLD.address
BEGIN
  DELETE FROM password_resets WHERE user_id = OLD.user_id;
END;
