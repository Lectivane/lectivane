package core

import (
	"context"
	"database/sql"
	"slices"
	"strings"
)

func (a *App) communityAction(ctx context.Context, u user, op string, b M) (any, error) {
	if a.ownerID == 0 || u.ID == 0 || !among(u.Role, "owner", "manager") {
		return nil, forbidden
	}
	// Serialize quota, ownership and ACL changes. Re-read the actor after waiting.
	a.communityMu.Lock()
	defer a.communityMu.Unlock()
	var active bool
	if err := a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE id=? AND enabled=1 AND (id IN(SELECT user_id FROM instance_owner) OR id IN(SELECT user_id FROM community_managers)))", u.ID).Scan(&active); err != nil || !active {
		return nil, forbidden
	}
	switch op {
	case "community/resources", "community/sponsor", "community/space", "community/link":
		return a.spaceAction(ctx, u, op, b)
	case "community/local":
		if u.ID != a.ownerID {
			return nil, forbidden
		}
		flag, ok := b["shareFiles"].(bool)
		if !ok {
			return nil, invalid
		}
		return nil, a.write(ctx, func(tx *sql.Tx) error {
			if _, err := tx.Exec(upsertService, "communityLocal", encoded(M{"shareFiles": flag})); err != nil {
				return err
			}
			return logEvent(tx, u.ID, "Partage des fichiers locaux modifié", "")
		})
	case "community/role":
		return nil, a.manageRole(ctx, u, b)
	case "community/reader":
		return nil, a.manageReader(ctx, u, b)
	case "community/review":
		return nil, a.managerReview(ctx, u, b)
	case "community/server":
		return a.registerServer(ctx, u, b)
	}
	id := str(b, "id")
	if op == "community/reception" {
		return nil, a.saveReception(ctx, u, id, b)
	}
	if op == "community/decision" || op == "community/decisions" {
		return nil, a.importDecisions(ctx, u, b, op == "community/decisions")
	}
	if !namedServer(id) {
		return nil, forbidden
	}
	s, e := a.one(ctx, "SELECT * FROM community_servers WHERE id=? AND retired=0", id)
	if e != nil || u.ID != a.ownerID && number(s["manager"]) != u.ID {
		return nil, forbidden
	}
	if op == "community/access" {
		return nil, a.serverAccess(ctx, u, s, b)
	}
	if !yes(s["approved"]) {
		return nil, forbidden
	}
	switch op {
	case "community/sync":
		if !a.on(id) {
			return nil, invalid
		}
		a.scheduleSync(id)
		return nil, nil
	case "community/grant":
		return nil, a.decideFile(ctx, u, id, b)
	case "community/connection":
		if number(s["manager"]) != u.ID {
			// The operator controls admission but cannot test, replace or read the delegate's credentials.
			cfg := obj(b["config"])
			if u.ID != a.ownerID || yes(b["test"]) || cfg["onlyImported"] == nil {
				return nil, forbidden
			}
			flag, ok := cfg["onlyImported"].(bool)
			if !ok {
				return nil, invalid
			}
			old := a.config(id)
			if str(old, "url") != s["url"] {
				return nil, invalid
			}
			old["onlyImported"] = flag
			if cfg["loginURL"] != nil {
				old["loginURL"] = limit(cfg["loginURL"], 500)
				if loginServer(old) != loginServer(M{"url": s["url"]}) {
					return nil, forbidden
				}
			}
			if e = a.put(ctx, id, old); e != nil {
				return nil, e
			}
			return nil, a.recordCommunity(ctx, u, "Accès des lecteurs modifié", id)
		}
		c := combine(obj(b["config"]), M{"url": s["url"], "serverLabel": s["label"]})
		// Only the owner can change who may join the instance or where a
		// reader's credentials go. Delegate edits preserve the owner's choices.
		if u.ID != a.ownerID {
			for _, key := range []string{"onlyImported", "loginURL"} {
				if _, provided := c[key]; provided {
					return nil, forbidden
				}
			}
		}
		if str(c, "public") != "" && str(c, "public") != s["url"] {
			return nil, bad("Le lien public doit correspondre à l’adresse validée.")
		}
		if yes(b["test"]) {
			checked, err := a.serviceConfig(id, combine(c, M{"enabled": true}))
			if err != nil {
				return nil, err
			}
			if checked["url"] != s["url"] {
				return nil, invalid
			}
			_, report, err := a.inventory(ctx, id, checked, true)
			return report, err
		}
		if e = a.service(ctx, id, c); e != nil {
			return nil, e
		}
		return nil, a.recordCommunity(ctx, u, "Partage mis à jour", id)
	case "community/receive":
		if number(s["manager"]) != u.ID || !yes(s["receive"]) || !slices.Contains(defs.Targets, connector(id)) {
			return nil, forbidden
		}
		return a.receiveConfig(ctx, u, s, b)
	}
	return nil, invalid
}

