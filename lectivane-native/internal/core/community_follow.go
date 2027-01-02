package core

import (
	"context"
	"database/sql"
)

// Watching another reader's request never grants a right to their file,
// recipient address, selected release or activity log.
func (a *App) followRequest(ctx context.Context, u user, b M) error {
	id := number(b["request"])
	if a.ownerID.Load() == 0 || u.ID < 1 || id < 1 {
		return forbidden
	}
	if yes(b["remove"]) {
		return a.exec(ctx, "DELETE FROM community_followers WHERE user_id=? AND request_id=?", u.ID, id)
	}
	rules := obj(a.policy(u.ID)["rules"])
	return a.write(ctx, func(tx *sql.Tx) error {
		var f, cat string
		if err := tx.QueryRow("SELECT format,coalesce(category,'') FROM requests WHERE id=? AND user_id<>? AND status IN ('pending','waiting','queued','running','failed')", id, u.ID).Scan(&f, &cat); err != nil {
			return forbidden
		}
		kind := requestKind(M{"format": f, "category": cat})
		if kind == "review" || permission(rules, kind) == "deny" {
			return forbidden
		}
		var n int
		if err := tx.QueryRow("SELECT count(*) FROM community_followers WHERE user_id=? AND request_id<>?", u.ID, id).Scan(&n); err != nil {
			return err
		}
		if n >= 300 {
			return bad("Vous suivez déjà 300 demandes. Retirez un suivi avant d’en ajouter un autre.")
		}
		_, e := tx.Exec("INSERT OR IGNORE INTO community_followers(user_id,request_id,created) VALUES(?,?,?)", u.ID, id, now())
		return e
	})
}
func (a *App) following(ctx context.Context, u user, m M) error {
	rows, e := a.query(ctx, `SELECT r.id,r.status,r.format,r.category,b.data FROM community_followers f JOIN requests r ON r.id=f.request_id JOIN books b ON b.id=r.book_id WHERE f.user_id=? ORDER BY f.created DESC`, u.ID)
	if e != nil {
		return e
	}
	for _, r := range rows {
		r["book"] = visible(decode(r["data"]))
		delete(r, "data")
	}
	m["following"] = rows
	return nil
}
