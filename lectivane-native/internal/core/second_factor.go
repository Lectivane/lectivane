package core

import (
	"crypto/rand"
	"database/sql"
	"encoding/base32"
	"encoding/json"
	"image/png"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/pquerna/otp/totp"
)

const hasFactor = "SELECT EXISTS(SELECT 1 FROM user_totp WHERE user_id=?) OR EXISTS(SELECT 1 FROM user_passkeys WHERE user_id=?)"
const pendingCookie = cookie + "_mfa"
const challengeLife = 5 * time.Minute

var invalidFactor = fail{401, "Code refusé ou expiré. Vérifiez le code et l’heure de votre appareil."}

// Preserve the primary login's provider, lifetime and remember-me setting.
// A pending challenge is never valid as a session, even if its cookie is copied.
func startLogin(tx *sql.Tx, id int64, key string, lifetime time.Duration, sessionOnly, oidc bool) (bool, error) {
	var pending bool
	if err := tx.QueryRow(hasFactor, id, id).Scan(&pending); err != nil {
		return false, err
	}
	hash, expires := digest(key), time.Now().Add(lifetime).UnixMilli()
	until := expires
	if pending {
		hash = "mfa:" + hash
		until = time.Now().Add(challengeLife).UnixMilli()
	}
	if _, err := tx.Exec("INSERT INTO sessions VALUES(?,?,?)", hash, id, until); err != nil {
		return false, err
	}
	if oidc {
		if _, err := tx.Exec("INSERT INTO oidc_sessions VALUES(?)", hash); err != nil {
			return false, err
		}
	}
	if pending {
		if _, err := tx.Exec("INSERT INTO mfa_pending VALUES(?,?,?)", hash, !sessionOnly, expires); err != nil {
			return false, err
		}
	}
	return pending, nil
}
func (a *App) loginCookie(w http.ResponseWriter, key string, sessionOnly, pending bool) {
	if !pending {
		a.session(w, key, sessionOnly)
		return
	}
	w.Header().Set("X-Lectivane-MFA", "required")
	a.challengeCookie(w, key, int(challengeLife.Seconds()))
}
func (a *App) challengeCookie(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: pendingCookie, Value: value, Path: "/api/security", Secure: a.cfg.Secure, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: age})
}

type secondFactorRequest struct {
	Code       string          `json:"code"`
	Password   string          `json:"password"`
	Credential json.RawMessage `json:"credential"`
	Key        string          `json:"key"`
	Label      string          `json:"label"`
}

