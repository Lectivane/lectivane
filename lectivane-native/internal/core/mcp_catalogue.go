package core

import (
	"context"
	"database/sql"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var mcpLengths = map[string]int{"record": 96, "title": 240, "author": 160, "isbn": 20, "year": 4, "genre": 80, "publisher": 120, "language": 50, "pages": 5, "description": 1200, "collection": 80, "coverRef": 96, "illustrationRef": 96, "reason": 400}

const sharedBooks = ` FROM library l JOIN books b ON b.id=l.book_id WHERE l.origin NOT LIKE 'personal:%' `
const cachedMetadata = ` FROM books b WHERE (b.id GLOB 'apple:*' OR b.id GLOB 'ol:*' OR b.id GLOB 'hc:*' OR b.id GLOB 'hce:*' OR b.id GLOB 'bnf:*' OR b.id GLOB 'gb:*' OR b.id GLOB 'google:*' OR b.id GLOB 'mangadex:*' OR b.id GLOB 'anilist:*' OR b.id GLOB 'jikan:*' OR b.id GLOB 'comicvine:*') `

func mcpFingerprint(origin, bookID, format string, b M) string {
	return digest(encoded([]string{origin, bookID, format, str(b, "title"), str(b, "author"), str(b, "isbn"), str(b, "seriesNumber")}))
}

func mcpRef(row int64, sig string) string { return text(row) + "." + sig }
func mcpRow(ref string) int64             { id, _, _ := strings.Cut(ref, "."); return number(id) }

var publicJacket = regexp.MustCompile(`^(is[0-9]+(-ssl)?\.mzstatic\.com|covers\.openlibrary\.org|assets\.hardcover\.app|books\.google\.com|uploads\.mangadex\.org)$`)

func mcpCachedCover(b M) string {
	if !validISBN(isbn(str(b, "isbn"))) {
		return ""
	}
	return mcpPublicCover(b)
}

func mcpPublicCover(b M) string {
	u, err := url.Parse(str(b, "cover"))
	if err == nil && u.Host == "covers.openlibrary.org" && u.RawQuery == "default=false" {
		u.RawQuery = ""
	}
	// Reconstruct only the public Google Books thumbnail parameters. Never
	// expose a key, signed query or arbitrary redirect in the review screen.
	if err == nil && u.Host == "books.google.com" && u.Path == "/books/content" && u.Query().Get("img") == "1" && googleCoverID.MatchString(u.Query().Get("id")) {
		u.RawQuery = url.Values{"id": {u.Query().Get("id")}, "img": {"1"}, "zoom": {"1"}}.Encode()
		if u.Scheme == "https" && u.User == nil && u.Fragment == "" {
			return u.String()
		}
	}
	if err != nil || u.Scheme != "https" || !publicJacket.MatchString(u.Host) || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	return u.String()
}

func mcpPublicField(b M, field string) string {
	value := limit(str(b, field), 240)
	if privateMetadata.MatchString(value) {
		return ""
	}
	return value
}

// Return a strict field allowlist, never server IDs, acquisition links, paths,
// opaque provider payloads, user records or the body of a library file.
func mcpFields(b M) M {
	result := M{}
	for _, k := range []string{"title", "author", "isbn", "year", "language", "publisher", "genre", "seriesName", "seriesNumber", "archiveShelf", "pages", "duration", "narrator"} {
		if value := mcpPublicField(b, k); value != "" {
			result[k] = value
		}
	}
	return result
}

func (a *App) mcpSearch(ctx context.Context, name string, args M) (M, error) {
	metadata := name == "find_metadata"
	for k, v := range args {
		if k == "query" {
			if s, ok := v.(string); !ok || utf8.RuneCountInString(s) > 160 {
				return nil, invalid
			}
		} else if k == "missing" && !metadata {
			if _, ok := v.(string); !ok || !among(text(v), mcpFilters...) {
				return nil, invalid
			}
		} else if k != "offset" {
			return nil, invalid
		}
	}
	offset := number(args["offset"])
	if v, ok := args["offset"]; ok && (offset < 0 || text(offset) != text(v) || offset > 1000000) {
		return nil, invalid
	}
	query := canonical(str(args, "query"))
	missing := str(args, "missing")
	if query == "" && metadata {
		return nil, invalid
	}
	if code := isbn(str(args, "query")); code != "" {
		query = code
	}
	var params []any
	stmt := mcpRecords + " ORDER BY l.rowid"
	if metadata {
		stmt = "SELECT b.rowid,'',b.id,'',b.data,0,'','','',''" + cachedMetadata + "ORDER BY b.rowid DESC"
	}
	// Skip already visited rows before decoding JSON during a complete scan.
	if !metadata && query == "" && offset > 0 {
		stmt += " LIMIT 9223372036854775807 OFFSET ?"
		params = append(params, offset)
		offset = 0
	}
	rows, err := a.db.QueryContext(ctx, stmt, params...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []M{}
	out := M{}
	nextOffset := number(args["offset"]) + 20
	for rows.Next() {
		var row int64
		var origin, id, format, raw string
		var protected bool
		var revision, manual, stamp, changes string
		if err := rows.Scan(&row, &origin, &id, &format, &raw, &protected, &revision, &manual, &stamp, &changes); err != nil {
			return nil, err
		}
		if !metadata && origin != "local" && !libraryID(origin) {
			if query == "" {
				nextOffset++
			}
			continue
		}
		b := decode(raw)
		if !metadata {
			b = mcpProjection(b, origin, id, format, revision, manual, stamp, changes)
		}
		if query != "" {
			// Search only what the MCP client is allowed to see.
			words := canonical(mcpPublicField(b, "title") + " " + mcpPublicField(b, "author") + " " + mcpPublicField(b, "seriesName") + " " + isbn(mcpPublicField(b, "isbn")))
			ok := true
			for w := range strings.FieldsSeq(query) {
				if !strings.Contains(words, w) {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
		}
		// When filtering by cover a full metadata analysis of every
		// illustrated record is unnecessary. Use the same cover predicate
		// as book_details (including authenticated OPDS covers).
		if missing == "cover" && mcpHasCover(b) {
			if query == "" {
				nextOffset++
			}
			continue
		}
		var gaps []string
		if missing != "" && missing != "cover" {
			gaps = mcpMissing(b, format)
			if missing == "any" && len(gaps) == 0 || missing != "any" && !among(missing, gaps...) {
				if query == "" {
					nextOffset++
				}
				continue
			}
		}
		if offset > 0 {
			offset--
			continue
		}
		if len(items) == 20 {
			out["nextOffset"] = nextOffset
			break
		}
		item := mcpFields(b)
		if metadata {
			mcpPublicInfo(item, b, id)
			if cover := mcpCachedCover(b); cover != "" {
				item["coverRef"] = mcpRef(row, digest(id+cover))
			}
		} else {
			item["record"] = mcpRef(row, mcpFingerprint(origin, id, format, b))
			item["format"] = format
			if protected {
				item["skipReview"] = true
			}
			if gaps == nil {
				gaps = mcpMissing(b, format)
			}
			item["hasCover"], item["missingFields"] = mcpHasCover(b), gaps
		}
		items = append(items, item)
	}
	out["items"] = items
	return out, rows.Err()
}

func insertProposal(tx *sql.Tx, args M) error {
	edits := M{}
	for key, v := range args {
		if key == "confidence" {
			if n, ok := v.(float64); !ok || n < 0 || n > 100 || float64(int(n)) != n {
				return invalid
			}
			continue
		}
		if key == "category" && among(text(v), "manga", "bd", "book") {
			edits[key] = v
			continue
		}
		s, ok := v.(string)
		s = strings.TrimSpace(s)
		if !ok || s == "" || utf8.RuneCountInString(s) > mcpLengths[key] || strings.IndexFunc(s, unicode.IsControl) != -1 {
			return invalid
		}
		if key != "record" {
			edits[key] = s
		}
	}
	ref := str(args, "record")
	if len(edits) < 2 || str(edits, "reason") == "" || mcpRow(ref) < 1 {
		return invalid
	}
	if s := str(edits, "isbn"); s != "" {
		if !validISBN(isbn(s)) {
			return invalid
		}
		edits["isbn"] = isbn(s)
	}
	if s := str(edits, "year"); s != "" && (number(s) < 1000 || number(s) > 2200) {
		return invalid
	}
	if s := str(edits, "pages"); s != "" && (number(s) < 1 || text(number(s)) != s) {
		return invalid
	}
	if s := str(edits, "language"); s != "" && code(s) == "" {
		return invalid
	}
	if s := str(edits, "description"); s != "" && (cleanSynopsis(s) == "" || strings.ContainsAny(s, "<>") || privateMetadata.MatchString(s)) {
		return invalid
	}
	var origin, id, format, raw string
	if err := tx.QueryRow("SELECT l.origin,l.book_id,l.format,b.data"+sharedBooks+"AND l.rowid=?", mcpRow(ref)).Scan(&origin, &id, &format, &raw); err != nil {
		return invalid
	}
	b := decode(raw)
	fp := mcpFingerprint(origin, id, format, b)
	if (origin != "local" && !libraryID(origin)) || ref != mcpRef(mcpRow(ref), fp) || (format == "audio" && edits["category"] != nil) {
		return invalid
	}
	evidence := M{}
	if cr := str(edits, "illustrationRef"); cr != "" {
		candidate := mcpCoverCandidate(tx, ref, cr)
		if len(edits) != 2 || mcpMatch(b, candidate, format) != "title_author" || !mcpIllustration(b, candidate, format) || args["confidence"] == nil {
			return invalid
		}
		evidence = M{"signal": "illustration", "source": candidate["source"], "publisher": candidate["publisher"], "year": candidate["year"], "isbn": candidate["isbn"]}
		edits["cover"] = mcpPublicCover(candidate)
		delete(edits, "illustrationRef")
	}
	if cr := str(edits, "coverRef"); cr != "" {
		candidate := mcpCoverCandidate(tx, ref, cr)
		cover := mcpCachedCover(candidate)
		expected := isbn(first(str(edits, "isbn"), str(b, "isbn")))
		if cover == "" || expected == "" || expected != isbn(str(candidate, "isbn")) || mcpMatch(b, candidate, format) != "isbn" {
			return invalid
		}
		edits["cover"] = cover
		delete(edits, "coverRef")
	}
	var manual bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM library_editions WHERE origin=? AND book_id=? AND format=?)", origin, id, format).Scan(&manual); err != nil || manual {
		return invalid
	}
	_, err := tx.Exec("INSERT INTO mcp_annotations(origin,book_id,format,fingerprint,changes,created,confidence,snapshot,evidence) VALUES(?,?,?,?,?,?,?,?,?)", origin, id, format, fp, encoded(edits), now(), args["confidence"], reviewSnapshot(raw, ""), encoded(evidence))
	return err
}

func (a *App) mcpPropose(ctx context.Context, items []any, hash string) (M, error) {
	if len(items) < 1 || len(items) > 20 {
		return nil, invalid
	}
	err := a.write(ctx, func(tx *sql.Tx) error {
		var enabled bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM mcp_access WHERE token_hash=? AND proposals=1)", hash).Scan(&enabled); err != nil || !enabled {
			return forbidden
		}
		// The unique constraint bounds the queue to one proposal per holding.
		for _, item := range items {
			if err := insertProposal(tx, obj(item)); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		a.notify("refresh")
	}
	return M{"pending": true, "count": len(items)}, err
}
