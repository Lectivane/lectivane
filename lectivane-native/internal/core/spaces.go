package core

import (
	"context"
	"database/sql"
	"os"
)

// These actions already hold communityMu. No actor can supply the owner of a
// credential or a filesystem path. Only the two approved URLs are disclosed.
func (a *App) spaceAction(ctx context.Context, u user, op string, b M) (any, error) {
	if op == "community/link" {
		return nil, a.linkPersonal(ctx, u, b)
	}
	return nil, a.write(ctx, func(tx *sql.Tx) error {
		switch op {
		case "community/sponsor":
			return a.sponsor(tx, u, b)
		case "community/resources":
			return a.resources(tx, u, b)
		case "community/space":
			return a.handoff(tx, u, b)
		}
		return forbidden
	})
}

const localReader = ` u.admin=0 AND u.id>0 AND u.id NOT IN(SELECT user_id FROM library_accounts UNION SELECT user_id FROM community_managers UNION SELECT user_id FROM oidc_identities WHERE managed=1)`

func (a *App) sponsor(tx *sql.Tx, u user, b M) error {
	uid, mid := number(b["user"]), number(b["manager"])
	var local, busy bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM users u WHERE u.id=? AND "+localReader+"), EXISTS(SELECT 1 FROM requests WHERE user_id=? AND status IN('running','queued'))", uid, uid).Scan(&local, &busy); err != nil {
		return err
	}
	if !local {
		return forbidden
	}
	if busy {
		return conflict("Un transfert est en cours pour ce lecteur.")
	}
	action := "Prise en charge proposée"
	switch str(b, "action") {
	case "assign":
		if u.ID != a.ownerID.Load() || mid < 0 || mid != 0 && mid != a.ownerID.Load() && !managerActive(tx, mid) {
			return forbidden
		}
		if _, err := tx.Exec("DELETE FROM sponsorship WHERE user_id=?", uid); err != nil {
			return err
		}
		if mid > 0 {
			if _, err := tx.Exec("INSERT INTO sponsorship(user_id,manager,accepted,proposed_at) VALUES(?,?,?,?)", uid, mid, mid == a.ownerID.Load(), now()); err != nil {
				return err
			}
			if mid != a.ownerID.Load() {
				if err := queueConfirmation(tx, "reader_proposed", text(uid)); err != nil {
					return err
				}
			}
		} else {
			action = "Prise en charge retirée"
		}
	case "accept", "decline":
		if u.Role != "manager" {
			return forbidden
		}
		q := "DELETE FROM sponsorship WHERE manager=? AND user_id=?"
		action = "Prise en charge refusée ou retirée"
		if b["action"] == "accept" {
			q = "UPDATE sponsorship SET accepted=1 WHERE manager=? AND user_id=? AND accepted=0"
			action = "Prise en charge acceptée"
		}
		res, err := tx.Exec(q, u.ID, uid)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return forbidden
		}
	default:
		return invalid
	}
	if err := refreshPending(tx, uid, 0); err != nil {
		return err
	}
	return logEvent(tx, u.ID, action, text(uid))
}

