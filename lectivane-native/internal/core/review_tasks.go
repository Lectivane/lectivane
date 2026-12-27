package core

import (
	"context"
	"sync"
	"time"
)

const reviewSize = 8

type reviewScope struct {
	scope    string
	selected map[[3]string]bool
}

func reviewFilter(body M) (reviewScope, error) {
	f := reviewScope{scope: first(str(body, "scope"), "all"), selected: map[[3]string]bool{}}
	if !among(f.scope, "all", "missing", "selection") {
		return f, invalid
	}
	for k := range body {
		if !among(k, "scope", "selected") {
			return f, invalid
		}
	}
	if f.scope != "selection" {
		if _, ok := body["selected"]; ok {
			return f, invalid
		}
		return f, nil
	}
	entries := asList(body["selected"])
	if len(entries) < 1 || len(entries) > 50 {
		return f, invalid
	}
	for _, v := range entries {
		b := obj(v)
		k := [3]string{str(b, "origin"), str(b, "id"), str(b, "format")}
		if len(b) != 3 || (k[0] != "local" && !libraryID(k[0])) || k[1] == "" || !among(k[2], "book", "audio") || f.selected[k] {
			return f, invalid
		}
		f.selected[k] = true
	}
	return f, nil
}
func (f reviewScope) includes(origin, id, format string, b analysisBook) bool {
	switch f.scope {
	case "selection":
		return f.selected[[3]string{origin, id, format}]
	case "missing":
		return b.author == "" || b.title == "" || yes(b.data["provisional"]) || (str(b.data, "cover") == "" && str(b.data, "opdsCover") == "")
	default:
		return true
	}
}

// Only the owner can initiate a fixed task. Keep references, never a prompt,
// credentials, files, personal marks or a second persistent copy of the books.
type reviewQueue struct {
	sync.Mutex
	scope, lease               string
	refs                       []string
	at, added, skipped, leased int
	expires, until, seen       time.Time
	active, failed             bool
}

