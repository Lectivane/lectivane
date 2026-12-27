package core

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// This operation is deliberately separate from removing a request. No file
// paths, library URLs or checksums are accepted from the browser.
type spaceItem struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Author   string `json:"author"`
	Bytes    int64  `json:"bytes"`
	Ext      string `json:"ext"`
	Origin   string `json:"origin"`
	Ref      string `json:"ref"`
	row      M
	asset    libraryAsset
	remoteID string
}

const spaceSafe = `r.status='done' AND r.filename<>'' AND r.bytes>0
 AND NOT EXISTS(SELECT 1 FROM imports i WHERE i.request_id=r.id AND i.status IN ('offered','deferred','queued','running'))
 AND NOT EXISTS(SELECT 1 FROM deposit_dispatch d WHERE d.request_id=r.id)
 AND NOT EXISTS(SELECT 1 FROM requests other WHERE other.filename=r.filename AND other.id<>r.id)
 AND NOT EXISTS(SELECT 1 FROM mail_links m WHERE m.expires>? AND
 (m.request_id=r.id OR (json_extract(m.file_ref,'$.origin')='local' AND json_extract(m.file_ref,'$.id')=r.book_id)))`

func (a *App) spaceItems(ctx context.Context, u user, only int64) ([]spaceItem, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	items := []spaceItem{}
	rows, err := a.query(ctx, `SELECT r.id,r.book_id,r.user_id,r.format,r.category,r.filename,r.bytes,r.updated,h.digest
 FROM requests r JOIN checksums h ON h.request_id=r.id WHERE `+spaceSafe+` AND (?=0 OR r.id=?) ORDER BY r.bytes DESC`, now(), only, only)
	if err != nil || len(rows) == 0 {
		return items, err
	}
	_, raw, err := a.library(ctx, u.ID, "")
	if err != nil {
		return nil, err
	}
	var library []entry
	if err = json.Unmarshal(raw, &library); err != nil {
		return nil, err
	}
	local := map[string]M{}
	others := map[string][]entry{}
	for _, rec := range library {
		if strings.HasPrefix(rec.Origin, "personal:") {
			continue
		}
		b := decode(string(rec.Book))
		if rec.Origin == "local" {
			local[rec.Format+":"+str(b, "id")] = b
			continue
		}
		if libraryID(rec.Origin) {
			k := rec.Format + ":" + workKey(b)
			others[k] = append(others[k], rec)
		}
	}
	root, e := os.OpenRoot(a.cfg.Downloads)
	if e != nil {
		return items, nil
	}
	defer root.Close()
	shared := yes(a.config("communityLocal")["shareFiles"])
	for _, r := range rows {
		f, id, name := str(r, "format"), str(r, "book_id"), str(r, "filename")
		size := number(r["bytes"])
		if !filepath.IsLocal(name) || filepath.Base(name) != name || len(str(r, "digest")) != 64 {
			continue
		}
		info, e := root.Lstat(name)
		if e != nil || !info.Mode().IsRegular() || info.Size() != size {
			continue
		}
		book := local[f+":"+id]
		if book == nil || str(book, "title") == "" || among(canonical(str(book, "author")), "", "auteur inconnu", "anonyme", "unknown") {
			continue
		}
	candidates:
		for _, rec := range others[f+":"+workKey(book)] {
			other := decode(string(rec.Book))
			if x, y := volumeNumber(str(book, "seriesNumber")), volumeNumber(str(other, "seriesNumber")); x != "" && y != "" && x != y {
				continue
			}
			remoteID := str(other, "id")
			assets, e := a.availableFiles(ctx, u, rec.Origin, remoteID, f)
			if e != nil {
				continue
			}
			for _, asset := range assets {
				if asset.uri == "" || (asset.ext != "original" && asset.ext != extension(name)) {
					continue
				}
				// Avoid replacing a community copy with an owner's private OPDS access.
				if (shared || number(r["user_id"]) != u.ID) && !yes(asset.config["shareFiles"]) {
					continue
				}
				item := spaceItem{ID: number(r["id"]), Bytes: size, Title: str(book, "title"), Author: str(book, "author"), Ext: extension(name), Origin: rec.Origin, row: r, asset: asset, remoteID: remoteID}
				item.Ref = digest(encoded([]any{a.instance, u.ID, r, rec.Origin, remoteID, asset.ref, workKey(book), asset.config}))
				items = append(items, item)
				break candidates
			}
		}
	}
	return items, nil
}

