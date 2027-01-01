package core

import (
	"context"
	"database/sql"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Disposable thumbnails live outside the catalogue. FULL auto-vacuum returns
// free pages at commit, without locking or rewriting the main database.
const coverBudget int64 = 256 << 20
const defaultCoverDays int64 = 30

type coverDisk struct {
	db           *sql.DB
	path         string
	mu           sync.Mutex
	epoch        atomic.Uint64
	days, budget int64
}

func (s *Store) openCoverDisk(ctx context.Context, dir string, maxMB int64) {
	d := &s.thumbs
	d.days, d.budget = number(s.config("coverCache")["days"]), coverBudget
	if maxMB > 0 {
		d.budget = maxMB << 20
	}
	if d.days < 1 || d.days > 365 {
		d.days = defaultCoverDays
	}
	d.path = filepath.Join(dir, "lectivane-covers.sqlite")
	path := filepath.ToSlash(d.path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	uri := (&url.URL{Scheme: "file", Path: path}).String()
	db, e := sql.Open("sqlite", uri+"?_pragma=busy_timeout(3000)&_pragma=secure_delete(OFF)")
	if e != nil {
		return
	}
	db.SetMaxOpenConns(1)
	if _, e = db.ExecContext(ctx, `PRAGMA auto_vacuum=FULL;
 PRAGMA journal_mode=DELETE;
 CREATE TABLE IF NOT EXISTS covers (
  id INTEGER PRIMARY KEY AUTOINCREMENT, cache_key TEXT UNIQUE NOT NULL,
  source TEXT NOT NULL, created INTEGER NOT NULL, deadline INTEGER NOT NULL,
  touched INTEGER NOT NULL, size INTEGER NOT NULL, picture BLOB
 );
 CREATE INDEX IF NOT EXISTS cover_age ON covers(touched,id);
 CREATE INDEX IF NOT EXISTS cover_stats ON covers(size,id);
 CREATE INDEX IF NOT EXISTS cover_created ON covers(created);
 CREATE INDEX IF NOT EXISTS cover_deadline ON covers(deadline);`); e != nil {
		_ = db.Close()
		return
	}
	d.db = db
	d.sweep(ctx)
	// Apply a reduced deployment budget even before the next insertion.
	if tx, err := db.BeginTx(ctx, nil); err == nil {
		defer tx.Rollback()
		if d.trim(ctx, tx, 0) == nil {
			_ = tx.Commit()
		}
	}
}

func (d *coverDisk) sweep(ctx context.Context) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.db != nil {
		_ = d.expire(ctx)
	}
}
func (d *coverDisk) expire(ctx context.Context) error {
	t := now()
	_, err := d.db.ExecContext(ctx, "DELETE FROM covers WHERE created<=? OR deadline<=?", t-d.days*day, t)
	return err
}

func (d *coverDisk) get(ctx context.Context, key string) (string, []byte, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.db == nil {
		return "", nil, false
	}
	var source string
	var pic []byte
	var touched int64
	t := now()
	err := d.db.QueryRowContext(ctx, "SELECT source,picture,touched FROM covers WHERE cache_key=? AND created>? AND deadline>?", key, t-d.days*day, t).Scan(&source, &pic, &touched)
	if err != nil {
		return "", nil, false
	}
	// A popular title shouldn't turn each page view into a disk write.
	if t-touched >= 3600000 {
		_, _ = d.db.ExecContext(ctx, "UPDATE covers SET touched=? WHERE cache_key=?", t, key)
	}
	return source, pic, true
}

func (d *coverDisk) put(ctx context.Context, key, source string, picture []byte, deadline int64, epoch uint64) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	t := now()
	if d.db == nil || d.epoch.Load() != epoch || deadline <= t || int64(len(picture)) > min(1<<20, d.budget) {
		return nil
	}
	tx, e := d.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `INSERT OR REPLACE INTO covers(cache_key,source,created,deadline,touched,size,picture) VALUES(?,?,?,?,?,?,?)`, key, source, t, deadline, t, len(picture), picture); e != nil {
		return e
	}
	if e = d.trim(ctx, tx, int64(len(picture))); e != nil {
		return e
	}
	return tx.Commit()
}

func (d *coverDisk) trim(ctx context.Context, tx *sql.Tx, inserted int64) error {
	var e error
	var count, total int64
	if e = tx.QueryRowContext(ctx, "SELECT count(*),coalesce(sum(size),0) FROM covers").Scan(&count, &total); e != nil {
		return e
	}
	if total > d.budget || count > 20000 {
		// Keep the most recently viewed entries that fit. Leave room for a
		// batch of new thumbnails rather than evicting on every insert.
		_, e = tx.ExecContext(ctx, `DELETE FROM covers WHERE id IN (
    SELECT id FROM (SELECT id, sum(size) OVER recent AS used, row_number() OVER recent AS pos
    FROM covers WINDOW recent AS (ORDER BY touched DESC,id DESC)) WHERE used>? OR pos>19000)`, max(inserted, d.budget*95/100))
		if e != nil {
			return e
		}
	}
	return nil
}

