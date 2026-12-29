package core

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

// A short, private delivery list, independent of favourites, reading status
// and the permission to edit them. No device ever has access to /api.
const koboCapacity = 50

func (a *App) koboBase() string {
	base, err := mailLinkBase(a.cfg.Defaults.publicURL)
	if err != nil || base == "" {
		return ""
	}
	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	ip := net.ParseIP(host)
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || ip.IsLoopback() || ip.IsUnspecified() {
		return ""
	}
	return base + "/kobo/"
}

func (a *App) koboDeviceStatus(ctx context.Context, uid int64, canProgress bool) (M, error) {
	var paired, synced int64
	var progress bool
	err := a.db.QueryRowContext(ctx, "SELECT paired,synced,progress_enabled FROM kobo_devices WHERE user_id=?", uid).Scan(&paired, &synced, &progress)
	linked := err == nil
	if !linked && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return M{"configured": a.koboBase() != "", "linked": linked, "paired": paired, "synced": synced, "capacity": koboCapacity,
		"progress": progress, "canProgress": canProgress}, nil
}

func (a *App) koboSummary(ctx context.Context, uid int64) (M, error) {
	return a.koboSummaryFor(ctx, uid, a.canSyncReading(uid))
}

func (a *App) koboSummaryFor(ctx context.Context, uid int64, canProgress bool) (M, error) {
	device, err := a.koboDeviceStatus(ctx, uid, canProgress)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	if yes(device["linked"]) {
		rows, e := a.query(ctx, "SELECT book_id FROM kobo_items WHERE user_id=? ORDER BY created DESC", uid)
		if e != nil {
			return nil, e
		}
		for _, row := range rows {
			ids = append(ids, str(row, "book_id"))
		}
	}
	device["books"] = ids
	return device, nil
}

func (a *App) koboAction(ctx context.Context, u user, op string, b M) (any, error) {
	switch op {
	case "kobo/pair":
		base := a.koboBase()
		if base == "" || !yes(b["confirm"]) {
			return nil, invalid
		}
		secret := random()
		progress := yes(b["progress"]) && a.canSyncReading(u.ID)
		err := a.write(ctx, func(tx *sql.Tx) error {
			var paired int64
			if err := tx.QueryRow("SELECT coalesce((SELECT paired FROM kobo_devices WHERE user_id=?),0)", u.ID).Scan(&paired); err != nil {
				return err
			}
			if paired != number(b["paired"]) {
				return conflict("Actualisez la page. L’association Kobo a changé.")
			}
			if _, err := tx.Exec(`INSERT INTO kobo_devices(user_id,token_hash,paired,progress_enabled) VALUES(?,?,?,?)
    ON CONFLICT(user_id) DO UPDATE SET token_hash=excluded.token_hash,paired=excluded.paired,synced=0`, u.ID, digest(secret), max(now(), paired+1), progress); err != nil {
				return err
			}
			_, err := tx.Exec("UPDATE kobo_items SET sent=0 WHERE user_id=?", u.ID)
			return err
		})
		if err != nil {
			return nil, err
		}
		if yes(b["render"]) {
			p := panel{lang: a.interfaceLanguage(ctx, u)}
			return p.koboCredentials(base + secret), nil
		}
		return M{"url": base + secret}, nil
	case "kobo/progress":
		enabled, ok := b["enabled"].(bool)
		if !ok {
			return nil, invalid
		}
		if enabled && !a.canSyncReading(u.ID) {
			return nil, forbidden
		}
		result, err := a.writer.ExecContext(ctx, "UPDATE kobo_devices SET progress_enabled=? WHERE user_id=? AND paired=?", enabled, u.ID, number(b["paired"]))
		if err != nil {
			return nil, err
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return nil, conflict("Actualisez la page. L’association Kobo a changé.")
		}
		return nil, nil
	case "kobo/revoke":
		if !yes(b["confirm"]) {
			return nil, invalid
		}
		result, err := a.writer.ExecContext(ctx, "DELETE FROM kobo_devices WHERE user_id=? AND paired=?", u.ID, number(b["paired"]))
		if err != nil {
			return nil, err
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return nil, conflict("Actualisez la page. L’association Kobo a changé.")
		}
		return nil, nil
	case "kobo/remove":
		return nil, a.exec(ctx, "DELETE FROM kobo_items WHERE user_id=? AND id=?", u.ID, str(b, "id"))
	case "kobo/add":
		return nil, a.koboAdd(ctx, u, b)
	}
	return nil, invalid
}