// Stream and compare the bytes without creating a second full-size local PDF.
func (a *App) identicalRemote(ctx context.Context, item spaceItem) bool {
	cl := &http.Client{Transport: a.client.Transport, CheckRedirect: noRedirect, Timeout: 5 * time.Minute}
	h, err := a.assetHeaders(ctx, item.asset.config, true)
	if err != nil {
		return false
	}
	res, err := httpRequest(ctx, cl, http.MethodGet, item.asset.uri, h, nil)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength >= 0 && res.ContentLength != item.Bytes {
		return false
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(res.Body, item.Bytes+1))
	return err == nil && n == item.Bytes && hex.EncodeToString(hash.Sum(nil)) == str(item.row, "digest")
}

func (a *App) releaseSpace(ctx context.Context, u user, b M) (any, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	id := number(b["id"])
	if b["confirm"] != true || id < 1 || len(str(b, "ref")) != 64 {
		return nil, invalid
	}
	if _, busy := a.synchronizing.LoadOrStore("library-space", true); busy {
		return nil, conflict("Une vérification est déjà en cours.")
	}
	defer a.synchronizing.Delete("library-space")
	changed := conflict("La copie ou ses accès ont changé. Relancez la vérification.")
	items, e := a.spaceItems(ctx, u, id)
	if e != nil {
		return nil, e
	}
	if len(items) != 1 || items[0].Ref != b["ref"] {
		return nil, changed
	}
	item := items[0]
	if !a.identicalRemote(ctx, item) {
		return nil, conflict("Copie distante inaccessible ou différente. Le fichier local est conservé.")
	}
	f, e := a.verified(ctx, item.row)
	if e != nil {
		return nil, changed
	}
	info, e := f.Stat()
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return nil, e
	}
	root, e := os.OpenRoot(a.cfg.Downloads)
	if e != nil {
		return nil, e
	}
	defer root.Close()
	name := str(item.row, "filename")
	stage := ".release-" + random()
	rename := root.Rename
	if runtime.GOOS == "windows" {
		// Root.Rename can fail with ERROR_INVALID_HANDLE on Windows.
		// Both names have been restricted to single components in Downloads.
		rename = func(from, to string) error {
			return os.Rename(filepath.Join(a.cfg.Downloads, from), filepath.Join(a.cfg.Downloads, to))
		}
	}
	staged := false
	// Recheck the specific holding, permissions, operations and file after the network read.
	items, e = a.spaceItems(ctx, u, id)
	if e != nil || len(items) != 1 || items[0].Ref != item.Ref {
		return nil, changed
	}
	e = a.write(ctx, func(tx *sql.Tx) error {
		var ok bool
		err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM requests r JOIN checksums c ON c.request_id=r.id
   WHERE `+spaceSafe+` AND r.id=? AND r.filename=? AND c.digest=? AND r.bytes=?
    AND EXISTS(SELECT 1 FROM library WHERE origin=? AND book_id=? AND format=r.format)
    AND EXISTS(SELECT 1 FROM users WHERE id=? AND enabled=1 AND admin=1))`, now(), id, name, item.row["digest"], item.Bytes, item.Origin, item.remoteID, u.ID).Scan(&ok)
		if err != nil || !ok {
			return changed
		}
		if _, err = tx.Exec("DELETE FROM checksums WHERE request_id=?", id); err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE requests SET filename=NULL,released_at=?,updated=? WHERE id=?", now(), now(), id); err != nil {
			return err
		}
		if _, err = tx.Exec(`DELETE FROM library WHERE origin='local' AND book_id=? AND format=? AND NOT EXISTS(
    SELECT 1 FROM requests r JOIN checksums c ON c.request_id=r.id WHERE r.book_id=library.book_id AND r.format=library.format AND r.status='done' AND r.filename<>'')`, item.row["book_id"], item.row["format"]); err != nil {
			return err
		}
		if err = logEvent(tx, u.ID, "Copie locale retirée", text(id)); err != nil {
			return err
		}
		onDisk, err := root.Lstat(name)
		if err != nil || !onDisk.Mode().IsRegular() || !os.SameFile(info, onDisk) || info.Size() != onDisk.Size() || !info.ModTime().Equal(onDisk.ModTime()) {
			return changed
		}
		if err = rename(name, stage); err != nil {
			return err
		}
		staged = true
		return nil
	})
	if e != nil {
		if staged {
			if err := rename(stage, name); err != nil {
				return nil, err
			}
		}
		return nil, e
	}
	if e = root.Remove(stage); e != nil {
		return nil, e
	}
	return M{"bytes": item.Bytes}, nil
}
