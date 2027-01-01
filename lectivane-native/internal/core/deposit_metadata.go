package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Never publish client-supplied IDs, URLs, internal flags or delivery options.
var depositLimits = map[string]int{"title": 300, "author": 250, "description": 2400, "year": 4, "language": 50, "publisher": 120, "genre": 80, "pages": 9, "seriesName": 180, "seriesNumber": 14, "isbn": 40}

func depositFields(b M) M {
	out := M{}
	for k, maxLen := range depositLimits {
		v := limit(b[k], maxLen)
		switch k {
		case "description":
			v = cleanSynopsis(v)
		case "isbn":
			v = releaseISBN(v)
		case "language":
			v = first(langNames[code(v)], v)
		case "seriesNumber":
			v = volumeNumber(v)
		case "pages":
			if number(v) <= 0 {
				continue
			}
		case "year":
			if !printingYear.MatchString(v) {
				continue
			}
		case "author":
			if v == "Auteur inconnu" {
				continue
			}
		}
		if v != "" {
			out[k] = v
		}
	}
	setSeries(out)
	delete(out, "seriesId")
	return out
}
func depositFormat(ext string) string {
	if compatible("audio", ext) {
		return "audio"
	}
	return "book"
}
func depositKind(b M, ext string, kinds []string) string {
	hint := mediaProfile(b, depositFormat(ext))
	if ext == "epub" && hint == "book" && b["layoutHint"] == "manga" {
		hint = "manga"
	}
	if slices.Contains(kinds, hint) {
		return hint
	}
	return ""
}

func depositPicture(c M) string {
	if pic := mcpPublicCover(c); pic != "" {
		return pic
	}
	u, err := url.Parse(str(c, "cover"))
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !among(u.Host, "cdn.myanimelist.net", "s4.anilist.co", "s.anilist.co", "comicvine.gamespot.com", "comicvine1.cbsistatic.com") {
		return ""
	}
	return u.String()
}

func depositCandidate(b, c M, format string) (M, int) {
	if !slices.Contains(stringsOf(c["formats"]), format) && str(c, "preferred") != format {
		return nil, 0
	}
	if alt := obj(c[format+"Edition"]); len(alt) > 0 {
		c = combine(c, alt)
	}
	item := depositFields(c)
	if str(item, "title") == "" {
		return nil, 0
	}
	id, other := str(b, "isbn"), str(item, "isbn")
	if id != "" && other != "" && id != other {
		return nil, 0
	}
	if n, m := str(b, "seriesNumber"), first(str(item, "seriesNumber"), volumeNumber(str(c, "seriesNumber"))); n != "" && m != "" && n != m {
		return nil, 0
	}
	if x, y := code(b["language"]), code(item["language"]); x != "" && y != "" && x != y {
		return nil, 0
	}
	if x, y := genreKind(str(b, "genre")), genreKind(str(item, "genre")); x != "" && y != "" && x != y {
		return nil, 0
	}
	if x, y := str(b, "author"), str(item, "author"); x != "" && y != "" && !synopsisAuthors(x, y) {
		return nil, 0
	}
	same := id != "" && other == id
	if !same && synopsisTitle(b) != synopsisTitle(item) {
		return nil, 0
	}
	rank := 1
	match := mcpMatch(b, combine(item, M{"preferred": format}), format)
	if same && (match == "isbn" || str(b, "title") == id || str(b, "title") == "Sans titre") {
		rank = 3
	} else if match == "title_author" {
		rank = 2
	}
	if pic := depositPicture(c); pic != "" {
		item["cover"] = pic
	}
	item["provider"] = limit(c["provider"], 60)
	item["rank"] = rank
	return item, rank*100 + len(item)
}