func koboFileHash(f *os.File) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(f, 0, min(maxBytes(), 128<<20)+1)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Check the actual EPUB once on selection. A remote book is only held in
// a temporary file. Save a fingerprint, not a private URL or a permanent copy.
func (a *App) koboAdd(ctx context.Context, u user, b M) error {
	if str(b, "format") != "book" || a.koboBase() == "" {
		return invalid
	}
	var paired int64
	if err := a.db.QueryRowContext(ctx, "SELECT paired FROM kobo_devices WHERE user_id=?", u.ID).Scan(&paired); err != nil {
		return forbidden
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	asset, err := a.resolveLibraryFile(ctx, u, b)
	if err != nil {
		return err
	}
	if !among(asset.ext, "epub", "original") {
		return invalid
	}
	select {
	case a.fileSlots <- struct{}{}:
		defer func() { <-a.fileSlots }()
	default:
		return slowDown
	}
	file, closeFile, err := a.openAsset(ctx, &asset, min(maxBytes(), 128<<20))
	if err != nil {
		return err
	}
	defer closeFile()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if asset.ext != "epub" {
		return bad("Ma Kobo accepte uniquement les EPUB non protégés.")
	}
	meta, pic, err := inspectArchive(file, "epub", info.Size(), true)
	if err != nil {
		return bad("Cet EPUB est illisible ou contient des éléments chiffrés.")
	}
	if len(pic) > 256<<10 {
		pic = nil
	}
	hash, err := koboFileHash(file)
	if err != nil {
		return err
	}
	origin, id := str(b, "origin"), str(b, "id")
	book := a.displayEdition(ctx, decode(asset.row["data"]), origin, id, "book")
	edition := "file:" + hash
	for _, candidate := range []M{meta, book} {
		if code := isbn(str(candidate, "isbn")); validISBN(code) {
			edition = "isbn:" + code
			break
		}
	}
	if _, err = a.resolveLibraryFile(ctx, u, b); err != nil {
		return err
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		var n int
		if e := tx.QueryRow(`SELECT (SELECT count(*) FROM kobo_items WHERE user_id=?1)
    FROM kobo_devices WHERE user_id=?1 AND paired=?2`, u.ID, paired).Scan(&n); e != nil {
			return forbidden
		}
		if n >= koboCapacity {
			return bad("Ma Kobo contient déjà 50 livres. Retirez un titre pour en ajouter un autre.")
		}
		result, e := tx.Exec(`INSERT INTO kobo_items(id,user_id,origin,book_id,edition,file_hash,size,created,cover,file_ref)
    VALUES(?,?,?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING`, uuid.NewString(), u.ID, origin, id, edition, hash, info.Size(), now(), pic, asset.ref)
		if e != nil {
			return e
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return conflict("Cette édition est déjà dans Ma Kobo.")
		}
		return nil
	})
}

const koboRows = `SELECT id,origin,book_id,size,file_hash,created,sent,cover IS NOT NULL AS illustrated,file_ref,cleared_at
 FROM kobo_items WHERE user_id=?`

