package core

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const maxDrafts = 200

var depositToken = regexp.MustCompile(`^[0-9a-f]{64}$`)
var depositAlready = conflict("Fichier identique déjà présent dans Lectivane.")
var depositSize = fail{413, "Le fichier dépasse la limite de dépôt du serveur."}

func depositName(token, ext string) string { return "Lectivane-" + token + "." + ext }

func (a *App) uploadDeposit(w http.ResponseWriter, r *http.Request) {
	u, e := a.identity(r)
	if e != nil {
		problem(w, e)
		return
	}
	if u.ID < 1 {
		problem(w, unauthorized)
		return
	}
	name, e := url.PathUnescape(r.Header.Get("X-File-Name"))
	if e != nil || len(name) > 1024 || unsafeName.MatchString(name) || name == "" {
		problem(w, invalid)
		return
	}
	if r.ContentLength > maxBytes() {
		problem(w, depositSize)
		return
	}
	// Extend the read deadline for this request only, after authentication.
	controller := http.NewResponseController(w)
	if e = controller.SetReadDeadline(time.Now().Add(time.Hour)); e != nil && !errors.Is(e, http.ErrNotSupported) {
		problem(w, e)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes())
	result, e := a.stageDeposit(r.Context(), u, name, r.Body)
	if e != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](e); ok {
			e = depositSize
		}
		problem(w, e)
		return
	}
	send(w, 200, result)
}

func (a *App) stageDeposit(ctx context.Context, u user, name string, src io.Reader) (M, error) {
	ext := extension(name)
	if a.cfg.Downloads == "" {
		return nil, invalid
	}
	select {
	case a.fileSlots <- struct{}{}:
		defer func() { <-a.fileSlots }()
	default:
		return nil, slowDown
	}
	token := random()
	// Reserve a private slot before reading. An interrupted write is recoverable
	// by the same expiry job, even if the server exits before closing the file.
	err := a.write(ctx, func(tx *sql.Tx) error {
		rights, e := a.depositRights(ctx, tx, u)
		if e != nil {
			return e
		}
		if len(rights[ext]) == 0 {
			return forbidden
		}
		var count int
		if e = tx.QueryRow("SELECT count(*) FROM deposit_drafts WHERE user_id=? AND expires>?", u.ID, now()).Scan(&count); e != nil {
			return e
		}
		if count >= maxDrafts {
			return conflict("Validez ou retirez les fiches en attente avant de continuer.")
		}
		_, e = tx.Exec("INSERT INTO deposit_drafts(token,user_id,extension,label,expires) VALUES (?,?,?,?,?)", token, u.ID, ext, limit(name, 300), now()+day)
		return e
	})
	if err != nil {
		return nil, err
	}
	complete, created := false, false
	defer func() {
		if !complete {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			if created {
				_ = a.discardDeposit(cleanup, u, token)
			} else {
				_ = a.exec(cleanup, "DELETE FROM deposit_drafts WHERE token=? AND user_id=? AND bytes=0", token, u.ID)
			}
		}
	}()
	file, err := os.OpenFile(filepath.Join(a.cfg.Downloads, depositName(token, ext)), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	created = true
	defer file.Close()
	h := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, h), io.LimitReader(src, maxBytes()+1))
	if err != nil {
		return nil, err
	}
	if size > maxBytes() {
		return nil, depositSize
	}
	if size == 0 {
		return nil, errDepositType
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if err = a.checkDepositBytes(ctx, a.db, sum); err != nil {
		return nil, err
	}
	b, pic, err := depositFile(file, name, ext, size)
	if err != nil {
		return nil, err
	}
	if err = file.Sync(); err != nil {
		return nil, err
	}
	if err = file.Close(); err != nil {
		return nil, err
	}
	err = a.write(ctx, func(tx *sql.Tx) error {
		rights, e := a.depositRights(ctx, tx, u)
		if e != nil {
			return e
		}
		if len(rights[ext]) == 0 {
			return forbidden
		}
		var other bool
		if e = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM deposit_drafts WHERE user_id=? AND digest=?)", u.ID, sum).Scan(&other); e != nil {
			return e
		}
		if other {
			return conflict("Ce fichier est déjà en attente de confirmation.")
		}
		res, e := tx.Exec("UPDATE deposit_drafts SET metadata=?,bytes=?,digest=?,cover=? WHERE token=? AND expires>?", encoded(b), size, sum, pic, token, now())
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return forbidden
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	complete = true
	result, e := a.lookupDeposit(ctx, u, M{"token": token, "book": b})
	if e != nil {
		return nil, e
	}
	return result, nil
}

// Delete only a still private draft. Hold the same write lock as confirmation,
// so the sweeper can never remove a file after its publication.
func (a *App) discardDeposit(ctx context.Context, u user, token string) error {
	if !depositToken.MatchString(token) {
		return invalid
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		var ext string
		err := tx.QueryRow(`SELECT extension FROM deposit_drafts WHERE token=?1 AND
   ((?2>0 AND user_id=?2) OR (?2=0 AND (user_id IS NULL OR expires<=?3)))`, token, u.ID, now()).Scan(&ext)
		if err == sql.ErrNoRows {
			return missing
		}
		if err != nil {
			return err
		}
		if extension("a."+ext) != ext || unsafeName.MatchString(ext) || a.cfg.Downloads == "" {
			return invalid
		}
		if e := os.Remove(filepath.Join(a.cfg.Downloads, depositName(token, ext))); e != nil && !errors.Is(e, os.ErrNotExist) {
			return e
		}
		_, err = tx.Exec("DELETE FROM deposit_drafts WHERE token=?", token)
		return err
	})
}
func (a *App) maintainDeposits(ctx context.Context) {
	rows, _ := a.query(ctx, "SELECT token FROM deposit_drafts WHERE user_id IS NULL OR expires<=? LIMIT 200", now())
	for _, row := range rows {
		_ = a.discardDeposit(ctx, user{}, str(row, "token"))
	}
	pending, _ := a.query(ctx, "SELECT request_id FROM deposit_dispatch ORDER BY request_id LIMIT 50")
	for _, row := range pending {
		if a.enqueueAutomatic(ctx, number(row["request_id"])) == nil {
			a.notify("refresh")
			a.wake()
		}
	}
}

func (a *App) depositCover(w http.ResponseWriter, r *http.Request) {
	u, e := a.identity(r)
	if e != nil || u.ID < 1 {
		problem(w, unauthorized)
		return
	}
	ctx := r.Context()
	id := strings.TrimPrefix(r.URL.Path, "/api/deposits/cover/")
	var pic []byte
	if strings.HasPrefix(id, "deposit:") {
		e = a.db.QueryRowContext(ctx, `SELECT jpeg FROM deposit_covers JOIN library USING(book_id) WHERE origin='local' AND book_id=?`, id).Scan(&pic)
	} else {
		var ext string
		e = a.db.QueryRowContext(ctx, "SELECT extension,cover FROM deposit_drafts WHERE token=? AND expires>? AND user_id=?", id, now(), u.ID).Scan(&ext, &pic)
		if e == nil {
			rights, err := a.depositRights(ctx, a.db, u)
			if err != nil || len(rights[ext]) == 0 {
				e = missing
			}
		}
	}
	if e != nil || len(pic) == 0 {
		problem(w, missing)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(pic)
}
