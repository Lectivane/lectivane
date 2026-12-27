package core

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	wa "github.com/go-webauthn/webauthn/webauthn"
)

// An RP is pinned to the owner's deployment URL, never to a forwarded host.
// Allow localhost for local development (IP addresses are not WebAuthn RP IDs).
func (a *App) keyOrigin(r *http.Request) (string, string) {
	origin := strings.TrimSuffix(r.Header.Get("Origin"), "/")
	u, e := url.Parse(origin)
	if e != nil || u.Hostname() == "" || u.User != nil || !strings.EqualFold(u.Host, r.Host) || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", ""
	}
	if u.Hostname() == "localhost" && (u.Scheme == "http" || u.Scheme == "https") {
		return origin, "localhost"
	}
	if u.Scheme != "https" || a.cfg.Defaults.publicURL == "" || !strings.EqualFold(origin, a.cfg.Defaults.publicURL) {
		return "", ""
	}
	return origin, strings.ToLower(u.Hostname())
}

type keyUser struct {
	name        string
	handle      []byte
	credentials []wa.Credential
}

func (u keyUser) WebAuthnID() []byte                   { return u.handle }
func (u keyUser) WebAuthnName() string                 { return u.name }
func (u keyUser) WebAuthnDisplayName() string          { return u.name }
func (u keyUser) WebAuthnCredentials() []wa.Credential { return u.credentials }
func (a *App) keyContext(tx *sql.Tx, r *http.Request, id int64, name string) (*wa.WebAuthn, keyUser, string, error) {
	origin, rp := a.keyOrigin(r)
	u := keyUser{name: name}
	if rp == "" {
		return nil, u, "", forbidden
	}
	// Stable, opaque, independent of user names and of every other instance.
	var handle string
	if _, e := tx.Exec("INSERT OR IGNORE INTO key_handles(user_id,handle) VALUES(?,?)", id, random()); e != nil {
		return nil, u, "", e
	}
	if e := tx.QueryRow("SELECT handle FROM key_handles WHERE user_id=?", id).Scan(&handle); e != nil {
		return nil, u, "", e
	}
	u.handle = []byte(handle)
	auth, e := wa.New(&wa.Config{RPID: rp, RPDisplayName: "Lectivane", RPOrigins: []string{origin}, AuthenticatorSelection: protocol.AuthenticatorSelection{UserVerification: protocol.VerificationRequired, ResidentKey: protocol.ResidentKeyRequirementPreferred}})
	if e != nil {
		return nil, u, "", e
	}
	rows, e := tx.Query("SELECT credential FROM user_passkeys WHERE user_id=? AND rp=?", id, rp)
	if e != nil {
		return nil, u, "", e
	}
	defer rows.Close()
	for rows.Next() {
		var data string
		var c wa.Credential
		if e = rows.Scan(&data); e != nil {
			return nil, u, "", e
		}
		if e = json.Unmarshal([]byte(data), &c); e != nil {
			return nil, u, "", e
		}
		u.credentials = append(u.credentials, c)
	}
	return auth, u, origin, rows.Err()
}
func (a *App) beginKey(tx *sql.Tx, r *http.Request, token string, id int64, name string, register bool, out M) error {
	auth, u, origin, e := a.keyContext(tx, r, id, name)
	if e != nil {
		return e
	}
	var data *wa.SessionData
	if register {
		var excluded []protocol.CredentialDescriptor
		for i := range u.credentials {
			excluded = append(excluded, u.credentials[i].Descriptor())
		}
		out["options"], data, e = auth.BeginRegistration(u, wa.WithExclusions(excluded))
	} else {
		out["options"], data, e = auth.BeginLogin(u, wa.WithUserVerification(protocol.VerificationRequired))
	}
	if e != nil {
		return invalid
	}
	_, e = tx.Exec("INSERT OR REPLACE INTO mfa_webauthn VALUES(?,?,?,?,?)", token, origin, register, encoded(data), time.Now().Add(2*time.Minute).UnixMilli())
	return e
}
func (a *App) finishKey(tx *sql.Tx, r *http.Request, token string, id int64, name string, register bool, in secondFactorRequest) error {
	auth, u, origin, e := a.keyContext(tx, r, id, name)
	if e != nil {
		return e
	}
	var raw string
	var session wa.SessionData
	if tx.QueryRow("DELETE FROM mfa_webauthn WHERE token=? AND origin=? AND mode=? AND expires>? RETURNING data", token, origin, register, now()).Scan(&raw) != nil || json.Unmarshal([]byte(raw), &session) != nil {
		return invalidFactor
	}
	if register {
		parsed, e := protocol.ParseCredentialCreationResponseBytes(in.Credential)
		if e != nil {
			return invalidFactor
		}
		cred, e := auth.CreateCredential(u, session, parsed)
		if e != nil {
			return invalidFactor
		}
		label := first(limit(strings.TrimSpace(in.Label), 64), "Passkey")
		if _, e = tx.Exec("INSERT INTO user_passkeys VALUES(?,?,?,?,?,?)", cred.ID, id, auth.Config.RPID, label, encoded(cred), now()); e != nil {
			return conflict("Cette clé est déjà enregistrée.")
		}
		return nil
	}
	parsed, e := protocol.ParseCredentialRequestResponseBytes(in.Credential)
	if e != nil {
		return invalidFactor
	}
	cred, e := auth.ValidateLogin(u, session, parsed)
	if e != nil || cred.Authenticator.CloneWarning {
		return invalidFactor
	}
	result, e := tx.Exec("UPDATE user_passkeys SET credential=? WHERE credential_id=? AND user_id=? AND rp=?", encoded(cred), cred.ID, id, auth.Config.RPID)
	if e != nil {
		return e
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return invalidFactor
	}
	return nil
}
