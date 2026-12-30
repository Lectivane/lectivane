package core

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"
)

// Each preview is bound to the admin, the provider and its current Web server.
// Only indices into the server-side snapshot can be confirmed by the client.
type directoryPreview struct {
	profile               M
	provider, base, token string
	until                 int64
	readers               []directoryReader
	plex, allowInvite     bool
}

// Directory hints are used only while generating the account selector.
type directoryHints struct {
	names, linked map[string]bool
	personal      string
	skipped       int
	render        bool
}

// Both admission paths use this transaction. Matching by email or local
// username would let one provider take over an unrelated reader's account.
func createLibraryReader(tx *sql.Tx, id, base, subject, login string, profiles ...M) (int64, error) {
	alias := login
	// External logins can be email addresses. Keep them in library_accounts,
	// out of shared activity logs, requests and default public profile names.
	if strings.Contains(login, "@") {
		alias = connector(id) + "-" + random()[:12]
	}
	var used bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE name=?)", alias).Scan(&used); err != nil {
		return 0, err
	}
	if used || !accountPattern.MatchString(alias) {
		alias = limit(login, 30) + " - " + connector(id)
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE name=?)", alias).Scan(&used); err != nil {
			return 0, err
		}
		if used || !accountPattern.MatchString(alias) {
			alias = connector(id) + "-" + random()[:16]
		}
	}
	result, err := tx.Exec(insertAccount, alias, "!library", 0)
	if err != nil {
		return 0, err
	}
	uid, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	if _, err = tx.Exec("INSERT INTO library_accounts(user_id,provider,server,subject,login_name) VALUES(?,?,?,?,?)", uid, id, base, subject, login); err != nil {
		return 0, err
	}
	display := login
	if strings.Contains(display, "@") {
		display = alias
	}
	if _, err = tx.Exec("INSERT INTO profiles(user_id,display_name) VALUES(?,?)", uid, limit(display, 40)); err != nil {
		return 0, err
	}
	var profile M
	if len(profiles) > 0 {
		profile = profiles[0]
	} else {
		var manager int64
		if err = tx.QueryRow("SELECT coalesce((SELECT manager FROM community_servers WHERE id=? AND retired=0),(SELECT user_id FROM instance_owner),0)", id).Scan(&manager); err != nil {
			return 0, err
		}
		profile, err = defaultProfile(tx, manager, id, base)
		if err != nil {
			return 0, err
		}
	}
	_, err = tx.Exec("INSERT INTO policies(user_id,rules,daily) VALUES(?,?,0)", uid, encoded(combine(M{"book": "request", "audio": "request", "manga": "request", "bd": "request"}, profile)))
	return uid, err
}

func (a *App) managesDirectory(ctx context.Context, u user, id string) bool {
	if !a.manages(ctx, u, id) {
		return false
	}
	if !namedServer(id) {
		return true
	}
	var manager int64
	return a.db.QueryRowContext(ctx, "SELECT manager FROM community_servers WHERE id=?", id).Scan(&manager) == nil && manager == u.ID
}

func (a *App) previewDirectory(ctx context.Context, u user, b M) (M, error) {
	id := str(b, "provider")
	if a.cfg.Offline || !a.managesDirectory(ctx, u, id) {
		return nil, forbidden
	}
	c := a.config(id)
	base := loginServer(c)
	if !libraryProvider(id, c) || str(b, "server") != base {
		return nil, conflict("La connexion de la bibliothèque a changé. Vérifiez son adresse et autorisez la connexion des lecteurs.")
	}
	name, password := strings.TrimSpace(str(b, "username")), str(b, "password")
	if name == "" || len(name) > 254 || password == "" || len(password) > 1024 {
		return nil, invalid
	}
	readers, skipped, err := a.directory(ctx, connector(id), base, name, password)
	if err != nil {
		switch safeError(err) {
		case "HTTP 401", "HTTP 403", "HTTP 302", "HTTP 303":
			return nil, bad("Accès refusé. Utilisez un compte Web autorisé à gérer les utilisateurs sur cette bibliothèque. Les identifiants OPDS ne suffisent pas.")
		case "HTTP 404", "HTTP 405":
			return nil, bad("La liste des utilisateurs est indisponible sur cette version. Vérifiez l’adresse Web de la bibliothèque.")
		case "HTTP 429":
			return nil, slowDown
		}
		return nil, bad(safeError(err))
	}
	// Do not return an external directory if its manager changed while fetching it.
	if !a.managesDirectory(ctx, u, id) {
		return nil, forbidden
	}
	existing, err := a.query(ctx, `SELECT u.name,i.subject,0 AS personal FROM users u
		LEFT JOIN library_accounts i ON u.id=i.user_id AND i.provider=?1 AND i.server=?2
		UNION ALL SELECT '',subject,manager=?3 FROM manager_links WHERE server=?1 AND base=?2`, id, base, u.ID)
	if err != nil {
		return nil, err
	}
	names, linked := map[string]bool{}, map[string]bool{}
	var personal string
	for _, v := range existing {
		names[strings.ToLower(str(v, "name"))] = true
		if s := str(v, "subject"); s != "" {
			linked[s] = true
			if yes(v["personal"]) {
				personal = s
			}
		}
	}
	return a.directoryResult(ctx, u, directoryPreview{provider: id, base: base}, c, readers, directoryHints{names: names, linked: linked, personal: personal, skipped: skipped, render: yes(b["render"])}), nil
}

