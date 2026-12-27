package core

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
)

func protectedManager(tx *sql.Tx, id int64) bool {
	var protected bool
	return tx.QueryRow("SELECT EXISTS(SELECT 1 FROM community_managers WHERE user_id=?)", id).Scan(&protected) != nil || protected
}
func canHandle(u user, r M) bool {
	if id := number(r["responsible"]); id > 0 {
		return u.Role == "manager" && id == u.ID
	}
	return u.Admin == 1
}
func (a *App) handles(ctx context.Context, u user, id int64) bool {
	r, err := a.requestRow(ctx, id)
	return err == nil && canHandle(u, r)
}

// A private client is never a public file server. Only a verified copy is
// committed in Lectivane and offered to the other libraries.
func (a *App) keepManaged(ctx context.Context, r M, result transfer) error {
	select {
	case a.fileSlots <- struct{}{}:
		defer func() { <-a.fileSlots }()
	default:
		return slowDown
	}
	dir, err := os.MkdirTemp(a.cfg.Downloads, ".managed-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	row := combine(r, M{"client_path": result.clientPath})
	file, err := a.prepared(ctx, row, M{}, dir)
	if err != nil {
		return err
	}
	defer file.Close()
	ext := extension(file.Name())
	if !compatible(str(r, "format"), ext) || yes(decode(r["data"])["provisional"]) {
		return bad("Vérifiez la fiche avant publication.")
	}
	tmp, err := os.CreateTemp(dir, ".verified-")
	if err != nil {
		return err
	}
	defer tmp.Close()
	sum := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, sum), io.LimitReader(file, maxBytes()+1))
	if err != nil {
		return err
	}
	if size <= 0 || size > maxBytes() {
		return bad("Taille de transfert dépassée.")
	}
	local, err := a.publishLocal(ctx, r, tmp, ext, size, hex.EncodeToString(sum.Sum(nil)))
	if err != nil {
		return err
	}
	if err = a.finish(ctx, r, local); err != nil {
		var saved bool
		if e := a.db.QueryRow("SELECT EXISTS(SELECT 1 FROM requests WHERE id=? AND filename=?)", r["id"], local.filename).Scan(&saved); e == nil && !saved {
			_ = os.Remove(filepath.Join(a.cfg.Downloads, local.filename))
		}
	}
	return err
}