func (a *App) depositSuggestions(ctx context.Context, b M, ext string) ([]M, error) {
	format := depositFormat(ext)
	items := []M{}
	byKey := map[string]int{}
	var rankings []int
	add := func(c M) {
		item, score := depositCandidate(b, c, format)
		if score == 0 {
			return
		}
		key := workKey(item) + "|" + str(item, "isbn") + "|" + str(item, "year") + "|" + str(item, "publisher") + "|" + str(item, "seriesNumber") + "|" + genreKind(str(item, "genre"))
		if n, ok := byKey[key]; ok {
			if rankings[n] < score {
				items[n], rankings[n] = item, score
			}
			return
		}
		byKey[key] = len(items)
		items = append(items, item)
		rankings = append(rankings, score)
	}
	id, title, author := str(b, "isbn"), str(b, "title"), str(b, "author")
	key := canonical(title) + "|"
	rows, e := a.query(ctx, "SELECT b.data"+cachedMetadata+`AND ((?1<>'' AND b.isbn=?1) OR (b.work>=?2 AND b.work<?3)) ORDER BY b.isbn=?1 DESC,b.updated DESC LIMIT 40`, id, key, canonical(title)+"}")
	if e != nil {
		return nil, e
	}
	for _, r := range rows {
		add(decode(r["data"]))
	}
	complete := slices.ContainsFunc(items, func(c M) bool { return number(c["rank"]) == 3 && str(c, "description") != "" && str(c, "cover") != "" })
	q := first(id, limit(strings.TrimSpace(title+" "+author), 140))
	if !complete && !a.cfg.Offline && !privateMetadata.MatchString(q) && q != "Sans titre" && len([]rune(q)) > 1 {
		// Restrict background lookups to catalogue sources. No indexer or server
		// receives the file, the original filename, the path, or account details.
		jobs := map[string]func() ([]M, error){}
		providers := []string{"google", "hardcover", "bnf", "applebooks", "openlibrary"}
		if format == "audio" {
			providers = []string{"applebooks", "hardcover", "librivox"}
		} else if id == "" && (among(ext, "cbz", "cbr") || genreKind(str(b, "genre")) != "") {
			providers = []string{"comicvine", "mangadex", "anilist", "jikan", "google", "hardcover", "bnf"}
			q = limit(title, 140)
		}
		job, cancel := context.WithTimeout(ctx, 9*time.Second)
		defer cancel()
		for _, provider := range providers {
			cfg := a.config(provider)
			if !enabled(cfg, provider) {
				continue
			}
			jobs[provider] = func() ([]M, error) {
				if provider == "applebooks" {
					return a.appleSearch(job, q, "any", format)
				}
				return a.metadataResults(job, provider, cfg, q, "any", true)
			}
		}
		remote, _ := a.collect(job, jobs)
		slices.SortFunc(remote, func(x, y M) int { return strings.Compare(str(x, "id"), str(y, "id")) })
		for _, c := range remote {
			add(c)
		}
	}
	slices.SortStableFunc(items, func(x, y M) int { return int(number(y["rank"])-number(x["rank"]))*100 + len(y) - len(x) })
	return items[:min(len(items), 5)], nil
}

// Keep the original values and offer all candidates for explicit review.
// For ambiguous editions, do not mix fields from several results.
func draftView(row M, kinds []string) M {
	var choices []M
	_ = json.Unmarshal([]byte(str(row, "choices")), &choices)
	base := decode(row["metadata"])
	ext := str(row, "extension")
	for _, choice := range choices {
		edition := combine(base, depositFields(choice))
		if str(choice, "genre") != "" && !mixedComics([]string{str(choice, "genre")}) {
			delete(edition, "layoutHint")
		}
		choice["mediaKind"] = depositKind(edition, ext, kinds)
	}
	selected := -1
	b := combine(base)
	if len(choices) > 0 && number(choices[0]["rank"]) >= 2 && (len(choices) == 1 || number(choices[0]["rank"]) > number(choices[1]["rank"])) {
		selected = 0
		b = combine(depositFields(choices[0]), base)
		if number(choices[0]["rank"]) == 3 && str(base, "title") == str(base, "isbn") {
			b["title"] = choices[0]["title"]
		}
	}
	// A title and author can identify a work, not its specific edition.
	kind := depositKind(base, ext, kinds)
	if depositFormat(ext) == "book" {
		if known := editionProfile(base, choices); known != "" {
			kind = ""
			if slices.Contains(kinds, known) {
				kind = known
			}
		}
	}
	return M{"token": row["token"], "name": row["label"], "bytes": row["bytes"], "ext": ext, "embedded": yes(row["has_cover"]), "base": base, "baseKind": depositKind(base, ext, kinds), "choices": choices, "selected": selected, "book": b, "kind": kind}
}

