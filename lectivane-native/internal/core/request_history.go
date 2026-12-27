package core

import (
	"context"
	"database/sql"
	"errors"
)

func mayRemoveRequest(u user, owner int64, status string) bool {
	switch status {
	case "rejected", "cancelled", "done":
		return u.Admin == 1 || u.ID == owner
	case "pending", "waiting", "failed":
		return u.Admin == 1
	}
	return false
}

// A request is shared history. Never delete library entries, files or remote jobs.
// Check the current state and remove its dependent rows under the same write lock.
func (a *App) removeRequest(ctx context.Context, u user, id int64, confirmation M) error {
	return a.write(ctx, func(tx *sql.Tx) error {
		var owner, updated, responsible int64
		var state string
		var busy bool
		e := tx.QueryRow(`SELECT user_id,status,coalesce(updated,0),responsible,
            EXISTS(SELECT 1 FROM imports WHERE request_id=?1 AND status IN ('queued','running','deferred')) OR
            EXISTS(SELECT 1 FROM autoselect WHERE request_id=?1 AND phase='searching' AND requests.status='waiting')
            FROM requests WHERE id=?1`, id).Scan(&owner, &state, &updated, &responsible, &busy)
		if errors.Is(e, sql.ErrNoRows) {
			return missing
		}
		if e != nil {
			return e
		}
		if (u.Admin != 1 || responsible > 0) && u.ID != owner {
			return forbidden
		}
		if busy || among(state, "queued", "running") || a.busy("download:"+text(id)) {
			return conflict("Une opération est en cours pour ce livre. Attendez la fin du transfert ou de l’envoi.")
		}
		if !mayRemoveRequest(u, owner, state) {
			return forbidden
		}
		if str(confirmation, "status") != state || number(confirmation["updated"]) != updated {
			return conflict("La demande a changé. Vérifiez son état avant de la supprimer.")
		}
		if _, e = tx.Exec("UPDATE removed_request_id SET highest=max(highest,?)", id); e != nil {
			return e
		}
		if _, e = tx.Exec(`INSERT INTO removed_request_times SELECT user_id,created FROM requests WHERE id=? AND created>?`, id, now()-day); e != nil {
			return e
		}
		for _, q := range []string{
			"DELETE FROM proposals WHERE request_id=?",
			"DELETE FROM autoselect WHERE request_id=?",
			"DELETE FROM request_languages WHERE request_id=?",
			"DELETE FROM imports WHERE request_id=?",
			"DELETE FROM checksums WHERE request_id=?",
			"DELETE FROM outputs WHERE request_id=?",
			"DELETE FROM outbox WHERE json_extract(payload,'$.id')=?",
			"DELETE FROM requests WHERE id=?",
		} {
			if _, e = tx.Exec(q, id); e != nil {
				return e
			}
		}
		return nil
	})
}
