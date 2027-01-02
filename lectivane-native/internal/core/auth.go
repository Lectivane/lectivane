package core

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"

	"golang.org/x/crypto/scrypt"
)

const cookie = "lectivane_native"
const week = 7 * 24 * time.Hour

var accountPattern = regexp.MustCompile(`^[\p{L}\d._@ -]{2,50}$`)

type user struct {
	Library string `json:"libraryProvider,omitempty"`
	Role    string `json:"role,omitempty"`
	ID      int64  `json:"id"`
	Admin   int    `json:"admin"`
	Name    string `json:"name"`
	Proxy   bool   `json:"proxy"`
	OIDC    int    `json:"oidcSession"`
	Managed *int   `json:"oidcManaged"`
}

func random() string             { var key [32]byte; rand.Read(key[:]); return hex.EncodeToString(key[:]) }
func digest(value string) string { b := sha256.Sum256([]byte(value)); return hex.EncodeToString(b[:]) }
func equal(a, b string) bool     { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func password(value, salt string) (string, error) {
	n := len(utf16.Encode([]rune(value)))
	if n < 10 || n > 256 {
		return "", fail{400, "Utilisez entre 10 et 256 caractères pour le mot de passe."}
	}
	raw, err := scrypt.Key([]byte(value), []byte(salt), 32768, 8, 3, 64)
	if err != nil {
		return "", err
	}
	return salt + ":" + hex.EncodeToString(raw), nil
}
func verify(value, encoded string) bool {
	salt, _, _ := strings.Cut(encoded, ":")
	hash, err := password(value, salt)
	return err == nil && equal(hash, encoded)
}
func token(r *http.Request) string {
	c, err := r.Cookie(cookie)
	if err != nil || len(c.Value) != 64 {
		return ""
	}
	return digest(c.Value)
}
func (a *App) session(w http.ResponseWriter, key string, sessionOnly bool) {
	age := int(week.Seconds())
	if key == "" {
		age = -1
	} else if sessionOnly {
		age = 0
	}
	http.SetCookie(w, &http.Cookie{Name: cookie, Value: key, Path: "/", MaxAge: age, Secure: a.cfg.Secure, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}
func (a *App) identity(r *http.Request) (user, error) {
	var u user
	var err error
	if header := r.Header.Get("X-Lectivane-Proxy"); header != "" && a.cfg.Proxy != "" {
		if !equal(digest(header), digest(a.cfg.Proxy)) {
			return u, forbidden
		}
		u.Proxy = true
		err = a.db.QueryRowContext(r.Context(), `SELECT id,name,admin FROM users WHERE name=? AND enabled=1 AND id NOT IN(SELECT user_id FROM oidc_identities WHERE managed=1) AND id NOT IN (SELECT user_id FROM library_accounts)`, strings.TrimSpace(r.Header.Get("X-Lectivane-User"))).Scan(&u.ID, &u.Name, &u.Admin)
		if errors.Is(err, sql.ErrNoRows) {
			var first bool
			if e := a.db.QueryRowContext(r.Context(), "SELECT NOT EXISTS(SELECT 1 FROM users)").Scan(&first); e != nil {
				return u, e
			}
			if first {
				return user{}, nil
			}
			return u, forbidden
		}
		if err == nil {
			// A proxy assertion alone cannot satisfy an enrolled second factor.
			var active bool
			if e := a.db.QueryRowContext(r.Context(), hasFactor, u.ID, u.ID).Scan(&active); e != nil || active {
				return user{}, forbidden
			}
		}
		return a.role(r.Context(), u, err)
	}
	t := token(r)
	if t == "" {
		return u, nil
	}
	err = a.db.QueryRowContext(r.Context(), `SELECT u.id,u.name,u.admin,EXISTS(SELECT 1 FROM oidc_sessions WHERE token=s.token),i.managed,coalesce(l.provider,'') FROM sessions s JOIN users u ON u.id=s.user_id LEFT JOIN oidc_identities i ON i.user_id=u.id LEFT JOIN library_accounts l ON l.user_id=u.id WHERE s.token=? AND s.expires>? AND u.enabled=1`, t, time.Now().UnixMilli()).Scan(&u.ID, &u.Name, &u.Admin, &u.OIDC, &u.Managed, &u.Library)
	if errors.Is(err, sql.ErrNoRows) {
		return user{}, nil
	}
	return a.role(r.Context(), u, err)
}

func (a *App) account(ctx context.Context, w http.ResponseWriter, u user, op string, in input) error {
	quota := 3
	if op == "users" {
		if u.Admin != 1 && (u.Role != "manager" || in.Admin) {
			return forbidden
		}
		if (in.ManagerQuota != nil || in.DirectLibraryAdd != nil) && (!in.Admin || a.ownerID.Load() == 0 || u.ID != a.ownerID.Load()) {
			return forbidden
		}
		if in.ManagerQuota != nil {
			quota = *in.ManagerQuota
			if quota < 0 || quota > 50 {
				return bad("Choisissez une limite de 0 à 50 connexions.")
			}
		}
	} else if u.Proxy {
		return forbidden
	}
	name := strings.TrimSpace(in.Name)
	if !accountPattern.MatchString(name) {
		return fail{400, "Choisissez un identifiant de 2 à 50 caractères."}
	}
	if op == "setup" && a.cfg.Setup != "" && !equal(digest(in.Token), digest(a.cfg.Setup)) {
		return fail{403, "Code d’installation incorrect."}
	}
	var id int64
	var stored string
	var enabled bool
	var err error
	if op == "login" {
		err = a.db.QueryRowContext(ctx, "SELECT id,password,enabled FROM users WHERE name=?", name).Scan(&id, &stored, &enabled)
		if errors.Is(err, sql.ErrNoRows) {
			stored = random() + ":" + random() + random()
		} else if err != nil {
			return err
		}
		if !verify(in.Password, stored) || !enabled {
			return fail{401, "Identifiant ou mot de passe incorrect."}
		}
	} else {
		stored, err = password(in.Password, random())
		if err != nil {
			return err
		}
	}
	key := random()
	var pending bool
	if op == "setup" {
		// Publish the ID only after the account, owner and session commit.
		a.setupMu.Lock()
		defer a.setupMu.Unlock()
	}
	err = a.write(ctx, func(tx *sql.Tx) error {
		if op == "login" {
			var ok bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE id=? AND password=? AND enabled=1 AND name=?)", id, stored, name).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return unauthorized
			}
		} else {
			var exists bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE name=? OR ?)", name, op == "setup").Scan(&exists); err != nil {
				return err
			}
			if exists {
				return fail{409, "Ce compte existe déjà ou le premier compte a été créé."}
			}
			if op == "users" && u.Role == "manager" && !managerActive(tx, u.ID) {
				return forbidden
			}
			err := tx.QueryRow(insertAccount+" RETURNING id", name, stored, op == "setup" || in.Admin && a.ownerID.Load() == 0).Scan(&id)
			if err != nil {
				return err
			}
			if op == "setup" {
				if err = bindOwner(tx, id, name); err != nil {
					return err
				}
			}
			if op == "users" {
				if in.Admin && a.ownerID.Load() != 0 {
					if u.ID != a.ownerID.Load() {
						return forbidden
					}
					if _, err = tx.Exec("INSERT INTO community_managers(user_id,quota,direct_library_add) VALUES(?,?,?)", id, quota, in.DirectLibraryAdd != nil && *in.DirectLibraryAdd); err != nil {
						return err
					}
					action := "Administrateur créé"
					if in.DirectLibraryAdd != nil && *in.DirectLibraryAdd {
						action = "Administrateur créé avec ajout direct de bibliothèques"
					}
					if err = logEvent(tx, u.ID, action, text(id)); err != nil {
						return err
					}
				}
				if !in.Admin && a.ownerID.Load() != 0 {
					if err = logEvent(tx, u.ID, "Lecteur local créé", text(id)); err != nil {
						return err
					}
				}
				rules := M{"book": first(in.BookRule, "request"), "audio": first(in.AudioRule, "request")}
				if in.MangaRule != "" {
					rules["manga"] = in.MangaRule
				}
				if in.BDRule != "" {
					rules["bd"] = in.BDRule
				}
				if !validApprovals(rules) {
					return invalid
				}
				_, err = tx.Exec("INSERT INTO policies(user_id,rules,daily) VALUES(?,?,0)", id, encoded(rules))
				return err
			}
		}
		pending, err = startLogin(tx, id, key, week, in.SessionOnly, false)
		return err
	})
	if err == nil && op != "users" {
		if op == "setup" {
			a.ownerID.Store(id)
		}
		a.loginCookie(w, key, in.SessionOnly, pending)
	}
	return err
}
