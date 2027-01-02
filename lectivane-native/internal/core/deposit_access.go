package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
)

var depositExtensions = []string{"epub", "pdf", "cbz", "cbr", "mobi", "azw3", "fb2", "txt", "mp3", "m4a", "m4b", "flac", "ogg", "opus", "wav"}

type depositDB interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Deliberately separate from reader rules. Managing an imported reader must
// never grant the ability to write files to the instance.
func (a *App) depositOwner(u user) bool {
	return u.ID > 0 && u.ID == a.ownerID.Load() && u.Admin == 1
}
func (a *App) grantDeposits(ctx context.Context, u user, b M) error {
	return a.write(ctx, func(tx *sql.Tx) error { return a.grantDepositsTx(tx, u, b) })
}
func (a *App) grantDepositsTx(tx *sql.Tx, u user, b M) error {
	uid := number(b["user"])
	if !a.depositOwner(u) || uid < 1 || uid == u.ID {
		return forbidden
	}
	var exts []string
	if b["extensions"] == nil || json.Unmarshal([]byte(encoded(b["extensions"])), &exts) != nil || len(exts) > len(depositExtensions) {
		return invalid
	}
	for i, ext := range exts {
		if !slices.Contains(depositExtensions, ext) || slices.Contains(exts[:i], ext) {
			return invalid
		}
	}

	var exists bool
	if e := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE id=?)", uid).Scan(&exists); e != nil {
		return e
	}
	if !exists {
		return missing
	}
	if _, e := tx.Exec("DELETE FROM deposit_grants WHERE user_id=?", uid); e != nil {
		return e
	}
	if len(exts) > 0 {
		if _, e := tx.Exec("INSERT INTO deposit_grants VALUES(?,?)", uid, encoded(exts)); e != nil {
			return e
		}
	}
	// Revoked drafts cannot reappear when access is granted again.
	if _, e := tx.Exec("UPDATE deposit_drafts SET expires=0 WHERE user_id=? AND extension NOT IN (SELECT value FROM json_each(?))", uid, encoded(exts)); e != nil {
		return e
	}
	return logEvent(tx, u.ID, "Formats de dépôt autorisés", text(uid)+" "+encoded(exts))

}

func depositKinds(ext string, rules M) []string {
	kinds := []string{"book", "bd", "manga"}
	if compatible("audio", ext) {
		kinds = []string{"audio"}
	} else if among(ext, "cbz", "cbr") {
		kinds = kinds[1:]
	}
	return slices.DeleteFunc(kinds, func(k string) bool { return permission(rules, k) == "deny" })
}
func (a *App) depositRights(ctx context.Context, db depositDB, u user) (map[string][]string, error) {
	rights := map[string][]string{}
	if a.ownerID.Load() == 0 || u.ID < 1 {
		return rights, nil
	}
	var raw, policy string
	err := db.QueryRowContext(ctx, `SELECT coalesce(g.extensions,'[]'),coalesce(p.rules,'{}') FROM users u
 LEFT JOIN deposit_grants g ON g.user_id=u.id LEFT JOIN policies p ON p.user_id=u.id WHERE u.enabled=1 AND u.id=?`, u.ID).Scan(&raw, &policy)
	if err == sql.ErrNoRows {
		return rights, nil
	}
	if err != nil {
		return nil, err
	}
	var exts []string
	if err = json.Unmarshal([]byte(raw), &exts); err != nil {
		return nil, err
	}
	rules := decode(policy)
	for _, ext := range depositExtensions {
		if a.depositOwner(u) || slices.Contains(exts, ext) {
			if kinds := depositKinds(ext, rules); len(kinds) > 0 {
				rights[ext] = kinds
			}
		}
	}
	return rights, nil
}
func (a *App) depositState(ctx context.Context, u user, state M) error {
	rights, err := a.depositRights(ctx, a.db, u)
	if err != nil {
		return err
	}
	if len(rights) == 0 && !a.depositOwner(u) {
		return nil
	}
	view := M{"rights": rights, "maxBytes": maxBytes(), "offline": a.cfg.Offline}
	if a.depositOwner(u) {
		rows, e := a.query(ctx, "SELECT user_id,extensions FROM deposit_grants")
		if e != nil {
			return e
		}
		grants := M{}
		for _, row := range rows {
			var formats []string
			if e = json.Unmarshal([]byte(str(row, "extensions")), &formats); e != nil {
				return e
			}
			grants[str(row, "user_id")] = formats
		}
		view["formats"], view["grants"] = depositExtensions, grants
	}
	state["deposits"] = view
	return nil
}
