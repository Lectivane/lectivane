package core

import (
	"context"
	"database/sql"
	"time"
)

// A separate import profile is pinned to each approved server. A mounted
// directory is also scoped by server ID, never by the application's name.
func (a *App) receiveConfig(ctx context.Context, u user, s, b M) (any, error) {
	id := str(s, "id")
	if b["fields"] != nil {
		var err error
		b, err = receiveSelection(s, a.config("send"+id), b)
		if err != nil {
			return nil, err
		}
	}
	decisions, formats := M{}, []string{}
	for _, k := range []string{"book", "audio", "manga", "bd"} {
		v := first(str(obj(b["decisions"]), k), "off")
		if !among(v, "off", "ask", "auto") {
			return nil, invalid
		}
		decisions[k] = v
		if v != "off" {
			formats = append(formats, k)
		}
	}
	test := yes(b["test"])
	c := M{"enabled": false}
	if len(formats) != 0 || test {
		payload := combine(obj(b["config"]), M{"url": s["url"], "formats": formats, "enabled": true})
		var err error
		c, err = a.importConfig(id, payload, test)
		if err != nil {
			return nil, err
		}
		if test {
			if c["mode"] == "folder" {
				return M{"message": "Volume dédié configuré. Le premier dépôt vérifiera l’écriture."}, nil
			}
			return a.testDestination(ctx, connector(id), c)
		}
	}
	c["decisions"] = decisions
	c["ownOnly"] = b["ownOnly"] != false
	c["version"] = random()[:12]
	return nil, a.write(ctx, func(tx *sql.Tx) error {
		var running bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM imports WHERE target=? AND status='running')", id).Scan(&running); err != nil {
			return err
		}
		if running {
			return conflict("Une livraison est en cours.")
		}
		if _, err := tx.Exec(upsertService, "send"+id, encoded(c)); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE imports SET status='declined',updated=? WHERE target=? AND status IN ('queued','offered','deferred')", now(), id); err != nil {
			return err
		}
		return logEvent(tx, u.ID, "Catégories d’import modifiées", id)
	})
}

func (a *App) checkReception(ctx context.Context, id string, uid int64, kind string, c M) error {
	if !among(str(obj(c["decisions"]), kind), "ask", "auto") {
		return forbidden
	}
	var ok bool
	e := a.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM community_servers s JOIN users u ON u.id=s.manager JOIN services l ON l.id=s.id
   WHERE u.enabled=1 AND (u.id IN(SELECT user_id FROM community_managers) OR u.id IN(SELECT user_id FROM instance_owner))
   AND s.id=? AND s.retired=0 AND s.approved=1 AND s.receive=1 AND json_extract(l.config,'$.enabled')=1 AND s.url=?
   AND (?=0 OR s.manager=? OR EXISTS(SELECT 1 FROM acquisition_access x WHERE x.uid=? AND x.sponsor=s.manager)))`, id, c["url"], yes(c["ownOnly"]), uid, uid).Scan(&ok)
	if e != nil {
		return e
	}
	if !ok {
		return forbidden
	}
	return nil
}
func (a *App) freshInventory(ctx context.Context, target string) bool {
	var ok bool
	return a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM services WHERE id=? AND synced>? AND problem IS NULL AND sync_failed IS NULL)", target, now()-int64(time.Hour/time.Millisecond)).Scan(&ok) == nil && ok
}
func (a *App) requireInventory(ctx context.Context, target string) error {
	if a.freshInventory(ctx, target) {
		return nil
	}
	if !a.cfg.Offline {
		if _, err := a.syncInventory(ctx, target); err == nil && a.freshInventory(ctx, target) {
			return nil
		}
	}
	return conflict("Catalogue à vérifier. Synchronisez la bibliothèque avant de réessayer.")
}
func (a *App) targetHasCopy(ctx context.Context, r M, target string) (bool, error) {
	var present bool
	err := a.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM books b JOIN library l JOIN books m ON m.id=l.book_id WHERE l.origin=? AND l.format=? AND b.id=? AND `+sameBookSQL+`)`, target, r["format"], r["book_id"]).Scan(&present)
	if err == nil && !present && a.ownerID.Load() != 0 {
		err = a.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM library_transfers t JOIN books m ON m.id=t.book_id JOIN books b ON b.id=? WHERE t.target=? AND t.format=? AND t.updated>? AND `+sameBookSQL+`)`, r["book_id"], target, r["format"], now()-int64(time.Hour/time.Millisecond)).Scan(&present)
	}
	return present, err
}

func (a *App) deliveryStatus(ctx context.Context, r M, target string, c M) (string, error) {
	present, err := a.targetHasCopy(ctx, r, target)
	if err != nil {
		return "", err
	}
	if present {
		return "present", nil
	}
	if first(str(c, "receptionMode"), str(obj(c["decisions"]), requestKind(r))) == "ask" {
		return "offered", nil
	}
	if !a.freshInventory(ctx, target) {
		return "deferred", nil
	}
	return "queued", nil
}

// The caller holds communityMu. Check each assignment before applying any
// decisions. The worker rechecks the inventory and permissions before delivery.
func (a *App) importDecisions(ctx context.Context, u user, b M, batch bool) error {
	accept, explicit := b["accept"].(bool)
	items := []any{b}
	if batch {
		items = asList(b["items"])
	}
	if !explicit || len(items) == 0 || len(items) > 50 {
		return invalid
	}
	type decision struct {
		id                         int64
		target, key, before, after string
		updated                    int64
	}
	changes := make([]decision, 0, len(items))
	action := "Import refusé"
	if accept {
		action = "Import accepté"
	}
	for _, item := range items {
		entry := obj(item)
		target, id := str(entry, "id"), number(entry["request"])
		if id <= 0 || target == "" || number(entry["updated"]) <= 0 {
			return invalid
		}
		manager, err := a.destinationManager(ctx, target)
		if err != nil || manager != u.ID {
			return forbidden
		}
		row, err := a.one(ctx, "SELECT status,destination,updated FROM imports WHERE request_id=? AND target=?", id, target)
		status, key := str(row, "status"), str(row, "destination")
		if err != nil || (status != "offered" && (batch || status != "failed")) || number(row["updated"]) != number(entry["updated"]) {
			return conflict("Cette proposition n’est plus disponible.")
		}
		after := "declined"
		if accept {
			r, err := a.requestRow(ctx, id)
			if err != nil || r["status"] != "done" {
				return forbidden
			}
			_, current, err := a.route(ctx, r, target, true)
			if err != nil || key != current {
				return conflict("La destination ou les droits ont changé.")
			}
			after = "queued"
			if !a.freshInventory(ctx, target) {
				after = "deferred"
			}
		}
		changes = append(changes, decision{id, target, key, status, after, number(row["updated"])})
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		for _, d := range changes {
			res, err := tx.Exec("UPDATE imports SET status=?,error=NULL,updated=? WHERE request_id=? AND target=? AND status=? AND destination=? AND updated=?", d.after, now(), d.id, d.target, d.before, d.key, d.updated)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return conflict("Décision déjà prise.")
			}
			if err := logEvent(tx, u.ID, action, d.target); err != nil {
				return err
			}
		}
		return nil
	})
}
