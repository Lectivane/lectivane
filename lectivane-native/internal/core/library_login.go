package core

import (
	"context"
	"database/sql"
	"errors"
	"html"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Never authenticate through OPDS, a service account, or an address supplied
// by the login form. Only the operator's configured Web server is eligible.
func loginServer(c M) string {
	raw := first(str(c, "loginURL"), str(c, "url"))
	base, err := baseURL(raw, true)
	if err != nil {
		return ""
	}
	u, _ := webURL(base)
	if u.Scheme != "https" && u.Hostname() != "localhost" && !net.ParseIP(u.Hostname()).IsLoopback() {
		return ""
	}
	for _, suffix := range []string{"/api/v1/opds/catalog", "/api/v1/opds", "/opds/new", "/opds"} {
		base = strings.TrimSuffix(base, suffix)
	}
	return base
}
func supportsLogin(id string) bool {
	return among(id, "grimmory", "bookorbit", "calibre", "kavita", "komga", "jellyfin", "audiobookshelf")
}
func libraryProvider(id string, c M) bool {
	return supportsLogin(connector(id)) && libraryID(id) && (enabled(c, id) || yes(c["accountsOnly"])) && yes(c["allowLogin"]) && loginServer(c) != ""
}
func (a *App) loginChoices(configs map[string]M) []M {
	var out []M
	if a.cfg.Offline {
		return out
	}
	if configs == nil {
		configs = map[string]M{}
		rows, _ := a.query(a.ctx, "SELECT id,config FROM services")
		for _, row := range rows {
			configs[str(row, "id")] = decode(row["config"])
		}
	}
	for _, id := range libraryKeys(configs) {
		c := configs[id]
		if libraryProvider(id, c) {
			out = append(out, M{"id": id, "name": libraryName(id, c)})
		}
	}
	return out
}

var calibreProfile = regexp.MustCompile(`(?is)<a\b[^>]*\bid=["']top_user["'][^>]*href=["'][^"']*/me["'][^>]*>(.*?)</a>`)
var profileTags = regexp.MustCompile(`<[^>]*>`)
var calibreSubject = regexp.MustCompile(`(?i)\bid=["'](?:config_delete_kobo_token|btndeluser)["']\s+data-value=["']([1-9]\d*)["']`)
var calibreAdminSubject = regexp.MustCompile(`(?i)\bid=["\x27](?:get_user_tags|get_user_column_values)["\x27][^>]*\bdata-id=["\x27]([1-9]\d*)["\x27]`)
var subjectPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

func (a *App) remoteSubject(ctx context.Context, id, base, name, password string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var profile M
	payload := M{"username": name, "password": password}
	switch id {
	case "grimmory", "bookorbit":
		endpoint, auth, err := a.webLogin(ctx, id, base, payload)
		if err != nil {
			return "", err
		}
		path := "/users/me"
		if id == "bookorbit" {
			path = "/auth/me"
		}
		if _, e := a.fetch(ctx, endpoint+path, auth, nil, &profile); e != nil {
			return "", e
		}
	case "audiobookshelf":
		p, _, e := a.audioWebLogin(ctx, base, name, password)
		if e != nil {
			return "", e
		}
		return str(p, "id"), nil
	case "jellyfin":
		s, e := a.jellyLogin(ctx, base, name, password, random())
		if e != nil {
			return "", e
		}
		a.jellyLogout(base, s)
		return s.id, nil
	case "kavita":
		if _, e := a.fetch(ctx, base+"/api/Account/login", nil, payload, &profile); e != nil {
			return "", e
		}
		if str(profile, "token") == "" {
			return "", unauthorized
		}
	case "komga":
		if strings.Contains(name, ":") {
			return "", unauthorized
		}
		if _, e := a.fetch(ctx, base+"/api/v2/users/me", credentials(payload), nil, &profile); e != nil {
			return "", e
		}

	case "calibre":
		cl, err := a.calibreSession(ctx, combine(payload, M{"url": base}))
		if err != nil {
			return "", err
		}
		page, _, err := request(ctx, cl, base+"/me", nil, nil)
		if err != nil {
			return "", err
		}
		match := calibreSubject.FindSubmatch(page)
		if match == nil {
			match = calibreAdminSubject.FindSubmatch(page)
		}
		account := calibreProfile.FindSubmatch(page)
		if match == nil || account == nil || !strings.EqualFold(name, strings.TrimSpace(html.UnescapeString(profileTags.ReplaceAllString(string(account[1]), "")))) {
			return "", unauthorized
		}
		return string(match[1]), nil
	default:
		return "", forbidden
	}
	if p := obj(profile["data"]); len(p) > 0 {
		profile = p
	}
	if p := obj(profile["user"]); len(p) > 0 {
		profile = p
	}
	subject := str(profile, "id")
	if !subjectPattern.MatchString(subject) || subject == "0" || yes(profile["disabled"]) || yes(profile["isDisabled"]) || profile["enabled"] == false || profile["active"] == false || profile["isActive"] == false || yes(profile["requires2FA"]) {
		return "", unauthorized
	}
	if !strings.EqualFold(name, str(profile, "username")) && !strings.EqualFold(name, str(profile, "email")) {
		return "", unauthorized
	}
	return subject, nil
}

// A name is a routing hint, never proof of identity. Resolve against known
// accounts locally. Do not probe a directory or try another server on error.
type loginBinding struct {
	provider, server, subject string
}

var loginDenied = fail{401, "Identifiant ou mot de passe incorrect."}

func (a *App) resolveLogin(ctx context.Context, name string) (loginBinding, error) {
	var target loginBinding
	rows, err := a.db.QueryContext(ctx, `SELECT u.enabled,coalesce(l.provider,''),coalesce(l.server,''),coalesce(l.subject,'')
		FROM users u LEFT JOIN library_accounts l ON l.user_id=u.id
		WHERE (l.user_id IS NULL AND u.name=?1) OR (l.provider NOT LIKE 'plex-%' AND l.login_name=?1 COLLATE NOCASE) LIMIT 2`, name)
	if err != nil {
		return target, err
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var active bool
		if err = rows.Scan(&active, &target.provider, &target.server, &target.subject); err != nil {
			return loginBinding{}, err
		}
		// Inactive homonyms also prevent automatic password forwarding.
		if found || !active {
			return loginBinding{}, loginDenied
		}
		found = true
	}
	if err = rows.Err(); err != nil {
		return loginBinding{}, err
	}
	if target.provider == "" && !accountPattern.MatchString(name) {
		return loginBinding{}, loginDenied
	}
	return target, nil
}

func (a *App) libraryLogin(ctx context.Context, w http.ResponseWriter, u user, in input) error {
	return a.boundLibraryLogin(ctx, w, u, in, nil)
}

func (a *App) boundLibraryLogin(ctx context.Context, w http.ResponseWriter, u user, in input, expected *loginBinding) error {
	id, name := in.LoginProvider, strings.TrimSpace(in.Name)
	if u.ID != 0 || u.Proxy || a.cfg.Offline || !libraryID(id) || len(name) < 1 || len(name) > 254 || in.Password == "" || len(in.Password) > 1024 {
		return forbidden
	}
	c := a.config(id)
	if !libraryProvider(id, c) {
		return forbidden
	}
	base := loginServer(c)
	if expected != nil && (id != expected.provider || base != expected.server) {
		return loginDenied
	}
	subject, err := a.remoteSubject(ctx, connector(id), base, name, in.Password)
	if err != nil {
		if safeError(err) == "HTTP 429" {
			return slowDown
		}
		return fail{401, "Connexion refusée. Utilisez votre compte Web de la bibliothèque. Si vous utilisez un fournisseur d’identité, choisissez OpenID Connect."}
	}
	if expected != nil && subject != expected.subject {
		return loginDenied
	}
	key := random()
	var pending bool
	err = a.write(ctx, func(tx *sql.Tx) error {
		var raw string
		if e := tx.QueryRow("SELECT config FROM services WHERE id=? AND EXISTS(SELECT 1 FROM users WHERE admin=1 AND enabled=1)", id).Scan(&raw); e != nil || !libraryProvider(id, decode(raw)) || loginServer(decode(raw)) != base {
			return forbidden
		}
		var uid int64
		var active, blocked bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM manager_links WHERE server=?1 AND base=?2 AND subject=?3 UNION ALL SELECT 1 FROM community_servers s JOIN users m ON m.id=s.manager WHERE s.id=?1 AND (s.retired OR NOT s.approved OR NOT m.enabled))`, id, base, subject).Scan(&blocked); err != nil || blocked {
			return loginDenied
		}
		e := tx.QueryRow(`SELECT u.id,u.enabled FROM library_accounts i JOIN users u ON u.id=i.user_id
   WHERE i.provider=? AND i.server=? AND i.subject=?`, id, base, subject).Scan(&uid, &active)
		if errors.Is(e, sql.ErrNoRows) {
			if expected != nil || yes(decode(raw)["onlyImported"]) {
				return fail{403, "Ce compte doit d’abord être ajouté par un administrateur Lectivane."}
			}
			uid, e = createLibraryReader(tx, id, base, subject, name)
			if e != nil {
				return e
			}
		} else if e != nil {
			return e
		} else if !active {
			return forbidden
		} else if expected == nil {
			// A successful explicit login can establish a legacy binding after
			// an upgrade or update a renamed login for the same remote subject.
			if _, e = tx.Exec("UPDATE library_accounts SET login_name=? WHERE user_id=? AND login_name<>?", name, uid, name); e != nil {
				return e
			}
		}
		pending, e = startLogin(tx, uid, key, 12*time.Hour, in.SessionOnly, false)
		return e
	})
	if err == nil {
		a.loginCookie(w, key, in.SessionOnly, pending)
	}
	return err
}
