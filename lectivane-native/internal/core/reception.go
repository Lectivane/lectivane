package core

import (
	"context"
	"database/sql"
	"errors"
	"slices"
)

const receivingServers = ` FROM community_servers s JOIN users u ON u.id=s.manager
 WHERE s.retired=0 AND s.approved=1 AND s.receive=1 AND u.enabled=1 AND
 (u.id IN(SELECT user_id FROM community_managers) OR u.id IN(SELECT user_id FROM instance_owner)) `

// The primary destinations belong to the owner. An approved additional
// destination has exactly one responsible account, even for the owner.
func (a *App) destinationManager(ctx context.Context, target string) (int64, error) {
	if a.ownerID.Load() == 0 || !slices.Contains(defs.Targets, connector(target)) {
		return 0, forbidden
	}
	if !namedServer(target) {
		return a.ownerID.Load(), nil
	}
	var manager int64
	err := a.db.QueryRowContext(ctx, `SELECT s.manager`+receivingServers+`AND s.id=?`, target).Scan(&manager)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, forbidden
	}
	return manager, err
}

func (a *App) receptionChoice(ctx context.Context, target string, manager int64) (string, bool, error) {
	var mode string
	var notify bool
	e := a.db.QueryRowContext(ctx, "SELECT mode,notify FROM reception_choices WHERE target=? AND manager=?", target, manager).Scan(&mode, &notify)
	if errors.Is(e, sql.ErrNoRows) {
		return "inherit", false, nil
	}
	return mode, notify, e
}

func (a *App) saveReception(ctx context.Context, u user, target string, b M) error {
	manager, e := a.destinationManager(ctx, target)
	if e != nil || manager != u.ID {
		return forbidden
	}
	mode, notify := str(b, "mode"), yes(b["notify"])
	if !among(mode, "inherit", "off", "auto", "ask") || !yes(a.config("send" + target)["enabled"]) {
		return invalid
	}
	if mode != "off" && !a.on(target) {
		return conflict("Activez l’inventaire pour vérifier les doublons.")
	}
	current, _, e := a.receptionChoice(ctx, target, manager)
	if e != nil {
		return e
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		if current != mode {
			var busy bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM imports WHERE target=? AND status='running')", target).Scan(&busy); err != nil {
				return err
			}
			if busy {
				return conflict("Une livraison est en cours.")
			}
			// Never silently approve an existing offer when changing the default.
			if mode == "off" || mode == "ask" {
				if _, err := tx.Exec(`UPDATE imports SET status=CASE WHEN ?='off' THEN 'declined' ELSE 'offered' END, updated=?
     WHERE target=? AND destination LIKE 'auto:%' AND status IN ('queued','offered','deferred')`, mode, now(), target); err != nil {
					return err
				}
			}
		}
		if _, err := tx.Exec("INSERT OR REPLACE INTO reception_choices(target,manager,mode,notify) VALUES(?,?,?,?)", target, manager, mode, notify); err != nil {
			return err
		}
		return logEvent(tx, u.ID, "Règle générale d’import modifiée", target)
	})
}

func (a *App) receptionState(ctx context.Context, u user, view M, configs map[string]M, filter importView) error {
	// Resolve permissions and preferences together, independently of the
	// number of connected servers. Built-in destinations belong to the owner.
	rows, err := a.query(ctx, `WITH mine(id, priority, position) AS (
 SELECT value,0,key FROM json_each(?1) WHERE CAST(?2 AS BIGINT)=?3 AND ?3>0
 UNION ALL SELECT s.id,1,0`+receivingServers+`AND s.manager=?2 AND ?3>0)
 SELECT m.id,coalesce(c.mode,'inherit') AS mode,coalesce(c.notify,0) AS notify,
 json_extract(s.config,'$.serverLabel') AS serverLabel, json_extract(d.config,'$.enabled') AS enabled
 FROM mine m LEFT JOIN reception_choices c ON c.target=m.id AND c.manager=?2
 LEFT JOIN services s ON s.id=m.id AND ?4
 LEFT JOIN services d ON d.id='send'||m.id AND ?4
 ORDER BY m.priority,m.position,m.id`, encoded(defs.Targets), u.ID, a.ownerID.Load(), filter.paged)
	if err != nil {
		return err
	}
	choices := []M{}
	byID := map[string]M{}
	var active, notified []string
	for _, r := range rows {
		id := str(r, "id")
		cfg, lib := configs["send"+id], configs[id]
		if filter.paged {
			cfg, lib = r, r
		}
		if !yes(cfg["enabled"]) || !slices.Contains(defs.Targets, connector(id)) {
			continue
		}
		row := M{"id": id, "label": libraryName(id, lib), "mode": r["mode"], "notify": yes(r["notify"]), "ownOnly": yes(cfg["ownOnly"]), "inventory": enabled(lib, id)}
		choices = append(choices, row)
		byID[id] = row
		active = append(active, id)
		if yes(r["notify"]) {
			notified = append(notified, id)
		}
	}
	if filter.target != "" && byID[filter.target] == nil {
		return forbidden
	}
	view["reception"] = choices
	cards := []M{}
	if len(active) == 0 {
		view["deliveries"] = cards
		return nil
	}
	deliveries, err := filter.rows(ctx, a, u, active, notified, view)
	if err != nil {
		return err
	}
	for _, d := range deliveries {
		if d["request"] == nil || d["data"] == nil {
			continue
		}
		for _, k := range []string{"pending", "filtered", "total", "page"} {
			delete(d, k)
		}
		choice := byID[str(d, "target")]
		// Only pass the public display fields, even when the recipient
		// cannot otherwise see the requester's history.
		b := visible(decode(d["data"]))
		delete(d, "data")
		card := M{}
		for _, k := range []string{"id", "title", "author", "cover", "art", "year", "isbn", "formats"} {
			if b[k] != nil {
				card[k] = b[k]
			}
		}
		edition := obj(b[str(d, "format")+"Edition"])
		if str(edition, "cover") != "" {
			card["cover"] = edition["cover"]
		}
		if str(edition, "isbn") != "" {
			card["isbn"] = edition["isbn"]
		}
		d["title"], d["book"] = b["title"], card
		d["label"] = choice["label"]
		d["notify"] = yes(choice["notify"]) && among(str(d, "status"), "offered", "delivered", "accepted", "failed", "confirmed")
		cards = append(cards, d)
	}
	view["deliveries"] = cards
	return nil
}