func (a *App) directoryResult(ctx context.Context, u user, snap directoryPreview, c M, readers []directoryReader, hints directoryHints) M {
	snap.token = random()
	snap.until = now() + int64(5*time.Minute/time.Millisecond)
	entries := make([]M, 0, len(readers))
	for _, r := range readers {
		row := M{"login": r.login}
		switch {
		case hints.linked[r.subject]:
			row["status"] = "linked"
			if r.subject == hints.personal {
				row["personal"] = true
			}
		case r.inactive:
			row["status"] = "inactive"
		default:
			row["key"] = strconv.Itoa(len(snap.readers))
			row["status"] = "new"
			if hints.names[strings.ToLower(r.login)] {
				row["status"] = "namesake"
			}
			snap.readers = append(snap.readers, r)
		}
		entries = append(entries, row)
	}
	a.lock.Lock()
	a.directories[u.ID] = snap
	a.lock.Unlock()
	if hints.render {
		p := panel{lang: a.interfaceLanguage(ctx, u)}
		profile, _ := defaultProfile(a.db, u.ID, snap.provider, snap.base)
		return p.directorySelection(snap.provider, combine(c, M{"readerProfile": profile}), snap.token, entries, hints.skipped)
	}
	return M{"token": snap.token, "entries": entries, "skipped": hints.skipped}
}

func (a *App) importDirectory(ctx context.Context, u user, b M) (M, error) {
	if a.cfg.Offline || u.Admin != 1 && u.Role != "manager" {
		return nil, forbidden
	}
	a.lock.Lock()
	snap, ok := a.directories[u.ID]
	ok = ok && snap.until > now() && equal(snap.token, str(b, "token"))
	if ok {
		delete(a.directories, u.ID)
	}
	a.lock.Unlock()
	if !ok {
		return nil, conflict("Cet aperçu a expiré ou a déjà été utilisé. Rechargez la liste des utilisateurs.")
	}
	if !snap.plex && !a.managesDirectory(ctx, u, snap.provider) {
		return nil, forbidden
	}
	keys := asList(b["keys"])
	if len(keys) == 0 || len(keys) > 500 {
		return nil, bad("Sélectionnez entre 1 et 500 lecteurs par import.")
	}
	chosen := make([]directoryReader, 0, len(keys))
	seen := map[int]bool{}
	for _, raw := range keys {
		k, err := strconv.Atoi(text(raw))
		if err != nil || k < 0 || k >= len(snap.readers) || seen[k] {
			return nil, invalid
		}
		seen[k] = true
		chosen = append(chosen, snap.readers[k])
	}
	added := 0
	err := a.write(ctx, func(tx *sql.Tx) error {
		var input M
		if raw, provided := b["profile"]; provided {
			input = obj(raw)
			if len(input) == 0 {
				return invalid
			}
		}
		profile, e := rememberProfile(tx, u, snap, input)
		if e != nil {
			return e
		}
		snap.profile = profile
		if snap.plex {
			var err error
			added, err = importPlexReaders(tx, u, snap, chosen)
			return err
		}
		var raw string
		// A transfer may have occurred after preview, even for the instance owner.
		err := tx.QueryRow(`SELECT config FROM services WHERE id=? AND EXISTS(
			SELECT 1 FROM users u WHERE u.id=? AND u.enabled=1
			AND (u.admin=1 OR EXISTS(SELECT 1 FROM community_managers WHERE user_id=u.id))
			AND (CASE WHEN ? THEN EXISTS(SELECT 1 FROM community_servers
				WHERE id=services.id AND manager=u.id AND retired=0 AND approved=1)
				ELSE u.admin=1 END))`, snap.provider, u.ID, namedServer(snap.provider)).Scan(&raw)
		if err != nil || !libraryProvider(snap.provider, decode(raw)) || loginServer(decode(raw)) != snap.base {
			return conflict("La bibliothèque a changé depuis l’aperçu. Aucun profil importé.")
		}
		for _, r := range chosen {
			var present bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM library_accounts WHERE provider=?1 AND server=?2 AND subject=?3 UNION ALL SELECT 1 FROM manager_links WHERE server=?1 AND base=?2 AND subject=?3)", snap.provider, snap.base, r.subject).Scan(&present); err != nil {
				return err
			}
			if present {
				continue
			}
			if _, err := createLibraryReader(tx, snap.provider, snap.base, r.subject, r.login, snap.profile); err != nil {
				return err
			}
			added++
		}
		if a.ownerID != 0 && added > 0 {
			return logEvent(tx, u.ID, "Import de lecteurs · "+text(added), snap.provider)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return M{"added": added, "existing": len(chosen) - added}, nil
}
