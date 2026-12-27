package core

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
)

// OPDS sometimes reports the filename we sent as the title, with no author.
// Resolve it only against a completed delivery to that exact server. Projection
// keeps the remote ID, cover, access rules and edition metadata independent.
var importTitle = regexp.MustCompile(`(?i)^(.+?)\s+\[LV-([1-9]\d{0,18})\](?:\s*\(\d{4}\))?(?:\.[a-z0-9]{2,5})?$`)

type deliveredCopy struct {
	book         M
	format, kind string
}
type copyIndex struct {
	local      map[string]string
	deliveries map[string]deliveredCopy
}

func indexCopies(ctx context.Context, tx *sql.Tx) (copyIndex, error) {
	c := copyIndex{map[string]string{}, map[string]deliveredCopy{}}
	rows, err := tx.QueryContext(ctx, `SELECT r.id,r.book_id,r.format,r.category,r.filename IS NOT NULL AND r.filename<>'',
 coalesce(i.target,''),CASE WHEN i.target IS NOT NULL THEN b.data ELSE '' END
 FROM requests r JOIN books b ON b.id=r.book_id
 LEFT JOIN imports i ON i.request_id=r.id AND i.target<>'email' AND i.status IN ('accepted','delivered','confirmed')
 WHERE r.status='done' AND (r.filename<>'' OR i.target IS NOT NULL) ORDER BY r.updated,r.id`)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	for rows.Next() {
		var request, id, format, kind, target, data string
		var local bool
		if err := rows.Scan(&request, &id, &format, &kind, &local, &target, &data); err != nil {
			return c, err
		}
		if local && format == "book" && among(kind, "manga", "bd", "book") {
			c.local[id] = kind
		}
		if target != "" {
			c.deliveries[target+":"+request] = deliveredCopy{decode(data), format, kind}
		}
	}
	return c, rows.Err()
}

func (c copyIndex) project(rec *entry) {
	if rec.Origin == "local" {
		if len(c.local) == 0 || rec.Format != "book" {
			return
		}
		b := decode(string(rec.Book))
		if k := c.local[str(b, "id")]; k != "" {
			b["copyCategory"] = k
			rec.Book = []byte(encoded(b))
		}
		return
	}
	if len(c.deliveries) == 0 || !strings.Contains(string(rec.Book), "[LV-") {
		return
	}
	b := decode(string(rec.Book))
	m := importTitle.FindStringSubmatch(strings.TrimSpace(str(b, "title")))
	if m == nil {
		return
	}
	d, ok := c.deliveries[rec.Origin+":"+m[2]]
	if !ok || d.format != rec.Format {
		return
	}
	source := d.book
	author, title := str(source, "author"), str(source, "title")
	if title == "" || among(canonical(author), "", "auteur inconnu", "unknown", "anonymous", "anonyme") {
		return
	}
	credit := str(b, "author")
	if !among(canonical(credit), "", "auteur inconnu", "unknown") && authorSignature(credit) != authorSignature(author) {
		return
	}
	// A marker can be present in files imported from a different instance.
	// Require the complete title and author, even when the ISBN matches.
	stem := canonical(m[1])
	if stem != canonical(author+" - "+title) && (stem != canonical(title) || authorSignature(credit) != authorSignature(author)) {
		return
	}
	if incompatibleCopy(b, source, d.kind) {
		return
	}
	for _, k := range []string{"title", "author", "seriesName", "seriesNumber", "seriesId"} {
		if v := str(source, k); v != "" {
			b[k] = source[k]
		}
	}
	b["copyCategory"] = d.kind
	rec.Book = []byte(encoded(b))
}

func incompatibleCopy(b, source M, kind string) bool {
	if x, y := volumeNumber(str(b, "seriesNumber")), volumeNumber(str(source, "seriesNumber")); x != "" && y != "" && x != y {
		return true
	}
	if x, y := isbn(str(b, "isbn")), isbn(str(source, "isbn")); x != "" && y != "" && x != y {
		return true
	}
	shelf := str(b, "archiveShelf")
	return shelf != "" && shelf != kind
}
