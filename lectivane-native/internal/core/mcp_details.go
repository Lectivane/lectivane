package core

import (
	"context"
	"database/sql"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Use the same display overrides as the UI. A second audit must not keep
// reporting a missing field already supplied by an approved correction.
const mcpRecords = `SELECT l.rowid,l.origin,l.book_id,l.format,b.data,
 (e.revision IS NOT NULL OR EXISTS(SELECT 1 FROM mcp_annotations p WHERE (p.origin,p.book_id,p.format)=(l.origin,l.book_id,l.format))) AS protected,
 coalesce(e.revision,'') AS revision,coalesce(e.data,'') AS manual,coalesce(a.fingerprint,'') AS stamp,coalesce(a.changes,'') AS changes
 FROM library l JOIN books b ON b.id=l.book_id
 LEFT JOIN library_editions e ON (e.origin,e.book_id,e.format)=(l.origin,l.book_id,l.format)
 LEFT JOIN mcp_annotations a ON (a.origin,a.book_id,a.format)=(l.origin,l.book_id,l.format) AND a.approved=1
 WHERE l.origin NOT LIKE 'personal:%'`

func mcpProjection(b M, origin, id, format, revision, manual, stamp, changes string) M {
	if revision != "" {
		applyEdition(b, decode(manual), format, revision)
	} else if stamp != "" && stamp == mcpFingerprint(origin, id, format, b) {
		b = combine(b, decode(changes))
	}
	return b
}

var mcpFilters = []string{"any", "cover", "author", "isbn", "year", "genre", "publisher", "language", "pages", "description"}
var googleCoverID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)
var privateMetadata = regexp.MustCompile(`(?i)(://|www\.|@|\\|(?:^|\s)/[^ ]+/|lv_mcp_|[?&](?:key|token|password)=)`)

func mcpHasCover(b M) bool {
	return str(b, "cover") != "" || str(b, "opdsCover") != ""
}
func mcpMissing(b M, format string) []string {
	features := analysisFeatures(b, format)
	gaps := []string{}
	for _, field := range mcpFilters[1:] {
		absent := str(b, field) == ""
		switch field {
		case "cover":
			absent = !mcpHasCover(b)
		case "author":
			absent = features.author == ""
		case "isbn":
			absent = features.code == ""
		case "genre":
			absent = features.genre == ""
		case "year":
			absent = number(b[field]) < 1000 || number(b[field]) > 2200
		case "pages":
			absent = format == "book" && number(b[field]) < 1
		case "description":
			absent = cleanSynopsis(str(b, field)) == ""
		}
		if absent {
			gaps = append(gaps, field)
		}
	}
	return gaps
}

// Only public editions can supply synopsis text. Private catalogue notes,
// cover URLs, provider payloads and download links never reach the client.
func mcpPublicInfo(out, b M, id string) {
	prefix, _, _ := strings.Cut(id, ":")
	out["source"] = first(synopsisIDs[prefix], prefix)
	if s := cleanSynopsis(str(b, "description")); s != "" && !privateMetadata.MatchString(s) {
		out["description"] = limit(s, 1200)
	}
}

// Reject conflicting evidence even if an ISBN happens to match. A match by
// title and author is explicitly a lead, not proof of a particular edition.
func mcpMatch(b, c M, format string) string {
	if first(str(c, "preferred"), "book") != format {
		return ""
	}
	x, y := analysisFeatures(b, format), analysisFeatures(c, format)
	if x.title == "" || x.title != y.title || x.volume != y.volume || (x.kind != "" && y.kind != "" && x.kind != y.kind) {
		return ""
	}
	if x.author != "" && y.author != "" && x.author != y.author && !synopsisAuthors(str(b, "author"), str(c, "author")) {
		return ""
	}
	if lang, other := code(b["language"]), code(c["language"]); lang != "" && other != "" && lang != other {
		return ""
	}
	if x.code != "" {
		if x.code == y.code {
			return "isbn"
		}
		return ""
	}
	if x.author == "" || y.author == "" || (str(b, "year") != "" && str(c, "year") != "" && str(b, "year") != str(c, "year")) {
		return ""
	}
	return "title_author"
}