func (q *reviewQueue) clear() {
	q.scope = ""
	q.lease = ""
	q.refs = nil
	q.at = 0
	q.added = 0
	q.skipped = 0
	q.leased = 0
	q.active = false
	q.failed = false
	q.seen = time.Time{}
}
func (q *reviewQueue) status() M {
	if q.active && time.Now().After(q.expires) {
		q.active = false
		q.failed = true
		q.lease = ""
	}
	return M{"active": q.active, "scope": q.scope, "total": len(q.refs), "processed": q.at, "added": q.added, "skipped": q.skipped, "failed": q.failed, "worker": time.Since(q.seen) < 30*time.Second || q.active && q.lease != "" && time.Now().Before(q.until)}
}
func (a *App) reviewTask(ctx context.Context, u user, b M) (any, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	q := &a.reviews
	q.Lock()
	defer q.Unlock()
	if len(b) == 1 && str(b, "scope") == "status" {
		return q.status(), nil
	}
	if len(b) == 1 && str(b, "scope") == "stop" {
		q.clear()
		return q.status(), nil
	}
	f, err := reviewFilter(b)
	if err != nil {
		return nil, err
	}
	var enabled bool
	if err := a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM mcp_access WHERE proposals=1)").Scan(&enabled); err != nil || !enabled {
		return nil, forbidden
	}
	if yes(q.status()["active"]) {
		return nil, conflict("Une analyse est déjà en cours.")
	}
	rows, err := a.db.QueryContext(ctx, "SELECT l.rowid,l.origin,l.book_id,l.format,b.data"+sharedBooks+`
 AND NOT EXISTS(SELECT 1 FROM mcp_annotations a WHERE (a.origin,a.book_id,a.format)=(l.origin,l.book_id,l.format))
 AND NOT EXISTS(SELECT 1 FROM library_editions e WHERE (e.origin,e.book_id,e.format)=(l.origin,l.book_id,l.format))
 ORDER BY l.rowid DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var refs []string
	for rows.Next() {
		var row int64
		var origin, id, format, raw string
		if e := rows.Scan(&row, &origin, &id, &format, &raw); e != nil {
			return nil, e
		}
		if origin != "local" && !libraryID(origin) {
			continue
		}
		key := [3]string{origin, id, format}
		if f.scope == "selection" && !f.selected[key] {
			continue
		}
		book := decode(raw)
		if f.scope == "missing" && !f.includes(origin, id, format, analysisFeatures(book, format)) {
			continue
		}
		refs = append(refs, mcpRef(row, mcpFingerprint(origin, id, format, book)))
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	seen := q.seen
	q.clear()
	q.seen = seen
	q.scope = f.scope
	q.refs = refs
	q.active = len(refs) > 0
	q.expires = time.Now().Add(30 * time.Minute)
	return q.status(), nil
}

// Recheck membership and edits on each claim. Only restrained bibliographic
// fields leave the server. A worker cannot supply or fetch an arbitrary URL.
func (a *App) reviewItem(ctx context.Context, ref string) (M, error) {
	row, err := a.one(ctx, "SELECT l.origin,l.book_id,l.format,b.data"+sharedBooks+` AND l.rowid=?
 AND NOT EXISTS(SELECT 1 FROM mcp_annotations a WHERE (a.origin,a.book_id,a.format)=(l.origin,l.book_id,l.format))
 AND NOT EXISTS(SELECT 1 FROM library_editions e WHERE (e.origin,e.book_id,e.format)=(l.origin,l.book_id,l.format))`, mcpRow(ref))
	if e, ok := err.(fail); ok && e.code == 404 {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	b := decode(row["data"])
	format := str(row, "format")
	if mcpRef(mcpRow(ref), mcpFingerprint(str(row, "origin"), str(row, "book_id"), format, b)) != ref {
		return nil, nil
	}
	item := mcpFields(b)
	item["record"] = ref
	item["format"] = format
	item["hasCover"], item["missingFields"] = mcpHasCover(b), mcpMissing(b, format)
	editions, err := a.mcpEditions(ctx, b, format)
	if err != nil {
		return nil, err
	}
	for _, c := range editions {
		// The unattended relay only uses matching ISBNs and missing covers.
		if c["match"] != "isbn" {
			continue
		}
		delete(c, "description")
		if mcpHasCover(b) {
			delete(c, "coverRef")
		}
		item["editions"] = append(asList(item["editions"]), c)
	}
	return item, nil
}
func (a *App) reviewWorker(ctx context.Context, name string, args M, hash string) (M, error) {
	q := &a.reviews
	q.Lock()
	defer q.Unlock()
	var enabled bool
	if err := a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM mcp_access WHERE token_hash=? AND proposals=1)", hash).Scan(&enabled); err != nil || !enabled {
		return nil, forbidden
	}
	q.status()
	if name == "review_next" {
		if len(args) != 0 {
			return nil, invalid
		}
		q.seen = time.Now()
		if !q.active {
			return M{"done": true}, nil
		}
		if q.lease != "" && time.Now().Before(q.until) {
			return M{"busy": true}, nil
		}
		items := []M{}
		n := 0
		for q.at+n < len(q.refs) && len(items) < reviewSize && n < 40 {
			item, e := a.reviewItem(ctx, q.refs[q.at+n])
			if e != nil {
				return nil, e
			}
			if item != nil {
				items = append(items, item)
			}
			n++
		}
		if len(items) == 0 {
			q.at += n
			q.skipped += n
			q.active = q.at < len(q.refs)
			q.lease = ""
			return M{"done": !q.active, "busy": q.active}, nil
		}
		q.lease = random()
		q.leased = n
		q.until = time.Now().Add(3 * time.Minute)
		q.expires = time.Now().Add(30 * time.Minute)
		return M{"scope": q.scope, "lease": q.lease, "items": items}, nil
	}
	if !q.active || q.lease == "" || q.lease != str(args, "lease") || time.Now().After(q.until) {
		return nil, invalid
	}
	for k := range args {
		if !among(k, "items", "lease", "failed") {
			return nil, invalid
		}
	}
	items := asList(args["items"])
	if items == nil || len(items) > reviewSize {
		return nil, invalid
	}
	if yes(args["failed"]) {
		q.active = false
		q.failed = true
		q.lease = ""
		return M{"done": true, "failed": true}, nil
	}
	allowed := map[string]bool{}
	for _, ref := range q.refs[q.at : q.at+q.leased] {
		allowed[ref] = true
	}
	safe := []any{}
	skipped := 0
	for _, v := range items {
		proposal := obj(v)
		ref := str(proposal, "record")
		if !allowed[ref] || proposal["confidence"] == nil {
			return nil, invalid
		}
		delete(allowed, ref)
		record, e := a.reviewItem(ctx, ref)
		if e != nil {
			return nil, e
		}
		if record == nil {
			skipped++
			continue
		}
		// The assistant can select an existing verified jacket, never invent a
		// new identifier to make another edition look like a match.
		if proposal["illustrationRef"] != nil || proposal["isbn"] != nil || proposal["collection"] != nil {
			return nil, invalid
		}
		if cr := str(proposal, "coverRef"); cr != "" {
			found := false
			for _, c := range asList(record["editions"]) {
				if str(obj(c), "coverRef") == cr {
					found = true
				}
			}
			if !found {
				return nil, invalid
			}
		}
		safe = append(safe, v)
	}
	if len(safe) > 0 {
		if _, e := a.mcpPropose(ctx, safe, hash); e != nil {
			return nil, e
		}
	}
	q.skipped += skipped
	q.at += q.leased
	q.added += len(safe)
	q.active = q.at < len(q.refs)
	q.lease = ""
	q.seen = time.Now()
	return M{"done": !q.active, "count": len(safe)}, nil
}
