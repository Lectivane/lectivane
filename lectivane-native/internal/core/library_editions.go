package core

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"
)

// An edition describes a single copy. Never replace the book ID, its source
// record, its category, permissions, series membership or download history.
type editionCopy struct {
	origin, id, format, revision string
}
type editionPreview struct {
	copy     editionCopy
	user     int64
	expires  time.Time
	original string
	items    map[string]M
}

func editionKey(b M) editionCopy {
	return editionCopy{str(b, "origin"), str(b, "id"), str(b, "format"), str(b, "revision")}
}

const managedOriginsSQL = `(SELECT cs.id FROM community_servers cs
 JOIN community_managers cm ON cm.user_id=cs.manager JOIN users manager ON manager.id=cm.user_id
 WHERE cs.approved=1 AND cs.retired=0 AND manager.enabled=1 AND cs.manager=?)`

func (a *App) editableCopy(ctx context.Context, tx *sql.Tx, u user, k editionCopy) (M, M, error) {
	if !among(k.format, "book", "audio") || k.id == "" || (k.origin != "local" && !libraryID(k.origin)) {
		return nil, nil, invalid
	}
	if u.Admin != 1 || a.ownerID.Load() != 0 && u.ID != a.ownerID.Load() {
		if u.Role != "manager" || !namedServer(k.origin) {
			return nil, nil, forbidden
		}
		var own bool
		if e := tx.QueryRowContext(ctx, "SELECT ? IN "+managedOriginsSQL, k.origin, u.ID).Scan(&own); e != nil {
			return nil, nil, e
		}
		if !own {
			return nil, nil, forbidden
		}
	}
	var raw, cur, rev, name, pos string
	e := tx.QueryRowContext(ctx, `SELECT b.data,coalesce(d.data,'{}'),coalesce(d.revision,''),coalesce(s.name,''),coalesce(sl.position,'')
 FROM library l JOIN books b ON b.id=l.book_id
 LEFT JOIN library_editions d USING(origin,book_id,format)
 LEFT JOIN series_links sl ON sl.book_id=l.book_id LEFT JOIN series_catalog s ON s.id=sl.series_id
 WHERE l.origin=? AND l.book_id=? AND l.format=?
 AND (l.origin<>'local' OR EXISTS (SELECT 1 FROM requests r JOIN checksums c ON c.request_id=r.id
 WHERE r.book_id=l.book_id AND r.format=l.format AND r.status='done' AND r.filename<>'' AND r.bytes>0))`, k.origin, k.id, k.format).Scan(&raw, &cur, &rev, &name, &pos)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, nil, missing
	}
	if e != nil {
		return nil, nil, e
	}
	if rev != k.revision {
		return nil, nil, conflict("Cette fiche a changé. Rouvrez-la avant de corriger son édition.")
	}
	book := decode(raw)
	if name != "" {
		book["seriesName"], book["seriesNumber"] = name, pos
	}
	return book, decode(cur), nil
}

func matchesEdition(s *shelfSeries, pos, f string, original, b M, requestedISBN string) bool {
	if yes(b["provisional"]) || yes(b["mangaSeries"]) || str(b, "title") == "" || !slices.Contains(stringsOf(b["formats"]), f) {
		return false
	}
	if requestedISBN != "" && isbn(str(b, "isbn")) != requestedISBN {
		return false
	}
	if pos != "" {
		if n := str(b, "seriesNumber"); n != "" && n != pos {
			return false
		}
		if name := str(b, "seriesName"); name != "" && !s.named(name) {
			return false
		}
		if referenceMatchesVolume(s, pos, f, b) {
			return true
		}
	}
	x, y := str(original, "author"), str(b, "author")
	if !among(x, "", "Auteur inconnu") && !among(y, "", "Auteur inconnu") && !packAuthor(x, y) && !compatibleWriters(x, y) {
		return false
	}
	if requestedISBN != "" {
		return true
	}
	return canonical(str(original, "title")) == canonical(str(b, "title"))
}

func (a *App) readEdition(ctx context.Context, u user, k editionCopy) (M, M, error) {
	tx, e := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return nil, nil, e
	}
	original, correction, e := a.editableCopy(ctx, tx, u, k)
	if err := tx.Rollback(); e == nil {
		e = err
	}
	return original, correction, e
}

func editionSeries(original M) (*shelfSeries, string) {
	pos := volumeNumber(str(original, "seriesNumber"))
	name := str(original, "seriesName")
	if name == "" || pos == "" {
		name, pos = str(original, "title"), ""
	}
	s := &shelfSeries{name: name, author: str(original, "author"), lang: code(original["language"]), numbered: map[string]*shelfVolume{pos: {book: original}}}
	return s, pos
}