// For records without an ISBN an illustration is only a possible visual aid.
// It requires the same title, contributors, volume, language and medium, and
// cannot supply any bibliographic field or replace an existing cover.
func mcpIllustration(b, c M, format string) bool {
	if mcpHasCover(b) || mcpPublicCover(c) == "" || str(b, "isbn") != "" {
		return false
	}
	lang := code(b["language"])
	return lang != "" && lang == code(c["language"]) && analysisFeatures(b, format).author == analysisFeatures(c, format).author
}

func (a *App) mcpEditions(ctx context.Context, b M, format string) ([]M, error) {
	query := "SELECT b.rowid AS rid,b.id,b.data" + cachedMetadata
	key := workKey(b)
	if n := isbn(str(b, "isbn")); validISBN(n) {
		query += "AND b.isbn=?"
		key = n
	} else {
		query += "AND b.work=?"
	}
	rows, err := a.query(ctx, query+" ORDER BY b.rowid DESC LIMIT 32", key)
	if err != nil {
		return nil, err
	}
	editions := []M{}
	for _, row := range rows {
		id := str(row, "id")
		c := decode(row["data"])
		match := mcpMatch(b, c, format)
		if match == "" || id == str(b, "id") {
			continue
		}
		v := mcpFields(c)
		v["match"] = match
		mcpPublicInfo(v, c, id)
		if cover := mcpPublicCover(c); cover != "" {
			token := mcpRef(number(row["rid"]), digest(id+cover))
			if match == "isbn" {
				v["coverRef"] = token
			} else if mcpIllustration(b, c, format) {
				v["illustrationRef"] = token
			}
		}
		editions = append(editions, v)
		if len(editions) == 6 {
			break
		}
	}
	return editions, nil
}

func (a *App) mcpDetails(ctx context.Context, args M, online bool, hash string) (M, error) {
	ref := str(args, "record")
	if len(args) != 1 || len(ref) > 96 || mcpRow(ref) < 1 {
		return nil, invalid
	}
	row, err := a.one(ctx, mcpRecords+" AND l.rowid=?", mcpRow(ref))
	if err != nil {
		return nil, invalid
	}
	origin, id, format := str(row, "origin"), str(row, "book_id"), str(row, "format")
	b := mcpProjection(decode(row["data"]), origin, id, format, str(row, "revision"), str(row, "manual"), str(row, "stamp"), str(row, "changes"))
	if (origin != "local" && !libraryID(origin)) || ref != mcpRef(mcpRow(ref), mcpFingerprint(origin, id, format, b)) {
		return nil, invalid
	}
	out := mcpFields(b)
	out["record"], out["format"], out["hasCover"], out["missingFields"] = ref, format, mcpHasCover(b), mcpMissing(b, format)
	if yes(row["protected"]) {
		out["skipReview"] = true
	}
	editions, err := a.mcpEditions(ctx, b, format)
	if err != nil {
		return nil, err
	}
	info, err := a.mcpLookup(ctx, ref, b, format, online, hash)
	if err != nil {
		return nil, err
	}
	if info != nil {
		out["lookup"] = info["status"]
		for _, x := range asList(info["editions"]) {
			c := obj(x)
			match := mcpMatch(b, c, format)
			if match == "" {
				continue
			}
			v := mcpFields(c)
			v["source"], v["match"] = c["source"], match
			if c["description"] != nil {
				v["description"] = c["description"]
			}
			if mcpCachedCover(c) != "" && match == "isbn" {
				v["coverRef"] = lookupCoverRef(ref, c)
			} else if match == "title_author" && mcpIllustration(b, c, format) {
				v["illustrationRef"] = lookupCoverRef(ref, c)
			}
			// Merge the same edition from a local search and a public lookup.
			i := slices.IndexFunc(editions, func(e M) bool { return e["source"] == v["source"] && e["isbn"] == v["isbn"] && e["year"] == v["year"] })
			if i >= 0 {
				editions[i] = combine(editions[i], v)
			} else {
				editions = append(editions, v)
			}
		}
	}
	out["editions"] = editions
	return out, nil
}

func lookupCoverRef(ref string, c M) string { return "ext." + digest(ref+encoded(c)) }

