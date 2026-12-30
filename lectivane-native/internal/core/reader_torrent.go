package core

import (
	"context"
	"database/sql"
)

type torrentPermission struct {
	Mode     string `json:"mode"`
	Manager  int64  `json:"manager"`
	Revision int64  `json:"revision"`
}

func (p downloadScope) privateReader() bool {
	return p.manager > 0 && p.requestOnly && p.active && p.on("torrent") && p.on("prowlarr")
}

func (p downloadScope) autoReader() bool {
	return p.privateReader() && p.mayDelegate && p.grant != ""
}

func setReaderTorrent(tx *sql.Tx, u user, uid int64, choice *torrentPermission) error {
	route := loadAccess(context.Background(), tx, uid)
	if !route.privateReader() || u.ID != route.manager || choice.Manager != u.ID || choice.Revision != route.revision {
		return staleRoute
	}
	if !among(choice.Mode, "deny", "request", "auto") {
		return invalid
	}
	if choice.Mode == "auto" {
		if !route.mayDelegate {
			return forbidden
		}
		if route.autoReader() {
			return nil
		}
	}
	if _, err := tx.Exec("DELETE FROM reader_automation WHERE user_id=?", uid); err != nil {
		return err
	}
	if choice.Mode != "auto" {
		return nil
	}
	_, err := tx.Exec("INSERT INTO reader_automation(user_id,manager,revision,grant_key) VALUES(?,?,?,?)", uid, route.manager, route.revision, random())
	return err
}

// An inconclusive private search belongs back in the manager's ordinary
// approval list. A cancelled, reassigned or already claimed request wins.
func (a *App) returnToManager(ctx context.Context, r M) {
	id := number(r["id"])
	err := a.write(ctx, func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE requests SET status='pending',source=NULL,options=NULL,updated=?
    WHERE id=? AND status='waiting' AND options=? AND EXISTS(
    SELECT 1 FROM autoselect WHERE request_id=requests.id AND phase='searching')`, now(), id, r["options"])
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return staleRoute
		}
		if _, err = tx.Exec("DELETE FROM autoselect WHERE request_id=?", id); err != nil {
			return err
		}
		return queueNotification(tx, id, "pending")
	})
	if err == nil {
		a.event(ctx, id, "pending")
	}
}

func reliableReaderFile(book, row M, info candidate, format, preferred string) bool {
	if row["source"] != "torrent" || row["provider"] != "prowlarr" || number(row["seeds"]) <= 0 || number(row["size"]) <= 0 {
		return false
	}
	lang := str(info.row, "language")
	if lang == "" || preferred != "any" && lang != preferred || !compatible(format, str(info.row, "ext")) {
		return false
	}
	title, author, _ := identifiedTitle(book, format)
	label := canonical(str(row, "title"))
	_, hasAuthor := withoutAuthor(label, author)
	return title != "" && author != "" && hasWords(label, title) && hasAuthor && !releasePack(title, label)
}
