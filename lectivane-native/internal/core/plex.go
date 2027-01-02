package core

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Only plex.tv can issue or check a PIN. No remote address, Plex token or
// shared-server access token from the browser is ever accepted.
const plexIssuer = "https://plex.tv"
const plexCookie = cookie + "_plex"

type plexFlow struct {
	actor                                         int64
	session, device, pin, code, directory, invite string
	expires                                       int64
	sessionOnly                                   bool
	servers                                       map[string]string
}

func (a *App) plexAvailable(ctx context.Context) bool {
	var ok bool
	return !a.cfg.Offline && a.ownerID.Load() != 0 && a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1"+activePlex+")").Scan(&ok) == nil && ok
}
func (a *App) savePlexFlow(w http.ResponseWriter, f plexFlow) (string, error) {
	a.lock.Lock()
	defer a.lock.Unlock()
	if a.plexFlows == nil {
		a.plexFlows = map[string]plexFlow{}
	}
	for k, v := range a.plexFlows {
		if v.expires <= now() {
			delete(a.plexFlows, k)
		}
	}
	if len(a.plexFlows) >= 128 {
		return "", slowDown
	}
	secret, state := random(), random()
	a.plexFlows[digest(secret+":"+state)] = f
	http.SetCookie(w, &http.Cookie{Name: plexCookie, Value: secret, Path: "/api/plex", MaxAge: 300, Secure: a.cfg.Secure, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	return state, nil
}
func (a *App) takePlexFlow(r *http.Request, u user, state string) (plexFlow, error) {
	c, e := r.Cookie(plexCookie)
	if e != nil || len(c.Value) != 64 || len(state) != 64 {
		return plexFlow{}, forbidden
	}
	key := digest(c.Value + ":" + state)
	a.lock.Lock()
	f, ok := a.plexFlows[key]
	delete(a.plexFlows, key)
	a.lock.Unlock()
	if !ok || f.expires <= now() || u.ID != f.actor || !equal(f.session, digest(token(r))) {
		return plexFlow{}, forbidden
	}
	return f, nil
}
func plexHeaders(device string) headers {
	return headers{"Accept": "application/json", "X-Plex-Product": "Lectivane", "X-Plex-Client-Identifier": device}
}
func (a *App) plexStart(w http.ResponseWriter, r *http.Request, u user, b M) (any, error) {
	if a.cfg.Offline || a.ownerID.Load() == 0 || u.Proxy || u.ID == 0 && !a.plexAvailable(r.Context()) || u.ID != 0 && !among(u.Role, "owner", "manager") {
		return nil, forbidden
	}
	// Never let an anonymous visitor name a server or send an unsolicited request.
	if yes(b["ask"]) || str(b, "source") != "" {
		return nil, forbidden
	}
	f := plexFlow{actor: u.ID, session: digest(token(r)), sessionOnly: yes(b["sessionOnly"]), directory: str(b, "directory"), expires: now() + 300000}
	if f.directory != "" {
		if _, _, err := a.plexDirectoryServer(r.Context(), u, f.directory); err != nil {
			return nil, err
		}
	}
	if secret := str(b, "invite"); secret != "" {
		if u.ID != 0 || len(secret) != 64 {
			return nil, forbidden
		}
		f.invite = digest(secret)
	}
	device, e := r.Cookie(plexCookie + "_device")
	if e == nil && len(device.Value) == 64 && subjectPattern.MatchString(device.Value) {
		f.device = digest("Lectivane:plex:" + device.Value)
	} else {
		v := random()
		f.device = digest("Lectivane:plex:" + v)
		http.SetCookie(w, &http.Cookie{Name: plexCookie + "_device", Value: v, Path: "/api/plex", MaxAge: 31536000, HttpOnly: true, Secure: a.cfg.Secure, SameSite: http.SameSiteStrictMode})
	}
	var pin struct {
		ID   int64
		Code string
	}
	if _, err := a.fetch(r.Context(), plexIssuer+"/api/v2/pins?strong=true", plexHeaders(f.device), M{}, &pin); err != nil || pin.ID <= 0 || len(pin.Code) < 8 || len(pin.Code) > 256 {
		return nil, bad("Plex est indisponible. Réessayez plus tard.")
	}
	f.pin, f.code = text(pin.ID), pin.Code
	state, err := a.savePlexFlow(w, f)
	if err != nil {
		return nil, err
	}
	q := url.Values{"clientID": {f.device}, "code": {pin.Code}, "context[device][product]": {"Lectivane"}}
	return M{"url": "https://app.plex.tv/auth#?" + q.Encode(), "state": state}, nil
}

type plexResource struct {
	Name, ClientIdentifier, Provides string
	Owned                            bool
}

func plexMachine(id string) string { return "plex:" + digest(id) }
func (a *App) plexFinish(w http.ResponseWriter, r *http.Request, u user, b M) (any, error) {
	f, err := a.takePlexFlow(r, u, str(b, "state"))
	if err != nil || f.pin == "" || a.cfg.Offline || u.Proxy || a.ownerID.Load() == 0 {
		return nil, forbidden
	}
	h := plexHeaders(f.device)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	var pin struct {
		AuthToken string
		ID        int64
	}
	if _, err = a.fetch(ctx, plexIssuer+"/api/v2/pins/"+f.pin+"?code="+url.QueryEscape(f.code), h, nil, &pin); err != nil || text(pin.ID) != f.pin || pin.AuthToken == "" {
		return nil, bad("Autorisation Plex incomplète ou expirée. Recommencez la connexion.")
	}
	h["X-Plex-Token"] = pin.AuthToken
	var account struct {
		ID         int64
		Username   string
		Restricted bool
	}
	if _, err = a.fetch(ctx, plexIssuer+"/api/v2/user", h, nil, &account); err != nil || account.ID <= 0 || account.Restricted {
		return nil, loginDenied
	}
	var resources []plexResource
	if _, err = a.fetch(ctx, "https://clients.plex.tv/api/v2/resources", h, nil, &resources); err != nil || len(resources) > 500 {
		return nil, loginDenied
	}
	f.servers = map[string]string{}
	choices := []M{}
	for _, v := range resources {
		if !slices.Contains(strings.Split(v.Provides, ","), "server") || !subjectPattern.MatchString(v.ClientIdentifier) || u.ID != 0 && !v.Owned {
			continue
		}
		ref := random()
		f.servers[ref] = plexMachine(v.ClientIdentifier)
		if u.ID != 0 {
			choices = append(choices, M{"ref": ref, "name": limit(v.Name, 64)})
		}
	}
	if f.expires <= now() || len(f.servers) == 0 {
		return nil, bad("Aucun serveur Plex compatible avec ce compte.")
	}
	if u.ID != 0 {
		if !among(u.Role, "owner", "manager") {
			return nil, forbidden
		}
		if f.directory != "" {
			return a.previewPlex(ctx, u, f, h, account.ID)
		}
		f.pin, f.code = "", ""
		state, e := a.savePlexFlow(w, f)
		if e == nil && b["view"] == "setup" {
			p := panel{lang: a.interfaceLanguage(ctx, u)}
			return p.plexServers(u, state, choices), nil
		}
		return M{"servers": choices, "state": state}, e
	}
	login := limit(account.Username, 80)
	if login == "" || strings.Contains(login, "@") {
		login = "Plex-" + text(account.ID)
	}
	return a.plexReader(ctx, w, f, text(account.ID), login)
}

const plexSourceSQL = " FROM community_servers s JOIN users m ON m.id=s.manager "
const activePlexWhere = ` WHERE s.provider='plex' AND s.approved AND NOT s.retired AND m.enabled AND (m.id IN(SELECT user_id FROM instance_owner) OR m.id IN(SELECT user_id FROM community_managers))`

const activePlex = plexSourceSQL + activePlexWhere

func (a *App) plexReader(ctx context.Context, w http.ResponseWriter, f plexFlow, subject, login string) (any, error) {
	key := random()
	var pending, requested bool
	err := a.write(ctx, func(tx *sql.Tx) error {
		if f.expires <= now() {
			return forbidden
		}
		var uid int64
		var active bool
		var machine string
		e := tx.QueryRow("SELECT s.url,u.id,u.enabled"+plexSourceSQL+"JOIN library_accounts l ON l.provider=s.id JOIN users u ON u.id=l.user_id"+activePlexWhere+" AND l.server=? AND l.subject=?", plexIssuer, subject).Scan(&machine, &uid, &active)
		if errors.Is(e, sql.ErrNoRows) && f.invite != "" {
			var source string
			if tx.QueryRow("SELECT s.id,s.url"+plexSourceSQL+"JOIN plex_invitations i ON i.source=s.id AND i.manager=s.manager"+activePlexWhere+" AND i.token_hash=? AND i.expires>?", f.invite, now()).Scan(&source, &machine) != nil || !f.has(machine) {
				return loginDenied
			}
			if _, e = tx.Exec("DELETE FROM plex_invitations WHERE token_hash=?", f.invite); e != nil {
				return e
			}
			if _, e = tx.Exec("DELETE FROM plex_requests WHERE expires<=?", now()); e != nil {
				return e
			}
			var count int
			if err := tx.QueryRow("SELECT count(*) FROM plex_requests WHERE source=?", source).Scan(&count); err != nil {
				return err
			}
			if count >= 500 {
				return slowDown
			}
			id := random()
			var ticket string
			err := tx.QueryRow(`INSERT INTO plex_requests(id,source,subject,login,expires) VALUES(?,?,?,?,?)
 ON CONFLICT(source,subject) DO UPDATE SET login=excluded.login,expires=excluded.expires RETURNING id`, id, source, subject, login, now()+7*day).Scan(&ticket)
			if err != nil {
				return err
			}
			requested = true
			// Renewing an existing request must not send another alert.
			if ticket != id {
				return nil
			}
			return queueConfirmation(tx, "plex_requested", id)
		}
		if e != nil || !active || !f.has(machine) {
			return loginDenied
		}
		pending, e = startLogin(tx, uid, key, 12*time.Hour, f.sessionOnly, false)
		return e
	})
	if err != nil {
		return nil, err
	}
	if requested {
		a.notify("refresh")
		return M{"requested": true}, nil
	}
	a.loginCookie(w, key, f.sessionOnly, pending)
	return M{"mfa": pending}, nil
}
func (f plexFlow) has(machine string) bool {
	for _, v := range f.servers {
		if v == machine {
			return true
		}
	}
	return false
}

func (a *App) plexManage(r *http.Request, u user, b M) error {
	if a.ownerID.Load() == 0 || !among(u.Role, "owner", "manager") {
		return forbidden
	}
	action, id := str(b, "action"), str(b, "id")
	machine, label := "", limit(b["label"], 64)
	if action == "add" {
		f, err := a.takePlexFlow(r, u, str(b, "state"))
		if err != nil || f.pin != "" || a.cfg.Offline {
			return forbidden
		}
		machine = f.servers[str(b, "ref")]
		if machine == "" || len(label) < 2 || strings.ContainsAny(label, "<>&\"'@\r\n") {
			return invalid
		}
	}
	return a.write(r.Context(), func(tx *sql.Tx) error {
		owner := u.ID == a.ownerID.Load()
		if !owner && !managerActive(tx, u.ID) {
			return forbidden
		}
		if action == "add" {
			if e := checkCapacity(tx, u.ID, a.ownerID.Load()); e != nil {
				return e
			}
			id = "plex-" + random()[:12]
			result, e := tx.Exec(`INSERT OR IGNORE INTO community_servers(id,provider,label,url,manager,approved,proposed_at) VALUES(?,'plex',?,?,?,?,?)`, id, label, machine, u.ID, owner, now())
			if e != nil {
				return e
			}
			if added, err := result.RowsAffected(); err != nil || added != 1 {
				return conflict("Ce nom ou ce serveur Plex est déjà enregistré.")
			}
			if !owner {
				if err := queueConfirmation(tx, "plex_proposed", id); err != nil {
					return err
				}
			}
			return logEvent(tx, u.ID, "Accès Plex proposé", id)
		}
		var manager int64
		var approved bool
		if tx.QueryRow("SELECT manager,approved FROM community_servers WHERE id=? AND provider='plex' AND retired=0", id).Scan(&manager, &approved) != nil {
			return forbidden
		}
		switch {
		case action == "approve" && owner && !approved:
			if _, e := tx.Exec("UPDATE community_servers SET approved=1 WHERE id=?", id); e != nil {
				return e
			}
		case action == "remove" && (owner || manager == u.ID) && yes(b["confirm"]):
			if e := retireServer(tx, id); e != nil {
				return e
			}
		case among(action, "accept", "reject") && manager == u.ID && approved:
			var subject, login string
			if tx.QueryRow("SELECT subject,login FROM plex_requests WHERE id=? AND source=? AND expires>?", str(b, "request"), id, now()).Scan(&subject, &login) != nil {
				return forbidden
			}
			if action == "accept" {
				used, err := plexAccountExists(tx, subject)
				if err != nil {
					return err
				}
				if used {
					return conflict("Compte Plex déjà lié.")
				}
				if _, e := createLibraryReader(tx, id, plexIssuer, subject, login); e != nil {
					return e
				}
				if _, e := tx.Exec("DELETE FROM plex_requests WHERE subject=?", subject); e != nil {
					return e
				}
			} else if _, e := tx.Exec("DELETE FROM plex_requests WHERE id=?", str(b, "request")); e != nil {
				return e
			}
		default:
			return forbidden
		}
		return logEvent(tx, u.ID, "Accès Plex · "+action, id)
	})
}