func (a *App) recordCommunity(ctx context.Context, u user, action, id string) error {
	return a.exec(ctx, "INSERT INTO community_events(happened,actor,action,subject) VALUES(?,?,?,?)", now(), u.ID, action, id)
}
func checkCapacity(tx *sql.Tx, id, owner int64) error {
	if id == owner {
		return nil
	}
	var remaining int
	if !managerActive(tx, id) || tx.QueryRow("SELECT quota-(SELECT count(*) FROM community_servers WHERE manager=? AND retired=0) FROM community_managers WHERE user_id=?", id, id).Scan(&remaining) != nil {
		return forbidden
	}
	if remaining <= 0 {
		return conflict("Limite de connexions atteinte. Le propriétaire peut l’augmenter.")
	}
	return nil
}

func (a *App) registerServer(ctx context.Context, u user, b M) (M, error) {
	provider, label := str(b, "provider"), limit(b["label"], 64)
	if !slices.Contains(defs.Libraries, provider) || len(label) < 2 || strings.ContainsAny(label, "<>&\"'\r\n") {
		return nil, bad("Choisissez une application et un nom distinct pour le serveur.")
	}
	base, e := baseURL(str(b, "url"), true)
	if e != nil || len(base) > 500 {
		return nil, bad("Vérifiez l’adresse de la bibliothèque.")
	}
	// Apply precisely the same normalization as the connector, with no network request.
	c, e := a.serviceConfig(provider, M{"url": base})
	if e != nil || str(c, "url") == "" {
		return nil, invalid
	}
	base = str(c, "url")
	id := provider + "-" + random()[:12]
	manager := u.ID
	if u.ID == a.ownerID && number(b["manager"]) > 0 {
		manager = number(b["manager"])
	}
	owner := u.ID == a.ownerID
	approved := owner
	e = a.write(ctx, func(tx *sql.Tx) error {
		if err := checkCapacity(tx, manager, a.ownerID); err != nil {
			return err
		}
		// Read the grant at insertion time. Never accept an approval or a
		// transfer of responsibility from a delegate's request.
		if !owner {
			if err := tx.QueryRow("SELECT direct_library_add FROM community_managers WHERE user_id=?", u.ID).Scan(&approved); err != nil {
				return err
			}
		}
		var used bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM community_servers WHERE retired=0 AND (label=? OR lower(url)=lower(?))) OR EXISTS(SELECT 1 FROM services WHERE id IN ('calibre','grimmory','kavita','komga','bookorbit','audiobookshelf','jellyfin','opds','calibreserver') AND lower(json_extract(config,'$.url'))=lower(?))`, label, base, base).Scan(&used); err != nil {
			return err
		}
		if used {
			return conflict("Ce nom ou cette adresse est déjà utilisé. Vérifiez les connexions existantes.")
		}
		if _, err := tx.Exec("INSERT INTO community_servers(id,provider,label,url,manager,approved,receive) VALUES(?,?,?,?,?,?,?)", id, provider, label, base, manager, approved, owner && yes(b["receive"]) && slices.Contains(defs.Targets, provider)); err != nil {
			return err
		}
		if approved {
			return logEvent(tx, u.ID, "Serveur ajouté", id)
		}
		return logEvent(tx, u.ID, "Serveur proposé", id)
	})
	return M{"id": id, "approved": approved}, e
}

func (a *App) serverAccess(ctx context.Context, u user, s, b M) error {
	return a.write(ctx, func(tx *sql.Tx) error { return a.serverAccessTx(tx, u, s, b) })
}
func (a *App) serverAccessTx(tx *sql.Tx, u user, s, b M) error {
	id := str(s, "id")
	retire := yes(b["retire"])
	if u.ID != a.ownerID && !retire {
		return forbidden
	}
	if number(b["revision"]) != number(s["revision"]) {
		return conflict("Cette connexion vient de changer. Actualisez la page.")
	}

	var busy bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM imports WHERE target=? AND status='running')", id).Scan(&busy); err != nil {
		return err
	}
	if busy {
		return conflict("Attendez la fin de la livraison en cours.")
	}
	action := "Accès du serveur modifié"
	if retire {
		action = "Serveur retiré"
		if e := retireServer(tx, id); e != nil {
			return e
		}
	} else {
		manager := number(b["manager"])
		if manager != number(s["manager"]) {
			return forbidden
		}
		receive := yes(b["receive"]) && slices.Contains(defs.Targets, connector(id))
		if _, e := tx.Exec("UPDATE community_servers SET approved=1,receive=?,manager=?,revision=revision+1 WHERE id=?", receive, manager, id); e != nil {
			return e
		}
		if !receive || manager != number(s["manager"]) {
			if _, e := tx.Exec("DELETE FROM services WHERE id=?", "send"+id); e != nil {
				return e
			}
		}
	}
	if _, e := tx.Exec("UPDATE imports SET status='declined',updated=?,error=NULL WHERE target=? AND status IN ('queued','offered','deferred')", now(), id); e != nil {
		return e
	}
	return logEvent(tx, u.ID, action, id)

}

// A delegate can approve an existing proposal for their readers. Never accept
// arbitrary client paths, tickets or download URLs through this endpoint.
func (a *App) managerReview(ctx context.Context, u user, b M) error {
	if u.Role != "manager" || !among(str(b, "action"), "approve", "reject") {
		return forbidden
	}
	id := number(b["request"])
	if _, e := a.one(ctx, "SELECT u.id"+scopedReaders+" AND u.id IN(SELECT user_id FROM requests WHERE id=? AND status='pending' AND responsible=?)", u.ID, id, u.ID); e != nil {
		return forbidden
	}
	action := str(b, "action")
	var proposed bool
	if err := a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM proposals WHERE request_id=? AND expires>?)", id, now()).Scan(&proposed); err != nil {
		return err
	}
	if e := a.processChange(ctx, u, id, action, M{"proposal": proposed && action == "approve", "reason": limit(b["reason"], 240), "acknowledge": yes(b["acknowledge"])}, true); e != nil {
		return e
	}
	return a.recordCommunity(ctx, u, "Demande traitée · "+action, text(id))
}

func (a *App) communityState(ctx context.Context, u user, m M, configs map[string]M, meta map[string]M) error {
	labels := M{}
	for k, c := range configs {
		if namedServer(k) && enabled(c, k) {
			labels[k] = libraryName(k, c)
		}
	}
	m["serverLabels"] = labels
	// Show the public name of the responsible account even for a single
	// library. Never expose a service credential, email or server address.
	if u.ID != 0 && a.ownerID != 0 {
		names, err := a.query(ctx, `SELECT x.id,coalesce(nullif(trim(p.display_name),''),u.name) AS name
			FROM (SELECT id,manager FROM community_servers WHERE retired=0 AND approved=1 AND provider<>'plex'
				UNION ALL SELECT '',?) x JOIN users u ON u.id=x.manager
			LEFT JOIN profiles p ON p.user_id=u.id`, a.ownerID)
		if err != nil {
			return err
		}
		managers := M{}
		for _, row := range names {
			id, name := str(row, "id"), str(row, "name")
			if strings.ContainsAny(name, "@/\\") {
				continue
			}
			if id == "" {
				for _, provider := range libraryKeys(configs) {
					if !namedServer(provider) && enabled(configs[provider], provider) {
						managers[provider] = name
					}
				}
			} else if labels[id] != nil {
				managers[id] = name
			}
		}
		m["serverManagers"] = managers
	}
	if err := a.fileInbox(ctx, u, m); err != nil {
		return err
	}
	if err := a.following(ctx, u, m); err != nil {
		return err
	}
	if u.Role != "manager" && u.Role != "owner" {
		return nil
	}
	owner := u.ID == a.ownerID
	view := M{"owner": a.ownerID, "shareLocal": yes(configs["communityLocal"]["shareFiles"])}
	m["community"] = view
	apps := []M{}
	for _, id := range defs.Libraries {
		d := definitionsByID[id]
		apps = append(apps, M{"id": id, "name": d["name"], "fields": d["fields"], "help": d["help"], "imports": slices.Contains(defs.Targets, id)})
	}
	view["applications"] = apps
	admins, e := a.query(ctx, `SELECT u.id,u.name,u.enabled,c.quota,c.local_issues AS localIssues,c.direct_library_add AS directLibraryAdd,
 (SELECT avatar FROM profile_avatars WHERE user_id=u.id AND (? OR u.id=?)) AS avatar,
 (SELECT count(*) FROM community_servers s WHERE s.manager=u.id AND retired=0) AS used FROM users u LEFT JOIN community_managers c ON c.user_id=u.id WHERE (u.id=? OR c.user_id IS NOT NULL) AND (? OR u.id=?) ORDER BY u.id`, owner, u.ID, a.ownerID, owner, u.ID)
	if e != nil {
		return e
	}
	view["admins"] = admins
	if view["successors"], e = a.query(ctx, "SELECT id,name FROM users WHERE enabled=1 AND id<>? AND (id=? OR id IN(SELECT user_id FROM community_managers)) ORDER BY name", u.ID, a.ownerID); e != nil {
		return e
	}
	if e = a.spaceState(ctx, u, view); e != nil {
		return e
	}
	servers, e := a.query(ctx, `SELECT s.*,(SELECT count(DISTINCT book_id) FROM library WHERE origin=s.id) AS inventory,(SELECT count(*) FROM library_accounts WHERE provider=s.id) AS readers FROM community_servers s WHERE retired=0 AND (? OR manager=?) ORDER BY approved,label`, owner, u.ID)
	if e != nil {
		return e
	}
	var identities []M
	for _, s := range servers {
		id := str(s, "id")
		if s["provider"] == "plex" {
			delete(s, "url")
			identities = append(identities, s)
			continue
		}
		c := configs[id]
		if c == nil {
			c = M{}
		}
		status := a.syncStatus(id, meta[id], c)
		s["sync"], s["last"], s["problem"] = status, meta[id]["synced"], meta[id]["problem"]
		s["config"] = redact(c, "key", "password", "token")
		if number(s["manager"]) != u.ID {
			s["config"] = M{"enabled": c["enabled"], "allowLogin": c["allowLogin"], "onlyImported": c["onlyImported"]}
		}
		if !a.cfg.Offline && number(s["manager"]) == u.ID && libraryProvider(id, c) {
			s["directoryServer"] = loginServer(c)
		}
		if yes(s["receive"]) && number(s["manager"]) == u.ID {
			s["destination"] = redact(configs["send"+id], "password")
			s["mounted"] = folder(id) != ""
		}
		labels[id] = s["label"]
	}
	view["servers"] = slices.DeleteFunc(servers, func(s M) bool { return s["provider"] == "plex" })
	view["identities"] = identities
	pending, err := a.query(ctx, `SELECT p.id,p.login,p.source FROM plex_requests p JOIN community_servers s ON s.id=p.source WHERE s.manager=? AND s.approved AND NOT s.retired AND p.expires>? ORDER BY p.expires`, u.ID, now())
	if err != nil {
		return err
	}
	view["plexRequests"] = pending
	if !owner {
		readers, err := a.query(ctx, `SELECT reader.*,p.rules,coalesce(p.daily,0) AS daily,
 (SELECT avatar FROM profile_avatars WHERE user_id=reader.id) AS avatar
 FROM (SELECT u.id,u.name,u.enabled,l.provider AS libraryProvider,l.login_name AS libraryLogin,s.label AS origin`+scopedReaders+`) reader
 LEFT JOIN policies p ON p.user_id=reader.id ORDER BY reader.name`, u.ID)
		if err != nil {
			return err
		}
		for _, r := range readers {
			r["rules"] = decode(r["rules"])
		}
		view["readers"] = readers
		reviews, err := a.query(ctx, `SELECT r.id,u.name,json_extract(b.data,'$.title') AS title,r.format,p.label,json_extract(p.data,'$.distant') AS distant FROM requests r JOIN users u ON u.id=r.user_id JOIN books b ON b.id=r.book_id LEFT JOIN proposals p ON p.request_id=r.id AND p.expires>? WHERE r.status='pending' AND r.responsible=? AND u.id IN(SELECT u.id`+scopedReaders+") ORDER BY r.id", now(), u.ID, u.ID)
		if err != nil {
			return err
		}
		view["reviews"] = reviews
	}
	if err := a.receptionState(ctx, u, view, configs); err != nil {
		return err
	}
	if err := a.fileReviews(ctx, u, view); err != nil {
		return err
	}
	view["events"], e = a.query(ctx, `SELECT happened,coalesce(u.name,'Compte supprimé') AS name,action,coalesce(s.label,v.name,'') AS subject FROM community_events e LEFT JOIN users u ON u.id=e.actor LEFT JOIN community_servers s ON s.id=e.subject LEFT JOIN users v ON cast(v.id AS TEXT)=e.subject AND e.action NOT LIKE 'Demande%' WHERE (? OR e.actor=?) ORDER BY e.id DESC LIMIT 30`, owner, u.ID)
	return e
}
