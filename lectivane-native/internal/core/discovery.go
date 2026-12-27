package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

const day int64 = 86400000

// Old server and per-reader layouts must keep their order and choices. Visitors
// do not get the shared inventory or even a list of the configured origins.
func recentLayout(rows []M, signedIn bool) []M {
	at := slices.IndexFunc(rows, func(row M) bool { return str(row, "id") == "recent" })
	if !signedIn && at >= 0 {
		return slices.Delete(slices.Clone(rows), at, at+1)
	}
	if !signedIn || at >= 0 {
		return rows
	}
	pos := slices.IndexFunc(rows, func(row M) bool { return str(row, "id") == "trending" })
	return slices.Insert(slices.Clone(rows), max(pos, 0), M{"id": "recent", "count": 6, "visible": true})
}

func (a *App) preferencesLayout(ctx context.Context, id int64, b M) error {
	summary, changeSummary := b["summaryLanguage"]
	if changeSummary && id != 0 {
		return forbidden
	}
	if changeSummary && !among(text(summary), "fr", "edition") {
		return invalid
	}
	var highlights M
	if config, ok := b["highlights"]; ok {
		if id != 0 {
			return forbidden
		}
		var err error
		highlights, err = highlightOptions(obj(config))
		if err != nil {
			return err
		}
		if key := strings.TrimSpace(str(obj(config), "serpKey")); key != "" {
			if len(key) > 160 || strings.ContainsAny(key, " \r\n\t") {
				return bad("Vérifiez la clé SerpApi.")
			}
			highlights["serpKey"] = key
		}
		if yes(obj(config)["clearKey"]) {
			highlights["serpKey"] = ""
		}
	}
	required, changeAccess := b["requireLogin"]
	if _, ok := required.(bool); changeAccess && (id != 0 || !ok) {
		return invalid
	}
	lang := str(b, "language")
	if b["language"] != nil && (id == 0 || lang != "any" && iso[lang] == "") {
		return bad("Langue inconnue.")
	}
	layout, has := b["layout"]
	rows := []M{}
	if layout != nil {
		valid := fieldList(defs.Layout, "id")
		shown := false
		for _, item := range asList(layout) {
			row := obj(item)
			key := str(row, "id")
			n := number(row["count"])
			i := slices.Index(valid, key)
			vis, ok := row["visible"].(bool)
			if i < 0 || !ok || !slices.Contains([]int64{3, 6, 12, 18, 24}, n) {
				return invalid
			}
			valid = slices.Delete(valid, i, i+1)
			shown = shown || vis
			entry := M{"id": key, "visible": vis, "count": n}
			// Absent inherits the server choice, [] explicitly includes all
			// present and future connections. Never accept a path or a user ID.
			if raw, exists := row["libraries"]; exists {
				list := asList(raw)
				if key != "recent" || list == nil || len(list) > 256 {
					return invalid
				}
				picked := []string{}
				for _, item := range list {
					origin, ok := item.(string)
					if !ok || (origin != "local" && !libraryID(origin)) || slices.Contains(picked, origin) {
						return invalid
					}
					picked = append(picked, origin)
				}
				entry["libraries"] = picked
			}
			if raw, exists := row["source"]; exists {
				source, ok := raw.(string)
				if !ok || !validSource(key, source) || key == "recent" && source != "" {
					return bad("Source incompatible avec cette rubrique.")
				}
				if source != "" {
					entry["source"] = source
				}
			}
			rows = append(rows, entry)
		}
		if !shown || len(valid) > 0 && !slices.Equal(valid, []string{"recent"}) {
			return bad("Conservez au moins une rubrique visible et toutes les rubriques dans la liste.")
		}
	}
	err := a.write(ctx, func(tx *sql.Tx) error {
		if changeSummary {
			if _, e := tx.Exec("UPDATE site_access SET summary_language=? WHERE id=1", summary); e != nil {
				return e
			}
		}
		if highlights != nil {
			if err := saveHighlightSettings(ctx, tx, highlights); err != nil {
				return err
			}
		}
		if changeAccess {
			if _, e := tx.Exec("UPDATE site_access SET require_login=? WHERE id=1", required); e != nil {
				return e
			}
		}
		if lang != "" {
			if _, e := tx.Exec("INSERT OR REPLACE INTO reading_languages VALUES(?,?)", id, lang); e != nil {
				return e
			}
		}
		if !has {
			return nil
		}
		if layout == nil {
			_, e := tx.Exec("DELETE FROM discovery_layouts WHERE owner=?", id)
			return e
		}
		_, e := tx.Exec("INSERT OR REPLACE INTO discovery_layouts VALUES(?,?)", id, encoded(rows))
		return e
	})
	if err == nil && highlights != nil {
		a.refreshHighlights(false)
		if !a.cfg.Offline {
			a.job("automatic-art", a.refreshAutomaticArt)
		}
	}
	return err
}
func recommend(favs, pool []M) []M {
	authors := map[string]bool{}
	genres := map[string]bool{}
	seen := map[string]bool{}
	scores := map[string]int{}
	order := map[string]string{}
	out := []M{}
	if len(favs) == 0 {
		return out
	}
	for _, b := range favs {
		seen[workKey(b)] = true
		authors[canonical(str(b, "author"))] = true
		genres[canonical(str(b, "genre"))] = true
		if str(b, "isbn") != "" {
			seen[str(b, "isbn")] = true
		}
	}
	delete(authors, "")
	delete(authors, "auteur inconnu")
	delete(genres, "")
	for _, b := range pool {
		key := workKey(b)
		if seen[key] || seen[str(b, "isbn")] {
			continue
		}
		seen[key] = true
		id := str(b, "id")
		if authors[canonical(str(b, "author"))] {
			scores[id] += 3
		}
		if genres[canonical(str(b, "genre"))] {
			scores[id]++
		}
		if scores[id] > 0 {
			order[id] = digest(text(now()/day) + key)
			out = append(out, b)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		x, y := str(out[i], "id"), str(out[j], "id")
		if scores[x] != scores[y] {
			return scores[x] > scores[y]
		}
		return order[x] < order[y]
	})
	return out
}
func (a *App) discover(ctx context.Context, u user, lang string, favorites []M, configs map[string]M) M {
	lang = first(lang, "any")
	defaults, layout := defs.Layout, []M{}
	prefs, _ := a.query(ctx, "SELECT owner,layout FROM discovery_layouts WHERE owner=0 OR owner=?", u.ID)
	for _, p := range prefs {
		var rows []M
		if json.Unmarshal([]byte(str(p, "layout")), &rows) == nil {
			if number(p["owner"]) == 0 {
				defaults = rows
			} else {
				layout = rows
			}
		}
	}
	defaults = recentLayout(defaults, u.ID != 0)
	if len(layout) == 0 {
		for _, row := range defaults {
			inherited := combine(row)
			delete(inherited, "source")
			delete(inherited, "libraries")
			layout = append(layout, inherited)
		}
	} else {
		layout = recentLayout(layout, u.ID != 0)
	}
	origins := []string{}
	if u.ID != 0 {
		origins = append(origins, "local")
		for _, key := range libraryKeys(configs) {
			if enabled(configs[key], key) {
				origins = append(origins, key)
			}
		}
	}
	status := M{}
	raw := map[string][]M{}
	for _, b := range defs.Catalogue {
		if book := inLanguage(b, lang); book != nil {
			raw["local"] = append(raw["local"], book)
		}
	}
	for id, provider := range feeds {
		active := enabled(configs[provider], provider)
		status[id] = M{"active": active, "failed": false, "refreshed": nil, "provider": provider}
	}
	info, _ := a.query(ctx, "SELECT id,refreshed,failed FROM discovery_feeds")
	for _, f := range info {
		m := obj(status[str(f, "id")])
		m["failed"] = yes(f["failed"])
		m["refreshed"] = f["refreshed"]
	}
	data, _ := a.query(ctx, `SELECT f.id,b.data FROM discovery_feeds f JOIN json_each(f.ids) ids JOIN books b ON b.id=ids.value ORDER BY f.id,ids.key`)
	for _, row := range data {
		id := str(row, "id")
		if !yes(obj(status[id])["active"]) {
			continue
		}
		b := inLanguage(visible(decode(row["data"])), lang)
		if b == nil {
			continue
		}
		raw[id] = append(raw[id], b)
	}
	sections, selected := chooseSections(layout, defaults, favorites, raw, status)
	if u.ID != 0 {
		requested, _ := a.query(ctx, `SELECT b.data,r.format,r.category,l.language FROM requests r JOIN books b ON r.book_id=b.id LEFT JOIN request_languages l ON l.request_id=r.id WHERE r.created>=? AND r.source IS NOT 'deposit' AND r.status NOT IN ('cancelled','rejected') AND (?2='any' OR l.language IS NULL OR l.language=?2) GROUP BY b.work,r.format,r.category ORDER BY count(*) DESC,max(r.id) DESC`, now()-30*day, lang)
		for _, r := range requested {
			b := visible(decode(r["data"]))
			if str(r, "language") != "" && lang != "any" && r["language"] != lang {
				continue
			}
			b["language"] = first(str(b, "language"), str(r, "language"))
			b["preferred"] = r["format"]
			if b = inLanguage(b, lang); b != nil && b["preferred"] == r["format"] {
				b["requestedCategory"] = r["category"]
				sections["requested"] = append(sections["requested"], b)
			}
		}
	}
	books := []M{}
	seen := map[string]bool{}
	rows := M{}
	for _, row := range defs.Layout {
		id := str(row, "id")
		if id == "recent" {
			continue
		} // Render from the reader's existing inventory.
		items := []M{}
		used := map[string]int{}
		for _, b := range sections[id] {
			key := str(b, "id")
			item := M{"id": key}
			formats := stringsOf(b["formats"])
			if id == "requested" {
				item["format"] = b["preferred"]
				category := first(str(b, "requestedCategory"), str(b, "preferred"))
				if category == "book" {
					category = first(genreKind(str(b, "genre")), category)
				}
				item["category"] = category
				formats = []string{category}
			}
			show := false
			for _, f := range formats {
				if used[f] < 24 {
					show = true
				}
				used[f]++
			}
			if !show {
				continue
			}
			if !seen[key] {
				books = append(books, b)
				seen[key] = true
			}
			items = append(items, item)
		}
		rows[id] = items
	}
	special := illustratedSections(raw, status, func(b M) {
		key := str(b, "id")
		if !seen[key] {
			seen[key] = true
			books = append(books, b)
		}
	})
	return M{"language": lang, "layout": layout, "defaults": defaults, "recentOrigins": origins, "status": status, "sources": selected, "special": special, "loading": a.busy("discovery"), "rows": rows, "books": books}
}
func (a *App) refresh(force bool) {
	if a.cfg.Offline {
		return
	}
	a.refreshHighlights(force)
	a.job("discovery", func(ctx context.Context) {
		// Search artwork for the new ranking once its titles are stored.
		defer a.job("automatic-art", a.refreshAutomaticArt)
		for _, id := range feedIDs {
			provider := feeds[id]
			if !a.on(provider) || ctx.Err() != nil {
				continue
			}
			var attempted, failed int64
			_ = a.db.QueryRowContext(ctx, "SELECT attempted,failed FROM discovery_feeds WHERE id=?", id).Scan(&attempted, &failed)
			if !force && now()-attempted < day && (failed == 0 || now()-attempted < 3600000) {
				continue
			}
			books, e := a.feed(ctx, id)
			if ctx.Err() != nil {
				return
			}
			if e != nil || len(books) == 0 {
				_ = a.exec(ctx, `INSERT INTO discovery_feeds(id,attempted,failed) VALUES(?,?,1) ON CONFLICT(id) DO UPDATE SET attempted=excluded.attempted,failed=1`, id, now())
				continue
			}
			if !a.on(provider) {
				continue
			}
			if provider == "applebooks" {
				a.keepAppleLanguages(ctx, books)
			}
			_ = a.write(ctx, func(tx *sql.Tx) error { return storeChart(tx, id, books) })
			a.notify("refresh")
			if provider == "applebooks" {
				a.job("apple-details:"+id, func(ctx context.Context) { a.enrichApple(ctx, books); a.notify("refresh") })
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(1100 * time.Millisecond):
			}
		}
	})
}