// A provider can impose a shorter lifetime, including no storage at all.
func coverDeadline(h http.Header) int64 {
	t := now()
	until := t + 365*day
	if exp := h.Get("Expires"); exp != "" {
		parsed, err := http.ParseTime(exp)
		if err != nil {
			return 0
		}
		until = min(until, parsed.UnixMilli())
	}
	age := max(0, number(h.Get("Age")))
	for v := range strings.SplitSeq(strings.ToLower(strings.Join(h.Values("Cache-Control"), ",")), ",") {
		name, val, _ := strings.Cut(strings.TrimSpace(v), "=")
		switch strings.TrimSpace(name) {
		case "no-store", "private", "no-cache":
			return 0
		case "max-age", "s-maxage":
			seconds, err := strconv.ParseInt(strings.Trim(strings.TrimSpace(val), "\""), 10, 64)
			if err != nil || seconds <= age {
				return 0
			}
			until = min(until, t+min(seconds-age, 365*86400)*1000)
		}
	}
	return until
}

func (d *coverDisk) stats(ctx context.Context) (M, error) {
	var count, size, last int64
	if err := d.db.QueryRowContext(ctx, `SELECT coalesce(sum(size>0),0),coalesce(sum(size),0),coalesce(max(id),0) FROM covers`).Scan(&count, &size, &last); err != nil {
		return nil, err
	}
	f, err := os.Stat(d.path)
	if err != nil {
		return nil, err
	}
	return M{"count": count, "bytes": size, "disk": f.Size(), "through": last, "days": d.days, "limit": d.budget}, nil
}

func (a *App) coverSettings(ctx context.Context, u user, b M) (M, error) {
	if !a.depositOwner(u) {
		return nil, forbidden
	}
	d := &a.thumbs
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.db == nil {
		return nil, fail{503, "Cache des jaquettes indisponible."}
	}
	switch str(b, "action") {
	case "preview":
		return d.stats(ctx)
	case "save":
		days := number(b["days"])
		if days < 1 || days > 365 {
			return nil, invalid
		}
		if err := a.put(ctx, "coverCache", M{"days": days}); err != nil {
			return nil, err
		}
		d.days = days
		if err := d.expire(ctx); err != nil {
			return nil, err
		}
		return d.stats(ctx)
	case "clear":
		// Only remove rows included in the owner's preview. Newer inserts have
		// a higher AUTOINCREMENT id, even if a previous purge emptied the table.
		last := number(b["through"])
		if last < 1 || b["confirm"] != true {
			return nil, invalid
		}
		before, err := d.stats(ctx)
		if err != nil {
			return nil, err
		}
		d.epoch.Add(1)
		if _, err = d.db.ExecContext(ctx, "DELETE FROM covers WHERE id<=?", last); err != nil {
			return nil, err
		}
		after, err := d.stats(ctx)
		if err != nil {
			return nil, err
		}
		return M{"before": before, "after": after, "removed": number(before["count"]) - number(after["count"]), "freed": max(0, number(before["disk"])-number(after["disk"]))}, nil
	default:
		return nil, invalid
	}
}

func (a *App) metadataCover(ctx context.Context, w http.ResponseWriter, r *http.Request, u user) error {
	id, format := r.URL.Query().Get("id"), r.URL.Query().Get("format")
	prefix, _, _ := strings.Cut(id, ":")
	p := synopsisIDs[prefix]
	switch prefix {
	case "mangadex", "anilist", "jikan":
		p = prefix
	case "cv":
		p = "comicvine"
	}
	if len(id) > 350 || !among(format, "book", "audio") || p == "" || !a.on(p) || u.ID == 0 && !publicMetadata(p) {
		return missing
	}
	b, e := a.book(ctx, id)
	if e != nil {
		return missing
	}
	src := first(str(obj(b[format+"Edition"]), "cover"), str(b, "cover"))
	if !allowedCover(p, src) {
		return missing
	}
	key := digest(p + "\n" + src)
	ctx, cancel := context.WithTimeout(ctx, 16*time.Second)
	defer cancel()
	unlock, err := a.lockJacket(ctx, key)
	if err != nil {
		return serveJacket(w, r, nil)
	}
	defer unlock()
	d := &a.thumbs
	epoch := d.epoch.Load()
	_, pic, hit := d.get(ctx, key)
	if !hit && !a.cfg.Offline {
		select {
		case a.jacketSlots <- struct{}{}:
			defer func() { <-a.jacketSlots }()
		case <-ctx.Done():
			return serveJacket(w, r, nil)
		}
		var until int64
		pic, until = a.jacketJPEG(ctx, p, src)
		if len(pic) > 0 {
			_ = d.put(ctx, key, p, pic, until, epoch)
		}
	}
	return serveJacket(w, r, pic)
}

func serveJacket(w http.ResponseWriter, r *http.Request, pic []byte) error {
	// A known, authorized edition can legitimately have no picture. An empty
	// image triggers the browser fallback without reporting a missing route.
	if len(pic) == 0 {
		w.Header().Set("Cache-Control", "private, no-store")
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	w.Header().Set("Content-Type", "image/jpeg")
	return writeCover(w, r.Header.Get("If-None-Match"), pic)
}
func writeCover(w http.ResponseWriter, match string, pic []byte) error {
	tag := "\"" + digest(string(pic)) + "\""
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", tag)
	if match == tag {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	_, _ = w.Write(pic)
	return nil
}

func (a *App) lockJacket(ctx context.Context, key string) (func(), error) {
	return a.jacketLocks.lock(ctx, key)
}