// Use the very same checks as a browser download, including the current
// format policy, local sharing and time-limited community grants.
func (a *App) koboSource(ctx context.Context, u user, row M) (libraryAsset, M, error) {
	origin, id := str(row, "origin"), str(row, "book_id")
	if number(row["size"]) > min(maxBytes(), 128<<20) {
		return libraryAsset{}, nil, missing
	}
	files, err := a.availableFiles(ctx, u, origin, id, "book")
	if err != nil {
		return libraryAsset{}, nil, err
	}
	for _, f := range files {
		if ref := str(row, "file_ref"); ref != "" && f.ref != ref {
			continue
		}
		if !among(f.ext, "epub", "original") {
			continue
		}
		if n := number(f.row["bytes"]); n > 0 && n != number(row["size"]) {
			continue
		}
		if origin == "local" {
			if !a.koboLocalPresent(f.row) {
				continue
			}
			var hash string
			if err := a.db.QueryRowContext(ctx, "SELECT digest FROM checksums WHERE request_id=?", f.row["id"]).Scan(&hash); err != nil || hash != str(row, "file_hash") {
				continue
			}
		}
		book := a.displayEdition(ctx, decode(f.row["data"]), origin, id, "book")
		return f, book, nil
	}
	return libraryAsset{}, nil, missing
}

// Check for a missing or truncated copy before announcing it. The download
// still checks the digest with verified before serving the file.
func (a *App) koboLocalPresent(row M) bool {
	name := str(row, "filename")
	if !filepath.IsLocal(name) || filepath.Base(name) != name {
		return false
	}
	root, err := os.OpenRoot(a.cfg.Downloads)
	if err != nil {
		return false
	}
	defer root.Close()
	info, err := root.Lstat(name)
	return err == nil && info.Mode().IsRegular() && info.Size() == number(row["bytes"])
}

func (a *App) koboList(ctx context.Context, u user, shelf bool, page int64) (M, error) {
	device, err := a.koboDeviceStatus(ctx, u.ID, a.canSyncReading(u.ID))
	if err != nil {
		return nil, err
	}
	rows, err := a.query(ctx, koboRows+" ORDER BY created DESC,id DESC", u.ID)
	if err != nil {
		return nil, err
	}
	total := len(rows)
	index, pages := 0, 1
	if shelf {
		// Select first. Source permissions, local file stats and progress can
		// involve multiple queries per EPUB, even for an unavailable file.
		pages = max(1, (total+koboPageSize-1)/koboPageSize)
		index = int(max(0, min(page, int64(pages-1))))
		start := index * koboPageSize
		rows = rows[start:min(total, start+koboPageSize)]
	}
	progress := yes(device["progress"]) && yes(device["canProgress"])
	items := make([]M, 0, len(rows))
	for _, row := range rows {
		asset, book, e := a.koboSource(ctx, u, row)
		if e != nil && !errors.Is(e, missing) && !errors.Is(e, forbidden) {
			return nil, e
		}
		id := str(row, "book_id")
		item := M{"id": row["id"], "book": id, "title": book["title"], "author": book["author"], "bytes": row["size"], "sent": row["sent"], "available": e == nil}
		if progress && e == nil {
			if !koboCanLocate(row, asset.ref) {
				item["reselect"] = true
			} else {
				place, err := a.koboPlace(ctx, u.ID, row, asset.ref)
				if err != nil {
					return nil, err
				}
				if place.changed > 0 {
					item["progress"], item["changed"], item["fromKobo"] = place.percent, place.changed, place.viaKobo
				}
			}
		}
		items = append(items, item)
	}
	if shelf {
		p := panel{lang: a.interfaceLanguage(ctx, u)}
		p.koboShelf(device, a.canManageInstance(u), items, total, index, pages)
		return M{"html": p.String(), "page": index}, nil
	}
	out := M{"items": items}
	if a.koboBase() == "" {
		p := panel{lang: a.interfaceLanguage(ctx, u)}
		p.koboUnavailable(a.canManageInstance(u))
		out["notice"] = p.String()
	}
	return out, nil
}
