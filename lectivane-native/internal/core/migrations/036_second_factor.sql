-- Secrets, recovery hashes and key material belong to the Lectivane account.
CREATE TABLE user_totp (
 user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 secret TEXT NOT NULL, last_step INTEGER NOT NULL
);
CREATE TABLE key_handles (
 user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 handle TEXT NOT NULL UNIQUE
);
CREATE TABLE user_passkeys (
 credential_id BLOB PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 rp TEXT NOT NULL, label TEXT NOT NULL, credential TEXT NOT NULL, created INTEGER NOT NULL
);
CREATE INDEX passkeys_user ON user_passkeys(user_id);
CREATE TABLE recovery_codes (
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 code_hash TEXT NOT NULL, PRIMARY KEY(user_id,code_hash)
);
-- A pending token uses the mfa: namespace, which cannot match an authenticated
-- cookie digest. Session deletion also cancels all outstanding verifications.
CREATE TABLE mfa_pending (
 token TEXT PRIMARY KEY REFERENCES sessions(token) ON DELETE CASCADE,
 remember INTEGER NOT NULL, original_expiry INTEGER NOT NULL
);
CREATE TABLE mfa_setup (
 token TEXT PRIMARY KEY REFERENCES sessions(token) ON DELETE CASCADE,
 expires INTEGER NOT NULL, secret TEXT NOT NULL DEFAULT ''
);
CREATE TABLE mfa_webauthn (
 token TEXT PRIMARY KEY REFERENCES sessions(token) ON DELETE CASCADE,
 origin TEXT NOT NULL, mode INTEGER NOT NULL, data TEXT NOT NULL, expires INTEGER NOT NULL
);
CREATE TRIGGER invalidate_factor_setup AFTER UPDATE OF password, enabled ON users
WHEN NEW.password <> OLD.password OR NEW.enabled <> OLD.enabled
BEGIN
 DELETE FROM sessions WHERE user_id=OLD.id AND token LIKE 'mfa:%';
 DELETE FROM mfa_setup WHERE token IN (SELECT token FROM sessions WHERE user_id=OLD.id);
 DELETE FROM mfa_webauthn WHERE token IN (SELECT token FROM sessions WHERE user_id=OLD.id);
END;