func mcpCoverCandidate(tx *sql.Tx, ref, cr string) M {
	var data, source string
	if strings.HasPrefix(cr, "ext.") {
		if err := tx.QueryRow("SELECT data FROM mcp_lookups WHERE record=? AND expires>? AND EXISTS(SELECT 1 FROM mcp_access WHERE online=1)", ref, now()).Scan(&data); err != nil {
			return nil
		}
		for _, v := range asList(decode(data)["editions"]) {
			c := obj(v)
			if lookupCoverRef(ref, c) == cr {
				return c
			}
		}
		return nil
	}
	if err := tx.QueryRow("SELECT b.id,b.data"+cachedMetadata+"AND b.rowid=?", mcpRow(cr)).Scan(&source, &data); err != nil {
		return nil
	}
	c := decode(data)
	if cr != mcpRef(mcpRow(cr), digest(source+mcpPublicCover(c))) {
		return nil
	}
	mcpPublicInfo(c, c, source)
	return c
}

// Each external search starts from a verified shared record. The client cannot
// supply a query, provider, server or URL. Cache only the public fields needed
// for the comparison, separately from books and remote inventories.
func (a *App) mcpLookup(ctx context.Context, ref string, b M, format string, online bool, hash string) (M, error) {
	var raw string
	err := a.db.QueryRowContext(ctx, "SELECT data FROM mcp_lookups WHERE record=? AND expires>?", ref, now()).Scan(&raw)
	if err == nil {
		info := decode(raw)
		obj(info["status"])["cached"] = true
		return info, nil
	}
	if err != sql.ErrNoRows {
		return nil, err
	}
	if !online || a.cfg.Offline {
		return nil, nil
	}
	features := analysisFeatures(b, format)
	q := features.code
	status := M{"by": "isbn", "cached": false}
	result := M{"status": status}
	if q == "" {
		if features.title == "" || features.author == "" || privateMetadata.MatchString(str(b, "title")+" "+str(b, "author")) {
			status["reason"] = "insufficient_identifiers"
			return result, nil
		}
		status["by"] = "title_author"
		q = limit(features.title, 110) + " " + limit(canonical(str(b, "author")), 48)
	}
	jobs := map[string]func() ([]M, error){}
	providers := []string{}
	search, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	for _, p := range []string{"google", "openlibrary", "hardcover", "bnf", "applebooks"} {
		if format == "audio" && p != "applebooks" {
			continue
		}
		cfg := a.config(p)
		if !enabled(cfg, p) {
			continue
		}
		providers = append(providers, p)
		jobs[p] = func() ([]M, error) {
			if p == "applebooks" {
				return a.appleSearch(search, q, first(code(b["language"]), "any"), format)
			}
			return a.metadataResults(search, p, cfg, q, "any", true)
		}
	}
	status["sources"] = providers
	if len(jobs) == 0 {
		status["reason"] = "no_enabled_source"
		return result, nil
	}
	rows, problems := a.collect(search, jobs)
	slices.Sort(problems)
	status["unavailable"] = problems
	slices.SortFunc(rows, func(x, y M) int { return strings.Compare(str(x, "id"), str(y, "id")) })
	candidates := []M{}
	seen := map[string]bool{}
	for _, c := range rows {
		id := str(c, "id")
		if seen[id] || mcpMatch(b, c, format) == "" {
			continue
		}
		seen[id] = true
		v := mcpFields(c)
		mcpPublicInfo(v, c, id)
		v["preferred"] = format
		if cover := mcpPublicCover(c); cover != "" {
			v["cover"] = cover
		}
		candidates = append(candidates, v)
		if len(candidates) == 10 {
			break
		}
	}
	result["editions"] = candidates
	if len(candidates) == 0 && (len(problems) > 0 || search.Err() != nil) {
		return result, nil
	}
	err = a.write(ctx, func(tx *sql.Tx) error {
		var enabled bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM mcp_access WHERE token_hash=? AND online=1)", hash).Scan(&enabled); err != nil || !enabled {
			return forbidden
		}
		if _, err := tx.Exec("INSERT OR REPLACE INTO mcp_lookups(record,data,expires) VALUES(?,?,?)", ref, encoded(result), now()+day); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM mcp_lookups WHERE expires<=? OR rowid NOT IN (SELECT rowid FROM mcp_lookups ORDER BY rowid DESC LIMIT 500)", now())
		return err
	})
	return result, err
}