func (a *App) securityAction(w http.ResponseWriter, r *http.Request) {
	op := chi.URLParam(r, "action")
	var req secondFactorRequest
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 96<<10))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil {
		problem(w, invalid)
		return
	}
	pending := strings.HasPrefix(op, "login-")
	current := token(r)
	if pending {
		c, e := r.Cookie(pendingCookie)
		if e != nil || len(c.Value) != 64 {
			problem(w, unauthorized)
			return
		}
		current = "mfa:" + digest(c.Value)
	} else if current == "" || r.Header.Get("X-Lectivane-Proxy") != "" {
		problem(w, unauthorized)
		return
	}
	if op != "status" && op != "login-info" {
		if !a.rate(r, "mfa", 36, 5*time.Minute) {
			problem(w, slowDown)
			return
		}
		if among(op, "login-finish", "unlock", "totp-save") && !a.rate(r, "mfa:"+current, 8, 5*time.Minute) {
			problem(w, slowDown)
			return
		}
	}
	ctx := r.Context()
	// Slow password hashing must not block other writes. Compare the snapshot
	// again inside the transaction before granting access to the settings.
	var verified string
	if op == "unlock" && req.Password != "" {
		select {
		case a.hashSlots <- struct{}{}:
			defer func() { <-a.hashSlots }()
		default:
			problem(w, slowDown)
			return
		}
		if a.db.QueryRowContext(ctx, "SELECT u.password FROM users u JOIN sessions s ON s.user_id=u.id WHERE s.token=? AND s.expires>? AND u.enabled=1", current, now()).Scan(&verified) != nil || !verify(req.Password, verified) {
			problem(w, invalidFactor)
			return
		}
	}
	var key string
	var remember bool
	var actor int64
	out := M{"ok": true}
	err := a.write(ctx, func(tx *sql.Tx) error {
		var id, expiry int64
		var name, stored string
		var oidc, library, hasOTP bool
		var num, remaining int
		if e := tx.QueryRow(`SELECT u.id,u.name,u.password,s.expires,
  EXISTS(SELECT 1 FROM oidc_sessions WHERE token=s.token),
  EXISTS(SELECT 1 FROM library_accounts WHERE user_id=u.id),
  EXISTS(SELECT 1 FROM user_totp WHERE user_id=u.id),
  (SELECT count(*) FROM user_passkeys WHERE user_id=u.id),
  (SELECT count(*) FROM recovery_codes WHERE user_id=u.id)
  FROM users u JOIN sessions s ON u.id=s.user_id WHERE s.token=? AND s.expires>? AND u.enabled=1`, current, now()).Scan(&id, &name, &stored, &expiry, &oidc, &library, &hasOTP, &num, &remaining); e != nil {
			return unauthorized
		}
		actor = id
		active := hasOTP || num > 0
		if pending && !active {
			return unauthorized
		}
		if op == "login-info" || op == "status" {
			out["totp"], out["active"], out["codes"], out["external"] = hasOTP, active, remaining, oidc || library
			origin, rp := a.keyOrigin(r)
			out["web"] = origin != ""
			var usable int
			if err := tx.QueryRow("SELECT count(*) FROM user_passkeys WHERE user_id=? AND rp=?", id, rp).Scan(&usable); err != nil {
				return err
			}
			out["passkey"] = usable > 0
			if pending {
				return nil
			}
			rows, e := tx.Query("SELECT rowid,label,rp FROM user_passkeys WHERE user_id=? ORDER BY created", id)
			if e != nil {
				return e
			}
			defer rows.Close()
			keys := []M{}
			for rows.Next() {
				var k int64
				var label, domain string
				if e = rows.Scan(&k, &label, &domain); e != nil {
					return e
				}
				keys = append(keys, M{"id": text(k), "label": label, "rp": domain})
			}
			out["keys"] = keys
			return rows.Err()
		}
		if op == "login-key" || op == "unlock-key" {
			if !active {
				return forbidden
			}
			return a.beginKey(tx, r, current, id, name, false, out)
		}
		if op == "login-finish" || op == "unlock" {
			if active {
				if len(req.Credential) > 0 {
					if err := a.finishKey(tx, r, current, id, name, false, req); err != nil {
						return err
					}
				} else if err := checkCode(tx, id, req.Code); err != nil {
					return err
				}
			} else if library || oidc {
				ttl := week
				if library {
					ttl = 12 * time.Hour
				}
				if time.Now().Add(ttl-challengeLife).UnixMilli() > expiry {
					return bad("Reconnectez-vous avant de configurer la double authentification.")
				}
			} else if verified == "" || !equal(verified, stored) {
				return invalidFactor
			}
			if pending {
				if tx.QueryRow("SELECT remember,original_expiry FROM mfa_pending WHERE token=?", current).Scan(&remember, &expiry) != nil || expiry <= now() {
					return unauthorized
				}
				if _, err := tx.Exec("DELETE FROM sessions WHERE token=?", current); err != nil {
					return err
				}
				key = random()
				if _, err := tx.Exec("INSERT INTO sessions VALUES(?,?,?)", digest(key), id, expiry); err != nil {
					return err
				}
				if oidc {
					_, e := tx.Exec("INSERT INTO oidc_sessions VALUES(?)", digest(key))
					return e
				}
				return nil
			}
			_, e := tx.Exec("INSERT OR REPLACE INTO mfa_setup(token,expires) VALUES(?,?)", current, time.Now().Add(3*time.Minute).UnixMilli())
			return e
		}
		var secret string
		if tx.QueryRow("SELECT secret FROM mfa_setup WHERE token=? AND expires>?", current, now()).Scan(&secret) != nil {
			return fail{403, "Confirmez à nouveau votre identité."}
		}
		switch op {
		case "totp-start":
			if hasOTP {
				return forbidden
			}
			k, err := totp.Generate(totp.GenerateOpts{Issuer: "Lectivane", AccountName: name, SecretSize: 20})
			if err != nil {
				return err
			}
			out["secret"] = k.Secret()
			_, err = tx.Exec("UPDATE mfa_setup SET secret=? WHERE token=?", k.Secret(), current)
			return err
		case "totp-save":
			if hasOTP || secret == "" {
				return forbidden
			}
			step, valid := otpStep(req.Code, secret, -1)
			if !valid {
				return invalidFactor
			}
			if _, err := tx.Exec("INSERT INTO user_totp VALUES(?,?,?)", id, secret, step); err != nil {
				return err
			}
		case "register-key":
			if num >= 5 {
				return bad("Vous avez déjà cinq clés d’accès.")
			}
			return a.beginKey(tx, r, current, id, name, true, out)
		case "save-key":
			if num >= 5 {
				return forbidden
			}
			if err := a.finishKey(tx, r, current, id, name, true, req); err != nil {
				return err
			}
		case "remove-key":
			if num == 0 {
				return forbidden
			}
			res, e := tx.Exec("DELETE FROM user_passkeys WHERE user_id=? AND rowid=?", id, req.Key)
			if e != nil {
				return e
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return invalid
			}
		case "remove-totp":
			if !hasOTP {
				return forbidden
			}
			if _, e := tx.Exec("DELETE FROM user_totp WHERE user_id=?", id); e != nil {
				return e
			}
		case "renew":
			if !active {
				return forbidden
			}
		default:
			return invalid
		}
		if !active || op == "renew" {
			codes, e := newBackupCodes(tx, id)
			if e != nil {
				return e
			}
			out["recovery"] = codes
		} else if (op == "remove-totp" && num == 0) || (op == "remove-key" && num == 1 && !hasOTP) {
			if _, e := tx.Exec("DELETE FROM recovery_codes WHERE user_id=?", id); e != nil {
				return e
			}
		}
		// Existing sessions and any other enrollment attempts lose access.
		if _, e := tx.Exec("DELETE FROM sessions WHERE user_id=? AND token<>?", id, current); e != nil {
			return e
		}
		if _, e := tx.Exec("DELETE FROM mfa_setup WHERE token=?", current); e != nil {
			return e
		}
		if _, e := tx.Exec("DELETE FROM mfa_webauthn WHERE token=?", current); e != nil {
			return e
		}
		_, e := tx.Exec("DELETE FROM password_resets WHERE user_id=?", id)
		return e
	})
	if err != nil {
		problem(w, err)
		return
	}
	if key != "" {
		a.challengeCookie(w, "", -1)
		a.session(w, key, !remember)
	}
	if !pending && r.URL.Query().Get("view") == "panel" && (op == "status" || op == "totp-start" || out["recovery"] != nil) {
		p := panel{lang: a.interfaceLanguage(ctx, user{ID: actor})}
		switch op {
		case "status":
			out = p.factorStatus(out, r.URL.Query().Get("keys") == "1", r.Host)
		case "totp-start":
			out = p.factorSetup(str(out, "secret"))
		default:
			out = p.factorRecovery(out["recovery"].([]string))
		}
	}
	send(w, http.StatusOK, out)
}
func otpStep(input, secret string, last int64) (int64, bool) {
	input = strings.TrimSpace(input)
	if len(input) != 6 {
		return 0, false
	}
	step := time.Now().Unix() / 30
	for _, delta := range []int64{0, -1, 1} {
		at := step + delta
		if at <= last {
			continue
		}
		code, e := totp.GenerateCode(secret, time.Unix(at*30, 0))
		if e == nil && equal(input, code) {
			return at, true
		}
	}
	return 0, false
}
func checkCode(tx *sql.Tx, id int64, code string) error {
	code = strings.TrimSpace(code)
	if len(code) == 6 {
		var secret string
		var last int64
		if tx.QueryRow("SELECT secret,last_step FROM user_totp WHERE user_id=?", id).Scan(&secret, &last) != nil {
			return invalidFactor
		}
		step, ok := otpStep(code, secret, last)
		if !ok {
			return invalidFactor
		}
		_, e := tx.Exec("UPDATE user_totp SET last_step=? WHERE user_id=?", step, id)
		return e
	}
	norm := strings.ToUpper(strings.ReplaceAll(code, "-", ""))
	if len(norm) != 16 {
		return invalidFactor
	}
	res, e := tx.Exec("DELETE FROM recovery_codes WHERE user_id=? AND code_hash=?", id, digest(norm))
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return invalidFactor
	}
	return nil
}
func newBackupCodes(tx *sql.Tx, id int64) ([]string, error) {
	if _, e := tx.Exec("DELETE FROM recovery_codes WHERE user_id=?", id); e != nil {
		return nil, e
	}
	codes := []string{}
	for range 8 {
		raw := rand.Text()[:16]
		if _, e := tx.Exec("INSERT INTO recovery_codes VALUES(?,?)", id, digest(raw)); e != nil {
			return nil, e
		}
		codes = append(codes, raw[:4]+"-"+raw[4:8]+"-"+raw[8:12]+"-"+raw[12:])
	}
	return codes, nil
}
func (a *App) setupQR(w http.ResponseWriter, r *http.Request) {
	var name, secret string
	err := a.db.QueryRowContext(r.Context(), `SELECT u.name,e.secret FROM mfa_setup e JOIN sessions s ON s.token=e.token JOIN users u ON u.id=s.user_id
 WHERE e.token=? AND e.expires>? AND s.expires>? AND u.enabled=1`, token(r), now(), now()).Scan(&name, &secret)
	if err != nil || secret == "" {
		problem(w, forbidden)
		return
	}
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil || len(raw) != 20 {
		problem(w, forbidden)
		return
	}
	k, err := totp.Generate(totp.GenerateOpts{Issuer: "Lectivane", AccountName: name, Secret: raw})
	if err != nil {
		problem(w, forbidden)
		return
	}
	img, err := k.Image(240, 240)
	if err != nil {
		problem(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	_ = png.Encode(w, img)
}
