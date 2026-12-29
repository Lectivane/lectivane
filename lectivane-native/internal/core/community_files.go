package core

import (
	"context"
	"database/sql"
	"strings"
)

// An individual grant applies to a single holding, never to the full work
// or another copy on another server. Deleting the holding removes the grant.
func (a *App) fileGrant(ctx context.Context, uid int64, origin, id, format string) string {
	var state string
	_ = a.db.QueryRowContext(ctx, "SELECT state FROM community_file_requests WHERE user_id=? AND origin=? AND book_id=? AND format=? AND expires>?", uid, origin, id, format, now()).Scan(&state)
	return state
}
func (a *App) requestFile(ctx context.Context, u user, b M) error {
	origin, id, f := str(b, "origin"), str(b, "book"), str(b, "format")
	if a.ownerID == 0 || u.ID < 1 || !namedServer(origin) || !strings.HasPrefix(id, origin+":") || len(id) > 500 || !among(f, "book", "audio") {
		return forbidden
	}
	if yes(b["cancel"]) {
		return a.exec(ctx, "DELETE FROM community_file_requests WHERE user_id=? AND origin=? AND book_id=? AND format=? AND state='pending'", u.ID, origin, id, f)
	}
	a.communityMu.Lock()
	defer a.communityMu.Unlock()
	c := a.config(origin)
	if !enabled(c, origin) || !yes(c["askFiles"]) {
		return forbidden
	}
	files, err := a.remoteCandidates(ctx, origin, id, f, c, obj(a.policy(u.ID)["rules"]))
	if err != nil || len(files) == 0 {
		return forbidden
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		t := now()
		if _, e := tx.Exec("DELETE FROM community_file_requests WHERE expires<=?", t); e != nil {
			return e
		}
		var n int
		if e := tx.QueryRow("SELECT count(*) FROM community_file_requests WHERE user_id=? AND state='pending'", u.ID).Scan(&n); e != nil {
			return e
		}
		if n >= 50 {
			return bad("Vous avez déjà 50 demandes d’accès en attente.")
		}
		result, e := tx.Exec("INSERT OR IGNORE INTO community_file_requests(user_id,origin,book_id,format,state,expires) VALUES(?,?,?,?,'pending',?)", u.ID, origin, id, f, t+7*day)
		if e != nil {
			return e
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return conflict("Cet accès a déjà été demandé.")
		}
		ticket, e := result.LastInsertId()
		if e != nil {
			return e
		}
		return queueConfirmation(tx, "file_requested", text(ticket))
	})
}
func (a *App) decideFile(ctx context.Context, u user, origin string, b M) error {
	previous, next, action := "pending", str(b, "answer"), "Accès au fichier refusé"
	switch next {
	case "allowed":
		action = "Accès au fichier accordé pour 7 jours"
	case "denied":
	case "revoke":
		previous, next, action = "allowed", "denied", "Accès au fichier retiré"
	default:
		return invalid
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		t := now()
		res, err := tx.Exec("UPDATE community_file_requests SET state=?,expires=? WHERE id=? AND origin=? AND state=? AND expires>?", next, t+7*day, number(b["ticket"]), origin, previous, t)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return conflict("Cette demande d’accès a changé. Actualisez la page.")
		}
		return logEvent(tx, u.ID, action, origin)
	})
}
func (a *App) fileInbox(ctx context.Context, u user, m M) error {
	rows, err := a.query(ctx, `SELECT f.id,f.origin,f.book_id AS book,f.format,f.state,f.expires,s.label,json_extract(b.data,'$.title') AS title FROM community_file_requests f JOIN community_servers s ON s.id=f.origin JOIN books b ON b.id=f.book_id WHERE f.user_id=? AND f.expires>? ORDER BY f.id DESC`, u.ID, now())
	if err != nil {
		return err
	}
	m["fileRequests"] = rows
	return nil
}

const teamFileReviewSQL = `SELECT f.id,f.origin,f.format,f.state,f.expires,u.name,s.label,json_extract(b.data,'$.title') AS title,json_extract(b.data,'$.author') AS author FROM community_file_requests f JOIN users u ON u.id=f.user_id JOIN community_servers s ON s.id=f.origin JOIN books b ON b.id=f.book_id WHERE f.state IN ('pending','allowed') AND f.expires>? AND (? OR s.manager=?)`

func (a *App) fileReviews(ctx context.Context, u user, m M) error {
	rows, e := a.query(ctx, teamFileReviewSQL+` ORDER BY f.state='pending' DESC,f.id DESC`, now(), u.ID == a.ownerID, u.ID)
	if e != nil {
		return e
	}
	m["fileReviews"] = rows
	return nil
}