const draftSQL = `SELECT token,label,extension,bytes,digest,metadata,choices,jacket_isbn,cover IS NOT NULL AS has_cover FROM deposit_drafts WHERE user_id=? AND expires>? AND bytes>0 `

func (a *App) listDeposits(ctx context.Context, u user) ([]M, error) {
	rights, e := a.depositRights(ctx, a.db, u)
	if e != nil {
		return nil, e
	}
	return a.draftsFor(ctx, u, rights)
}

func (a *App) draftsFor(ctx context.Context, u user, rights map[string][]string) ([]M, error) {
	if len(rights) == 0 {
		return nil, forbidden
	}
	rows, e := a.query(ctx, draftSQL+"ORDER BY rowid", u.ID, now())
	if e != nil {
		return nil, e
	}
	list := []M{}
	for _, r := range rows {
		if kinds := rights[str(r, "extension")]; len(kinds) > 0 {
			list = append(list, draftView(r, kinds))
		}
	}
	return list, nil
}

func (a *App) lookupDeposit(ctx context.Context, u user, in M) (M, error) {
	token := str(in, "token")
	row, e := a.one(ctx, draftSQL+"AND token=?", u.ID, now(), token)
	if e != nil {
		return nil, e
	}
	ext := str(row, "extension")
	rights, e := a.depositRights(ctx, a.db, u)
	if e != nil {
		return nil, e
	}
	if len(rights[ext]) == 0 {
		return nil, forbidden
	}
	b := depositFields(obj(in["book"]))
	if str(b, "title") == "" && str(b, "isbn") == "" {
		return nil, invalid
	}
	if str(obj(in["book"]), "isbn") != "" && str(b, "isbn") == "" {
		return nil, bad("ISBN invalide.")
	}
	options, e := a.depositSuggestions(ctx, b, ext)
	if e != nil {
		return nil, e
	}
	row["choices"], row["metadata"] = encoded(options), encoded(b)
	var jacket []byte
	if from := str(row, "jacket_isbn"); from != "" && str(b, "isbn") != from {
		row["has_cover"], row["jacket_isbn"] = false, ""
	}
	if n := str(b, "isbn"); validISBN(n) && !yes(row["has_cover"]) && !slices.ContainsFunc(options, func(c M) bool { return str(c, "cover") != "" }) {
		f := depositFormat(ext)
		search, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		jacket = a.jacketData(search, combine(b, M{"id": "deposit:" + token, "formats": []string{f}, "preferred": f}), n, f, true)
		if len(jacket) > 0 {
			row["has_cover"], row["jacket_isbn"] = true, n
		}
	}
	e = a.write(ctx, func(tx *sql.Tx) error {
		current, e := a.depositRights(ctx, tx, u)
		if e != nil {
			return e
		}
		if len(current[ext]) == 0 {
			return forbidden
		}
		result, e := tx.Exec("UPDATE deposit_drafts SET choices=?,metadata=?,cover=CASE WHEN jacket_isbn<>? THEN ? ELSE cover END,jacket_isbn=? WHERE token=? AND user_id=? AND expires>?", row["choices"], row["metadata"], row["jacket_isbn"], jacket, row["jacket_isbn"], token, u.ID, now())
		if e != nil {
			return e
		}
		if n, _ := result.RowsAffected(); n == 0 {
			return missing
		}
		return nil
	})
	if e != nil {
		return nil, e
	}
	return draftView(row, rights[ext]), nil
}