var applePage = regexp.MustCompile(`^https://books\.apple\.com/fr/(?:audio)?book/[^/?#]+/id\d+(?:\?[^#]*)?$`)
var appleLD = regexp.MustCompile(`(?is)<script\b[^>]*type=["']application/ld\+json["'][^>]*>(.*?)</script>`)
var appleLang = regexp.MustCompile(`(?i)>\s*LANGUE\s*</div>\s*<div class="book-badge__value">\s*([a-z-]+)\s*<`)

func (a *App) enrichApple(ctx context.Context, books []M) {
	for _, b := range books {
		uri := str(b, "applePage")
		if !applePage.MatchString(uri) || str(b, "language") != "" {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(1500 * time.Millisecond):
		}
		if !a.on("applebooks") {
			return
		}
		req, stop := context.WithTimeout(ctx, 7*time.Second)
		data, _, err := request(req, a.client, uri, nil, nil)
		stop()
		if err != nil {
			continue
		}
		appleMetadata(b, data)
		if str(b, "language") != "" {
			_ = a.saveBooks(ctx, []M{shape(b)})
		}
	}
}
func (a *App) feed(ctx context.Context, id string) ([]M, error) {
	if among(id, "mdTop", "jkTop", "alTop") {
		return a.mangaChart(ctx, feeds[id])
	}
	if feeds[id] == "hardcover" {
		return a.hardcoverFeed(ctx, id)
	}
	books := []M{}
	var data M
	if feeds[id] == "applebooks" {
		format, chart := "book", "toppaidebooks"
		if id == "audio" {
			format, chart = "audio", "topaudiobooks"
		}
		path := "/limit=100/json"
		if id == "illustrated" {
			path = "/limit=100/genre=9026/json"
		}
		if _, e := a.fetch(ctx, "https://itunes.apple.com/fr/rss/"+chart+path, nil, nil, &data); e != nil {
			return nil, e
		}
		for _, v := range asList(obj(data["feed"])["entry"]) {
			row := obj(v)
			label := func(k string) string { return plain(str(obj(row[k]), "label")) }
			ref := str(obj(obj(row["id"])["attributes"]), "im:id")
			published := limit(label("im:releaseDate"), 10)
			if !numeric.MatchString(ref) || label("im:name") == "" || label("im:artist") == "" || published > time.Now().Format(time.DateOnly) {
				continue
			}
			pics := fieldList(row["im:image"], "label")
			cover := ""
			if len(pics) > 0 {
				cover = pics[len(pics)-1]
				if u, e := webURL(cover); e == nil && strings.HasSuffix(u.Hostname(), ".mzstatic.com") {
					cover = cover[:strings.LastIndex(cover, "/")] + "/360x540bb.jpg"
				} else {
					cover = ""
				}
			}
			b := shape(M{"id": "apple:" + ref, "title": label("im:name"), "author": label("im:artist"), "published": published, "year": published, "genre": str(obj(obj(row["category"])["attributes"]), "label"), "publisher": label("im:publisher"), "description": label("summary"), "cover": cover, "formats": []string{format}, "provider": "Apple Books France"})
			if applePage.MatchString(label("id")) {
				b["applePage"] = label("id")
			}
			books = append(books, b)
		}
		return books, nil
	}
	params := url.Values{"q": {"language:fre AND ratings_count:[100 TO *]"}, "sort": {"rating"}, "lang": {"fr"}, "fields": {olFields}, "limit": {"36"}}
	if id == "rated" {
		if _, e := a.fetch(ctx, "https://openlibrary.org/search.json?"+params.Encode(), nil, nil, &data); e != nil {
			return nil, e
		}
		for _, v := range asList(data["docs"]) {
			w := obj(v)
			if b := openBook(w, "fr"); b != nil && number(w["ratings_count"]) >= 100 {
				books = append(books, b)
			}
		}
		return books, nil
	}
	if _, e := a.fetch(ctx, "https://openlibrary.org/trending/daily.json?limit=36&lang=fr", nil, nil, &data); e != nil {
		return nil, e
	}
	keys := fieldList(data["works"], "key")
	related := map[string]M{}
	if len(keys) > 0 {
		params.Del("sort")
		params.Set("q", "key:("+strings.Join(keys, " OR ")+")")
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(1100 * time.Millisecond):
		}
		var details M
		if _, e := a.fetch(ctx, "https://openlibrary.org/search.json?"+params.Encode(), nil, nil, &details); e == nil {
			for _, v := range asList(details["docs"]) {
				related[str(obj(v), "key")] = obj(v)
			}
		}
	}
	for _, v := range asList(data["works"]) {
		w := obj(v)
		if m := related[str(w, "key")]; m != nil {
			w = m
		}
		if b := openBook(w, "any"); b != nil {
			books = append(books, b)
		}
	}
	return books, nil
}