// Rebind only untouched requests. A previously selected file or external task
// must never be replayed against a different client.
func refreshPending(tx *sql.Tx, uid, manager int64) error {
	_, err := tx.Exec(`UPDATE requests AS r SET responsible=x.responsible,resource_revision=coalesce(m.revision,0),updated=?
 FROM acquisition_access x LEFT JOIN manager_resources m ON m.manager=x.responsible
 WHERE r.user_id=x.uid AND (x.uid=? OR x.sponsor=? AND ?>0) AND r.status='pending' AND r.source IS NULL
 AND NOT EXISTS(SELECT 1 FROM proposals p WHERE p.request_id=r.id)`, now(), uid, manager, manager)
	return err
}
func (a *App) resources(tx *sql.Tx, u user, b M) error {
	id := u.ID
	owner := u.ID == a.ownerID.Load()
	if owner {
		id = number(b["manager"])
	}
	if !owner && (!among(str(b, "action"), "save", "off") || b["manager"] != nil && number(b["manager"]) != u.ID) {
		return forbidden
	}
	if !protectedManager(tx, id) || id <= 0 {
		return forbidden
	}
	if _, err := tx.Exec("INSERT OR IGNORE INTO manager_resources(manager) VALUES(?)", id); err != nil {
		return err
	}
	var delegated bool
	if err := tx.QueryRow("SELECT private_downloads FROM community_managers WHERE user_id=?", id).Scan(&delegated); err != nil {
		return err
	}
	var rev, daily, mb, readerMB, maxDaily, maxMB int64
	var state, search, client string
	if err := tx.QueryRow("SELECT revision,state,prowlarr,torrent,daily,volume_mb,reader_mb,max_daily,max_mb FROM manager_resources WHERE manager=?", id).Scan(&rev, &state, &search, &client, &daily, &mb, &readerMB, &maxDaily, &maxMB); err != nil {
		return err
	}
	op := str(b, "action")
	var readerAuto any
	if value, provided := b["readerAuto"]; provided {
		enabled, ok := value.(bool)
		if !ok || !owner || op != "limits" || state != "active" || !delegated {
			return forbidden
		}
		readerAuto = enabled
	}
	action := ""
	if !delegated && op != "delegate" && (op != "off" || state == "off") {
		return forbidden
	}
	if rev != number(b["revision"]) {
		return staleRoute
	}
	switch op {
	case "delegate", "centralize":
		enable := op == "delegate"
		if !owner || enable == delegated {
			return forbidden
		}
		var busy bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM requests r
 WHERE (r.responsible=? OR r.user_id IN (SELECT uid FROM acquisition_access WHERE sponsor=?))
 AND (r.status IN ('queued','running','waiting','failed') OR r.status='pending' AND
 (r.source IS NOT NULL OR EXISTS(SELECT 1 FROM proposals p WHERE p.request_id=r.id))))`, id, id).Scan(&busy); err != nil {
			return err
		}
		if busy {
			return conflict("Terminez ou annulez les téléchargements en cours et les choix de fichiers avant de changer de mode.")
		}
		if _, err := tx.Exec("UPDATE community_managers SET private_downloads=? WHERE user_id=?", enable, id); err != nil {
			return err
		}
		rev++
		action = "Mode avancé autorisé"
		if !enable {
			action = "Téléchargements centralisés"
			if state == "active" {
				state = "pending"
			}
		}
	case "save":
		if owner || state == "suspended" {
			return forbidden
		}
		p, c := obj(b["prowlarr"]), obj(b["torrent"])
		kind := torrentClient(c)
		if !among(kind, "qbittorrent", "transmission") {
			return invalid
		}
		prev := decode(client)
		if torrentClient(prev) != kind {
			prev = M{}
		}
		p, err := validateService("prowlarr", "prowlarr", p, decode(search), definitionsByID["prowlarr"], true, M{"enabled": true})
		if err != nil {
			return err
		}
		c, err = validateService("torrent", "torrent", c, prev, definitionsByID["torrent"], true, M{"enabled": true})
		if err != nil {
			return err
		}
		if c["retrieval"] == "auto" {
			c["retrieval"] = "api"
		}
		if c["auth"] == "none" {
			return bad("Choisissez une authentification pour le client privé.")
		}
		if str(p, "url") == str(c, "url") {
			return invalid
		}
		daily, mb = number(b["daily"]), number(b["volumeMB"])
		readerMB = mb
		if b["readerMB"] != nil {
			readerMB = min(mb, number(b["readerMB"]))
		}
		if daily < 1 || mb < 1 || daily > maxDaily || mb > maxMB || readerMB < 1 {
			return invalid
		}
		if state != "active" || decode(search)["url"] != p["url"] || prev["url"] != c["url"] || prev["retrieval"] != c["retrieval"] {
			state = "pending"
		}
		search, client = encoded(p), encoded(c)
		action = "Services privés enregistrés"
	case "approve", "resume", "suspend":
		if !owner {
			return forbidden
		}
		if op == "suspend" {
			if state != "active" && state != "pending" {
				return invalid
			}
			state = "suspended"
			action = "Services privés suspendus"
		} else {
			if op == "approve" && state != "pending" || op == "resume" && state != "suspended" {
				return invalid
			}
			if decode(client)["retrieval"] == "folder" && os.Getenv(incomingEnv(id)) == "" {
				return bad("Le dossier de réception dédié reste à monter.")
			}
			state = "active"
			action = "Services privés autorisés"
		}
	case "limits":
		if !owner {
			return forbidden
		}
		maxDaily, maxMB = number(b["maxDaily"]), number(b["maxMB"])
		if maxDaily < 1 || maxDaily > maxGroupDaily || maxMB < 1 || maxMB > maxGroupMB {
			return invalid
		}
		daily, mb = min(maxDaily, daily), min(maxMB, mb)
		action = "Plafonds de téléchargement modifiés"
	case "off":
		if owner && state != "off" || !owner && state == "suspended" {
			return forbidden
		}
		state, search, client = "off", "{}", "{}"
		action = "Services déconnectés"
	default:
		return invalid
	}
	if op == "save" || op == "off" {
		var busy bool
		if e := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM requests WHERE responsible=? AND status IN('queued','running'))", id).Scan(&busy); e != nil {
			return e
		}
		if busy {
			return conflict("Attendez la fin des transferts avant de changer de client.")
		}
		rev++
	}
	_, err := tx.Exec(`UPDATE manager_resources SET revision=?,state=?,prowlarr=?,torrent=?,daily=?,volume_mb=?,reader_mb=?,max_daily=?,max_mb=?,
 reader_auto=CASE WHEN revision<>? OR ?<>'active' THEN 0 ELSE coalesce(?,reader_auto) END WHERE manager=?`, rev, state, search, client, daily, mb, min(mb, readerMB), maxDaily, maxMB, rev, state, readerAuto, id)
	if err != nil {
		return err
	}
	if err = refreshPending(tx, 0, id); err != nil {
		return err
	}
	if state == "pending" && (op == "save" || op == "delegate") {
		if _, err := tx.Exec("UPDATE manager_resources SET proposed_at=? WHERE manager=?", now(), id); err != nil {
			return err
		}
		if err := queueConfirmation(tx, "services_proposed", text(id)); err != nil {
			return err
		}
	}
	return logEvent(tx, u.ID, action, text(id))
}

const resourceFields = `coalesce(m.state,'off') AS state,coalesce(m.revision,0) AS revision,
 coalesce(m.reader_auto,0) AS readerAuto,
 coalesce(m.daily,30) AS daily,coalesce(m.volume_mb,4096) AS volumeMB,coalesce(m.reader_mb,4096) AS readerMB,coalesce(m.max_daily,30) AS maxDaily,coalesce(m.max_mb,4096) AS maxMB,
 coalesce(m.prowlarr,'{}') AS prowlarr,coalesce(m.torrent,'{}') AS torrent, c.private_downloads AS delegated`

func (a *App) spaceState(ctx context.Context, u user, view M) error {
	owner := u.ID == a.ownerID.Load()
	groups, err := a.query(ctx, `SELECT c.user_id AS id,`+resourceFields+`,
 (SELECT count(*) FROM requests WHERE responsible=c.user_id AND created>? AND status NOT IN('cancelled','rejected')) AS requests,
 (SELECT coalesce(sum(`+chargedBytes+`),0) FROM requests WHERE responsible=c.user_id AND created>? AND status NOT IN('cancelled','rejected')) AS bytes,
 (SELECT count(*) FROM library_accounts l JOIN community_servers s ON s.id=l.provider WHERE s.manager=c.user_id AND s.retired=0) AS readers
 FROM community_managers c LEFT JOIN manager_resources m ON m.manager=c.user_id WHERE ? OR c.user_id=? ORDER BY c.user_id`, now()-day, now()-day, owner, u.ID)
	if err != nil {
		return err
	}
	for _, g := range groups {
		for _, k := range []string{"prowlarr", "torrent"} {
			c := decode(g[k])
			if !yes(g["delegated"]) {
				g[k] = M{}
			} else if owner {
				g[k] = M{"url": c["url"], "client": c["client"], "retrieval": c["retrieval"]}
			} else {
				g[k] = redact(c, "key", "token", "password")
			}
		}
		g["commands"] = resourceCommands(owner, yes(g["delegated"]), str(g, "state"))
		env := incomingEnv(number(g["id"]))
		g["folderVariable"], g["mounted"] = env, os.Getenv(env) != ""
	}
	view["resources"] = groups
	view["sponsors"], err = a.query(ctx, `SELECT u.id,u.name,p.manager,p.accepted FROM users u
 LEFT JOIN sponsorship p ON p.user_id=u.id
 WHERE `+localReader+` AND (? OR p.manager=?) ORDER BY u.name`, owner, u.ID)
	if err != nil {
		return err
	}
	view["handoffs"], err = a.query(ctx, `SELECT h.server,h.recipient,h.revision,s.label,s.provider FROM manager_handoffs h JOIN community_servers s ON s.id=h.server AND s.revision=h.revision AND s.retired=0 WHERE s.manager=? OR h.recipient=?`, u.ID, u.ID)
	if err != nil {
		return err
	}
	view["links"], err = a.query(ctx, `SELECT server,login FROM manager_links WHERE manager=?`, u.ID)
	return err
}
