package core

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func (a *App) checkDepositBytes(ctx context.Context, db depositDB, sum string) error {
	var exists bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM checksums c JOIN requests r ON r.id=c.request_id
 JOIN library l ON l.origin='local' AND l.book_id=r.book_id AND l.format=r.format
 WHERE c.digest=? AND r.status='done' AND r.filename<>'' AND r.bytes>0)`, sum).Scan(&exists)
	if err != nil {
		return err
	}
	if exists {
		return depositAlready
	}
	return nil
}

// Different file contents can represent another rendition of the same book.
// Require an extra choice bound to this specific local copy, never to a remote
// catalogue, a personal mark or a draft being reviewed by another user.
func possibleDepositCopy(tx *sql.Tx, b M, kind, format string) (M, error) {
	id := str(b, "isbn")
	key := workKey(b)
	var rid int64
	var data, name string
	err := tx.QueryRow(`SELECT r.id,b.data,r.filename FROM books b JOIN library l ON l.book_id=b.id
 JOIN requests r ON r.book_id=b.id AND r.format=l.format JOIN checksums c ON c.request_id=r.id
 WHERE l.origin='local' AND r.status='done' AND r.filename<>'' AND l.format=?1
 AND ((?2<>'' AND b.isbn=?2) OR (b.work=?3 AND (?2='' OR b.isbn='') AND r.category=?4))
 AND coalesce(nullif(json_extract(b.data,'$.seriesNumber'), '')=nullif(?5,''),1)
 ORDER BY r.id DESC LIMIT 1`, format, id, key, kind, str(b, "seriesNumber")).Scan(&rid, &data, &name)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	old := decode(data)
	return M{"reference": digest(text(rid) + encoded(b) + kind), "title": old["title"], "author": old["author"], "year": old["year"], "isbn": old["isbn"], "ext": extension(name)}, nil
}

func verifiedDraft(dir string, r M) error {
	token, ext := str(r, "token"), str(r, "extension")
	if !depositToken.MatchString(token) || !slices.Contains(depositExtensions, ext) || dir == "" {
		return invalid
	}
	if number(r["bytes"]) > maxBytes() {
		return depositSize
	}
	name := filepath.Join(dir, depositName(token, ext))
	st, e := os.Lstat(name)
	if e != nil || !st.Mode().IsRegular() || st.Size() != number(r["bytes"]) {
		return missing
	}
	f, e := os.Open(name)
	if e != nil {
		return missing
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, io.LimitReader(f, st.Size()+1)); e != nil {
		return e
	}
	if hex.EncodeToString(h.Sum(nil)) != str(r, "digest") {
		return conflict("Le fichier a changé. Déposez-le à nouveau.")
	}
	return nil
}
func depositBook(in, row M) (M, error) {
	raw := obj(in["book"])
	book := depositFields(raw)
	if canonical(str(book, "title")) == "" || canonical(str(book, "author")) == "" || str(book, "author") == "Auteur inconnu" {
		return nil, bad("Renseignez le titre et l’auteur.")
	}
	if s := strings.TrimSpace(str(raw, "isbn")); s != "" && releaseISBN(s) == "" {
		return nil, bad("ISBN invalide.")
	}
	for _, key := range []string{"year", "seriesNumber", "pages"} {
		if s := strings.TrimSpace(str(raw, key)); s != "" && (len(s) > depositLimits[key] || str(book, key) == "" || key == "seriesNumber" && str(book, "seriesName") == "") {
			return nil, bad("Vérifiez l’année, la pagination et le numéro de tome.")
		}
	}
	format := depositFormat(str(row, "extension"))
	book["preferred"], book["formats"], book["provider"] = format, []string{format}, "Lectivane"
	if format == "book" {
		book["archiveShelf"] = in["kind"]
	}
	switch cover := str(in, "cover"); cover {
	case "":
	case "embedded":
		if !yes(row["has_cover"]) || str(row, "jacket_isbn") != "" && str(row, "jacket_isbn") != str(book, "isbn") {
			return nil, invalid
		}
	default:
		found := false
		var choices []M
		if err := json.Unmarshal([]byte(str(row, "choices")), &choices); err != nil {
			return nil, invalid
		}
		for _, c := range choices {
			if cover == str(c, "cover") && cover == depositPicture(c) {
				book["cover"] = cover
				found = true
				break
			}
		}
		if !found {
			return nil, invalid
		}
	}
	return shape(book), nil
}

func (a *App) confirmDeposit(ctx context.Context, u user, in M) (M, error) {
	token := str(in, "token")
	row, err := a.one(ctx, draftSQL+"AND token=?", u.ID, now(), token)
	if err != nil {
		return nil, err
	}
	ext, kind := str(row, "extension"), str(in, "kind")
	rights, err := a.depositRights(ctx, a.db, u)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(rights[ext], kind) {
		return nil, forbidden
	}
	b, err := depositBook(in, row)
	if err != nil {
		return nil, err
	}
	select {
	case a.fileSlots <- struct{}{}:
		defer func() { <-a.fileSlots }()
	default:
		return nil, slowDown
	}
	if err = verifiedDraft(a.cfg.Downloads, row); err != nil {
		return nil, err
	}
	var id int64
	var duplicate M
	format := depositFormat(ext)
	err = a.write(ctx, func(tx *sql.Tx) error {
		current, e := a.depositRights(ctx, tx, u)
		if e != nil {
			return e
		}
		if !slices.Contains(current[ext], kind) {
			return forbidden
		}
		var ready bool
		if e = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM deposit_drafts WHERE token=? AND user_id=? AND expires>? AND digest=? AND choices=? AND metadata=?)", token, u.ID, now(), row["digest"], row["choices"], row["metadata"]).Scan(&ready); e != nil {
			return e
		}
		if !ready {
			return conflict("Cette fiche n’est plus en attente.")
		}
		if e = a.checkDepositBytes(ctx, tx, str(row, "digest")); e != nil {
			return e
		}
		dup, e := possibleDepositCopy(tx, b, kind, format)
		if e != nil {
			return e
		}
		if dup != nil && str(dup, "reference") != str(in, "also") {
			duplicate = dup
			return nil
		}
		bookID := "deposit:" + random()[:32]
		b["id"] = bookID
		embedded := in["cover"] == "embedded"
		if embedded {
			b["cover"] = "/api/deposits/cover/" + bookID
		}
		if e = saveBooks(tx, []M{b}); e != nil {
			return e
		}
		if embedded {
			if _, e = tx.Exec("INSERT INTO deposit_covers SELECT ?,cover FROM deposit_drafts WHERE token=?", bookID, token); e != nil {
				return e
			}
		}
		// Existing local file, permission, delivery and cleanup paths all depend
		// on a completed transfer with a verified checksum.
		stamp := now()
		result, e := tx.Exec(`INSERT INTO requests(id,user_id,book_id,format,status,source,progress,filename,bytes,created,updated,category,classified_by)
  SELECT 1+max(highest,coalesce((SELECT max(id) FROM requests),0)),?,?,?,'done','deposit',100,?,?,?,?,?,'manual' FROM removed_request_id`, u.ID, bookID, format, depositName(token, ext), row["bytes"], stamp, stamp, kind)
		if e != nil {
			return e
		}
		if id, e = result.LastInsertId(); e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO checksums VALUES(?,?)", id, row["digest"]); e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO library(origin,book_id,format) VALUES('local',?,?)", bookID, format); e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO deposit_dispatch VALUES(?)", id); e != nil {
			return e
		}
		if _, e = tx.Exec("DELETE FROM deposit_drafts WHERE token=?", token); e != nil {
			return e
		}
		return logEvent(tx, u.ID, "Livre déposé dans Lectivane", bookID)
	})
	if err != nil {
		return nil, err
	}
	if duplicate != nil {
		return M{"duplicate": duplicate}, nil
	}
	// A failed hand-off never rolls back publication or causes a second copy.
	e := a.enqueueAutomatic(ctx, id)
	return M{"id": b["id"], "pending": e != nil}, nil
}