func (a *App) findEditions(ctx context.Context, u user, b M) (any, error) {
	k := editionKey(b)
	original, _, e := a.readEdition(ctx, u, k)
	if e != nil {
		return nil, e
	}
	s, pos := editionSeries(original)
	matches, problems, e := a.referenceCandidates(ctx, u, b, s, pos, k.format, original)
	if e != nil {
		return nil, e
	}
	result := M{"books": []M{}, "errors": problems}
	if len(matches) == 0 {
		return result, nil
	}
	preview := editionPreview{k, u.ID, time.Now().Add(10 * time.Minute), editionIdentity(original), map[string]M{}}
	items := []M{}
	for _, candidate := range matches[:min(len(matches), 60)] {
		record := visible(candidate)
		preview.items[str(record, "id")] = record
		items = append(items, record)
	}
	lookup := random()
	a.lock.Lock()
	defer a.lock.Unlock()
	for key, p := range a.editionLookups {
		if time.Now().After(p.expires) {
			delete(a.editionLookups, key)
		}
	}
	if len(a.editionLookups) >= 64 {
		var oldest string
		for key, p := range a.editionLookups {
			if oldest == "" || p.expires.Before(a.editionLookups[oldest].expires) {
				oldest = key
			}
		}
		delete(a.editionLookups, oldest)
	}
	a.editionLookups[lookup] = preview
	result["lookup"], result["books"] = lookup, items
	return result, nil
}

func editionIdentity(b M) string {
	return encoded([]any{b["title"], b["author"], b["seriesName"], b["seriesNumber"], b["isbn"], b["year"]})
}

var editionFields = []string{"title", "author", "year", "publisher", "isbn", "pages", "description", "cover", "translator", "narrator", "duration", "rating"}

func (a *App) displayEdition(ctx context.Context, b M, origin, id, format string) M {
	var raw, revision string
	if a.db.QueryRowContext(ctx, "SELECT data,revision FROM library_editions WHERE origin=? AND book_id=? AND format=?", origin, id, format).Scan(&raw, &revision) == nil {
		applyEdition(b, decode(raw), format, revision)
	}
	return b
}

func applyEdition(book, edition M, format, revision string) {
	if revision == "" {
		return
	}
	book["editionRevision"] = revision
	book["editionSource"] = edition["provider"]
	if str(edition, "id") != "" {
		for _, field := range editionFields {
			if value := str(edition, field); value != "" && (field != "author" || value != "Auteur inconnu") {
				book[field] = value
			} else if !among(field, "title", "author") {
				delete(book, field)
			}
		}
		delete(book, "opdsCover")
		delete(book, "art")
		delete(book, format+"Edition")
	} else {
		book["year"] = edition["year"]
	}
}

func (a *App) correctEdition(ctx context.Context, u user, b M) error {
	k := editionKey(b)
	err := a.write(ctx, func(tx *sql.Tx) error {
		original, previous, err := a.editableCopy(ctx, tx, u, k)
		if err != nil {
			return err
		}
		action := "Édition corrigée"
		var data M
		switch str(b, "action") {
		case "restore":
			if k.revision == "" {
				return invalid
			}
			_, err = tx.Exec("DELETE FROM library_editions WHERE origin=? AND book_id=? AND format=?", k.origin, k.id, k.format)
			action = "Édition d’origine restaurée"
		case "year":
			year := str(b, "year")
			if len(year) != 4 || number(year) < 1000 || number(year) > int64(time.Now().Year()+5) {
				return bad("Vérifiez l’année de parution.")
			}
			data = combine(previous, M{"year": year})
		case "select":
			a.lock.Lock()
			preview, ok := a.editionLookups[str(b, "lookup")]
			a.lock.Unlock()
			if !ok || preview.user != u.ID || preview.copy != k || time.Now().After(preview.expires) || preview.original != editionIdentity(original) {
				return conflict("La recherche a expiré ou l’exemplaire a changé. Relancez la recherche.")
			}
			match := preview.items[str(b, "choice")]
			if match == nil {
				return invalid
			}
			data = M{"provider": match["provider"], "id": match["id"]}
			for _, key := range editionFields {
				if v := str(match, key); v != "" {
					data[key] = v
				}
			}
		default:
			return invalid
		}
		if data != nil {
			_, err = tx.Exec(`INSERT INTO library_editions(origin,book_id,format,revision,data) VALUES(?,?,?,?,?)
    ON CONFLICT(origin,book_id,format) DO UPDATE SET revision=excluded.revision,data=excluded.data`, k.origin, k.id, k.format, random()[:20], encoded(data))
		}
		if err != nil {
			return err
		}
		return logEvent(tx, u.ID, action, k.origin+" · "+k.id+" · "+k.format)
	})
	if err == nil {
		a.lock.Lock()
		for key, preview := range a.editionLookups {
			if preview.copy == k {
				delete(a.editionLookups, key)
			}
		}
		a.lock.Unlock()
	}
	return err
}
