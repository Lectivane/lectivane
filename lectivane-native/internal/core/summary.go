package core

import (
	"context"
	"encoding/xml"
	"regexp"
	"strings"
	"time"
)

// OPDS can contain plain text, HTML in CDATA, or inline XHTML. Ignore
// out-of-line content and binary attachments, even if a feed advertises them.
type opdsText string

func (v *opdsText) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	for _, a := range start.Attr {
		if a.Name.Local == "src" || a.Name.Local == "type" && !among(strings.ToLower(strings.Split(a.Value, ";")[0]), "", "text", "text/plain", "html", "text/html", "xhtml", "application/xhtml+xml", "string", "xsd:string") {
			return d.Skip()
		}
	}
	var out strings.Builder
	depth := 1
	for {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch x := tok.(type) {
		case xml.CharData:
			out.Write(x)
		case xml.StartElement:
			switch x.Name.Local {
			case "script", "style":
				if e := d.Skip(); e != nil {
					return e
				}
				continue
			case "br", "p", "div", "li":
				out.WriteByte(' ')
			}
			depth++
		case xml.EndElement:
			depth--
			if depth == 0 {
				*v = opdsText(out.String())
				return nil
			}
		}
	}
}

var synopsisBreaks = regexp.MustCompile(`(?i)<(?:br|/?p|/?div|/?li)(?:\s[^>]*)?/?>`)
var synopsisScripts = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>|<style\b[^>]*>.*?</style>`)
var versionStamp = regexp.MustCompile(`(?i)^version\s+[\d.]+(?:\s*[-–—]\s*\d{4}-\d\d-\d\d.*)?$`)

func cleanSynopsis(s string) string {
	if s == "" {
		return ""
	}
	s = plain(synopsisBreaks.ReplaceAllString(synopsisScripts.ReplaceAllString(s, " "), " "))
	s = limit(strings.Join(strings.Fields(s), " "), 2400)
	if versionStamp.MatchString(s) {
		return ""
	}
	switch canonical(s) {
	case "", "aucun resume", "aucune description", "aucune description disponible", "no description", "no description available", "resume non disponible", "non renseigne", "n a", "null":
		return ""
	}
	return s
}

// A numbered title may be prefixed with the cycle, or printed as
// "Series poche, Tome 01". Never strip the number without comparing it.
var editionSuffix = regexp.MustCompile(`(?i)[ ,.-]+(?:\(?tome|vol(?:ume)?|t)\.?\s*\d+(?:[.,]\d+)?\)?$`)

func synopsisTitle(b M) string {
	t := shortTitle(str(b, "title"))
	if str(b, "seriesNumber") != "" && editionSuffix.MatchString(t) {
		return strings.TrimSuffix(canonical(editionSuffix.ReplaceAllString(t, "")), " poche")
	}
	return canonical(t)
}

func synopsisAuthors(a, z string) bool {
	a, z = strings.ReplaceAll(a, " & ", ", "), strings.ReplaceAll(z, " & ", ", ")
	return sameWriter(a, z) || sameWriter(z, a)
}

// A title is never a sufficient key. An ISBN takes precedence unless the
// record contradicts the selected volume, language or author.
func synopsisRank(b, candidate M, lang string) int {
	if code(candidate["language"]) != lang || lang == "" {
		return 0
	}
	if n := str(b, "seriesNumber"); n != "" && str(candidate, "seriesNumber") != "" && n != str(candidate, "seriesNumber") {
		return 0
	}
	a, z := str(b, "author"), str(candidate, "author")
	known := a != "" && a != "Auteur inconnu" && z != "" && z != "Auteur inconnu"
	if known && !synopsisAuthors(a, z) {
		return 0
	}
	if synopsisTitle(b) == "" || synopsisTitle(b) != synopsisTitle(candidate) {
		return 0
	}
	if n := isbn(str(b, "isbn")); n != "" && n == isbn(str(candidate, "isbn")) {
		return 2
	}
	if !known {
		return 0
	}
	for _, pair := range [][2]M{{b, candidate}, {candidate, b}} {
		v, other := pair[0], pair[1]
		if str(v, "seriesNumber") != "" && str(other, "seriesNumber") == "" && (editionSuffix.MatchString(str(v, "title")) || synopsisTitle(v) == canonical(str(v, "seriesName"))) {
			return 0
		}
	}
	return 1
}

func bestSynopsis(b M, lang string, candidates []M) M {
	var best M
	score := 0
	ambiguous := false
	var work, volume, series string
	compare := func(previous, value string) string {
		if previous != "" && value != "" && previous != value {
			ambiguous = true
		}
		return first(previous, value)
	}
	for _, c := range candidates {
		rank := synopsisRank(b, c, lang)
		if rank == 0 || rank < score {
			continue
		}
		if rank > score {
			best, score, ambiguous = c, rank, false
			work, volume, series = "", "", ""
		}
		work = compare(work, str(c, "workId"))
		volume = compare(volume, str(c, "seriesNumber"))
		series = compare(series, cycleKey(str(c, "seriesName")))
		if str(best, "description") == "" && str(c, "description") != "" {
			best = c
		}
	}
	if ambiguous {
		return nil
	}
	return best
}

var synopsisProviders = []string{"google", "applebooks", "hardcover", "bnf", "openlibrary"}
var synopsisIDs = map[string]string{"hce": "hardcover", "hcs": "hardcover", "hc": "hardcover", "gb": "google", "apple": "applebooks", "ol": "openlibrary", "bnf": "bnf", "lv": "librivox", "pg": "gutenberg"}

func (a *App) localSynopsis(ctx context.Context, b M, lang string) (M, error) {
	// Both keys are indexed. Only synced/shared books and public metadata are
	// eligible. Personal marks, other users' requests and stale imports stay out.
	rows, e := a.query(ctx, `SELECT data, EXISTS(SELECT 1 FROM library l WHERE l.book_id=books.id AND origin NOT LIKE 'personal:%') AS shared
 FROM books WHERE (work=? OR (?2<>'' AND isbn=?2)) AND id<>?3 AND json_extract(data,'$.description') IS NOT NULL
 ORDER BY shared DESC,updated DESC LIMIT 32`, workKey(b), str(b, "isbn"), b["id"])
	if e != nil {
		return nil, e
	}
	var library, metadata []M
	for _, r := range rows {
		c := decode(r["data"])
		prefix, _, _ := strings.Cut(str(c, "id"), ":")
		if str(c, "description") == "" || prefix == "ol" {
			continue
		}
		if lang == "fr" {
			// A work-level description may be English on a French edition,
			// or French even when the provider did not tag the edition.
			if !likelySynopsisLanguage(str(c, "description"), lang) {
				continue
			}
			c["language"] = lang
		}
		if number(r["shared"]) == 1 && libraryID(prefix) && a.on(prefix) {
			library = append(library, c)
		} else if svc := synopsisIDs[prefix]; svc != "" && a.on(svc) {
			metadata = append(metadata, c)
		}
	}
	for _, group := range [][]M{library, metadata} {
		if v := bestSynopsis(b, lang, group); v != nil {
			if s := cleanSynopsis(str(v, "description")); s != "" {
				return M{"description": s, "source": v["provider"]}, nil
			}
		}
	}
	return nil, nil
}

func (a *App) summaryLanguage(ctx context.Context) string {
	var lang string
	if a.db.QueryRowContext(ctx, "SELECT summary_language FROM site_access WHERE id=1").Scan(&lang) != nil {
		return "edition"
	}
	return lang
}

func (a *App) bookSummary(ctx context.Context, u user, id string) (M, error) {
	if u.ID == 0 {
		return nil, unauthorized
	}
	prefix, _, _ := strings.Cut(id, ":")
	if id == "" || len(id) > 350 || prefix != "deposit" && !libraryID(prefix) && synopsisIDs[prefix] == "" {
		return nil, missing
	}
	b, err := a.book(ctx, id)
	if err != nil {
		return nil, err
	}
	if prefix == "deposit" {
		if _, e := a.one(ctx, "SELECT 1 FROM library WHERE origin='local' AND book_id=?", id); e != nil {
			return nil, missing
		}
	} else if libraryID(prefix) {
		if !a.on(prefix) {
			return nil, missing
		}
		if _, e := a.one(ctx, "SELECT 1 FROM library WHERE origin=? AND book_id=? LIMIT 1", prefix, id); e != nil {
			return nil, e
		}
	} else if !a.on(synopsisIDs[prefix]) {
		return nil, missing
	}
	preferFrench := a.summaryLanguage(ctx) == "fr"
	var original M
	if s := cleanSynopsis(str(b, "description")); s != "" && prefix != "ol" {
		detected := synopsisLanguage(s)
		original = M{"description": s, "source": b["provider"], "language": detected}
		if !preferFrench || detected == "fr" {
			return original, nil
		}
		original["original"] = true
	}
	lang := code(b["language"])
	if preferFrench {
		lang = "fr"
	}
	if lang == "" {
		if str(b, "language") != "" {
			return M{}, nil
		}
		lang = first(code(a.language(u.ID)), "fr")
	}
	result, e := a.resolveSummary(ctx, u, b, prefix, lang)
	if original != nil && str(result, "description") == "" && ctx.Err() == nil {
		return original, nil
	}
	if str(result, "description") != "" {
		result["language"] = synopsisLanguage(str(result, "description"))
	}
	return result, e
}

func (a *App) resolveSummary(ctx context.Context, u user, b M, prefix, lang string) (M, error) {
	id := str(b, "id")
	if local, e := a.localSynopsis(ctx, b, lang); e != nil || local != nil {
		return local, e
	}
	var active []string
	if prefix == "grimmory" && a.grimmorySummaryConfig() != nil {
		active = append(active, prefix)
	}
	for _, provider := range synopsisProviders {
		if a.on(provider) {
			active = append(active, provider)
		}
	}
	if len(active) == 0 {
		return M{}, nil
	}
	signature := digest(encoded([]any{"text-v2", workKey(b), b["isbn"], b["seriesName"], b["seriesNumber"], b["readerId"], active}))
	cache, err := a.query(ctx, `SELECT description,source,expires FROM book_summaries WHERE book_id=? AND language=? AND identity=? AND expires>?`, id, lang, signature, now())
	if err != nil {
		return nil, err
	}
	if len(cache) > 0 {
		return cache[0], nil
	}
	if a.cfg.Offline {
		return M{}, nil
	}
	select {
	case a.searchSlots <- struct{}{}:
		defer func() { <-a.searchSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	result, failed := a.lookupSynopsis(ctx, u.ID, b, lang, active)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	ttl := 7 * 24 * time.Hour
	if result["description"] == "" {
		ttl = 24 * time.Hour
		if failed {
			ttl = 15 * time.Minute
		}
	}
	result["expires"] = time.Now().Add(ttl).UnixMilli()
	err = a.exec(ctx, `INSERT INTO book_summaries(book_id,language,identity,description,source,expires)
 VALUES(?,?,?,?,?,?) ON CONFLICT(book_id,language) DO UPDATE SET identity=excluded.identity,description=excluded.description,source=excluded.source,expires=excluded.expires`,
		id, lang, signature, result["description"], result["source"], result["expires"])
	return result, err
}

// Reuse the shelf resolver for ambiguous series names and two numbering
// systems (a cycle and a subcycle). Only the actual owned copy can qualify.
func (a *App) synopsisEdition(ctx context.Context, uid int64, b M, lang string) M {
	if !hcSeriesEnabled(a.config("hardcover")) {
		return b
	}
	title := str(b, "title")
	if shortTitle(title) == title && !byline.MatchString(title) {
		if _, e := a.one(ctx, "SELECT 1 FROM series_metadata WHERE language=? AND outcome='matched' AND series_id=?", lang, collectionID(title)); e != nil {
			return b
		}
	}
	list, e := a.seriesSnapshot(ctx, uid, "")
	if e != nil {
		return b
	}
	format := str(b, "preferred")
	var selected M
	for _, s := range list {
		if s.lang != lang || s.metadata["status"] != "matched" {
			continue
		}
		for pos, slot := range s.numbered {
			if obj(slot.copies[format])["id"] != b["id"] {
				continue
			}
			ed := obj(slot.editions[format])
			if len(ed) == 0 {
				continue
			}
			if selected != nil {
				return b
			}
			if synopsisTitle(b) != synopsisTitle(ed) || !synopsisAuthors(str(b, "author"), str(ed, "author")) {
				if str(ed, "confirmedBy") == "" || !byline.MatchString(title) {
					return b
				}
			}
			selected = combine(b, M{"title": ed["title"], "author": ed["author"], "seriesNumber": pos, "seriesName": s.name, "isbn": first(str(b, "isbn"), str(ed, "isbn"))})
		}
	}
	if selected != nil {
		return selected
	}
	return b
}
