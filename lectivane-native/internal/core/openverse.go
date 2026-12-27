package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type openPicture struct {
	Title, Creator, License, Thumbnail, URL string
	Width, Height                           int
	Page                                    string `json:"foreign_landing_url"`
	Mature                                  bool
}

func (a *App) openRetry(ctx context.Context) int64 {
	var ts int64
	_ = a.db.QueryRowContext(ctx, "SELECT openverse_retry FROM highlight_feed WHERE id=1").Scan(&ts)
	return ts
}

func retryDate(header string) int64 {
	if seconds, e := strconv.ParseInt(header, 10, 32); e == nil && seconds > 0 {
		return now() + seconds*1000
	}
	if t, e := http.ParseTime(header); e == nil && t.UnixMilli() > now() {
		return t.UnixMilli()
	}
	return now() + 3600000
}

var verseLimited = fail{429, "Limite de recherches Openverse atteinte. Les recherches automatiques reprendront après le délai indiqué par Openverse. Vous pouvez utiliser Wikimedia Commons ou importer une image."}

// Both the editor and scheduled jobs use the same search cache and rate limit.
func (a *App) openPictures(ctx context.Context, q string, automatic bool) ([]openPicture, error) {
	a.verseGate.Lock()
	defer a.verseGate.Unlock()
	params := url.Values{"q": {q}, "page_size": {"20"}}
	if automatic {
		params.Set("license", "cc0,pdm")
	}
	key := digest(params.Encode())
	var cached string
	var result struct {
		Results []openPicture `json:"results"`
	}
	if e := a.db.QueryRowContext(ctx, "SELECT data FROM openverse_queries WHERE query=? AND expires>?", key, now()).Scan(&cached); e == nil && json.Unmarshal([]byte(cached), &result) == nil {
		return result.Results, nil
	}
	if a.openRetry(ctx) > now() {
		return nil, verseLimited
	}
	if a.cfg.Offline {
		return nil, missing
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.openverse.org/v1/images/?"+params.Encode(), nil)
	if err != nil {
		return nil, invalid
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Lectivane/"+a.cfg.Version)
	res, err := a.client.Do(req)
	unavailable := bad("Openverse est indisponible. Réessayez plus tard ou choisissez une autre source.")
	if err != nil {
		return nil, unavailable
	}
	defer res.Body.Close()
	if res.StatusCode == 429 {
		_ = a.exec(ctx, "UPDATE highlight_feed SET openverse_retry=? WHERE id=1", retryDate(res.Header.Get("Retry-After")))
		a.notify("refresh")
		return nil, verseLimited
	}
	if res.StatusCode != 200 {
		return nil, unavailable
	}
	data, err := readLimited(res.Body, 2<<20)
	if err != nil || json.Unmarshal(data, &result) != nil || result.Results == nil {
		return nil, unavailable
	}
	ttl := int64(7) * day
	if len(result.Results) == 0 {
		ttl = 6 * 3600000
	}
	_ = a.exec(ctx, "INSERT OR REPLACE INTO openverse_queries VALUES(?,?,?)", key, encoded(result), now()+ttl)
	_ = a.exec(ctx, "DELETE FROM openverse_queries WHERE expires<? OR query NOT IN (SELECT query FROM openverse_queries ORDER BY expires DESC LIMIT 100)", now())
	return result.Results, nil
}

// Only titles from public charts may be sent to Openverse. Personal feeds,
// library records, local classics and reader activity stay on this server.
const autoArtActive = "enabled=1 AND auto_art=1 AND source NOT IN ('local','gallery','feed','personal','requested')"

func panoramaQuery(b M) string {
	title := strings.Join(strings.Fields(str(b, "title")), " ")
	author := strings.Join(strings.Fields(str(b, "author")), " ")
	if title == "" {
		return ""
	}
	if among(canonical(author), "", "auteur inconnu", "unknown author") {
		return limit(title, 180)
	}
	return limit(title, 119) + " " + limit(author, 60)
}

var avoidCover = regexp.MustCompile(`\b(logo|couverture|cover|poster|portrait|text|texte|affiche|book|screenshot|banner|flyer|magazine|map)\b`)

func (a *App) findAutomatic(ctx context.Context, b M) error {
	query := panoramaQuery(b)
	if query == "" {
		return missing
	}
	results, err := a.openPictures(ctx, query, true)
	if err != nil {
		return err
	}
	var attempts int
	for _, p := range results {
		if p.Mature || !among(strings.ToLower(p.License), "cc0", "pdm") || !panoramic(p.Width, p.Height) || avoidCover.MatchString(canonical(p.Title)) || !artURL(p.Page) || !artURL(p.URL) || p.URL == b["cover"] {
			continue
		}
		if attempts >= 4 {
			break
		}
		attempts++
		_, original := openversePictures(p.Thumbnail, p.URL, p.Width, p.Height)
		img, err := a.downloadArt(ctx, artResult{original: original, panorama: true}, true)
		if err != nil {
			continue
		}
		if _, err = backgroundType(img); err != nil {
			continue
		}
		hash := digest(string(img))
		var duplicate bool
		if e := a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM automatic_art WHERE hash=? AND book_id<>? AND work<>'')", hash, b["id"]).Scan(&duplicate); e != nil {
			return e
		}
		if duplicate {
			continue
		}
		credit := strings.ToUpper(p.License) + " · " + limit(first(p.Creator, p.Title, "Openverse"), 80)
		return a.exec(ctx, `INSERT OR REPLACE INTO automatic_art(book_id,hash,picture,credit,page,attempted,work)
    SELECT ?,?,?,?,?,?,? WHERE EXISTS(SELECT 1 FROM highlight_feed WHERE `+autoArtActive+")", b["id"], hash, img, credit, p.Page, now(), workKey(b))
	}
	return missing
}

// Mirror the public (unfiltered) carousel. No arbitrary client-supplied book IDs.
func (a *App) automaticTitles(ctx context.Context, h M) []M {
	source := str(h, "source")
	switch {
	case str(h, "provider") != "":
		a.addHighlightRanking(ctx, h, "any")
		var out []M
		for _, v := range asList(h["ranked"]) {
			out = append(out, obj(v))
		}
		return out
	case among(source, "local", "gallery", "feed", "personal", "requested"):
		return nil
	}
	configs := map[string]M{}
	for _, p := range feeds {
		if configs[p] == nil {
			configs[p] = a.config(p)
		}
	}
	d := a.discover(ctx, user{}, "any", nil, configs)
	byID := map[string]M{}
	for _, v := range asList(d["books"]) {
		b := obj(v)
		byID[str(b, "id")] = b
	}
	fromRow := func(name string) []M {
		var row []M
		for _, v := range asList(obj(d["rows"])[name]) {
			if b := byID[str(obj(v), "id")]; b != nil {
				row = append(row, b)
			}
		}
		return row
	}
	if source != "auto" {
		return fromRow(source)
	}
	sample := func(row []M, n int) []M {
		if len(row) <= n {
			return row
		}
		i := int(now()/day) % len(row)
		return append(append([]M{}, row[i:]...), row[:i]...)[:n]
	}
	var chosen []M
	for _, name := range []string{"trending", "new", "sales", "audio"} {
		chosen = append(chosen, sample(fromRow(name), 2)...)
	}
	return chosen
}

func (a *App) refreshAutomaticArt(ctx context.Context) {
	var active bool
	if a.cfg.Offline || a.db.QueryRowContext(ctx, "SELECT "+autoArtActive+" FROM highlight_feed WHERE id=1").Scan(&active) != nil || !active || a.openRetry(ctx) > now() {
		return
	}
	h := a.highlights(ctx, user{})
	seen := map[string]bool{}
	for _, b := range a.automaticTitles(ctx, h) {
		if ctx.Err() != nil || int64(len(seen)) >= number(h["count"]) {
			break
		}
		k := workKey(b) + "|" + str(b, "seriesNumber")
		if seen[k] {
			continue
		}
		seen[k] = true
		var skip bool
		if e := a.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM automatic_art WHERE book_id=?1 AND work=?3 AND (hash IS NOT NULL OR attempted>?2))
    OR EXISTS(SELECT 1 FROM highlight_art h JOIN books b ON b.id=h.book_id WHERE b.work=?3)`, b["id"], now()-6*3600000, workKey(b)).Scan(&skip); e != nil || skip {
			continue
		}
		if a.db.QueryRowContext(ctx, "SELECT "+autoArtActive+" FROM highlight_feed WHERE id=1").Scan(&active) != nil || !active {
			return
		}
		attempt, cancel := context.WithTimeout(ctx, 35*time.Second)
		err := a.findAutomatic(attempt, b)
		cancel()
		if err != nil {
			if a.openRetry(ctx) > now() {
				break
			}
			_ = a.exec(ctx, `INSERT OR REPLACE INTO automatic_art(book_id,attempted,work)
				SELECT ?,?,? WHERE EXISTS(SELECT 1 FROM highlight_feed WHERE `+autoArtActive+")", b["id"], now(), workKey(b))
		} else {
			a.notify("refresh")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(1500 * time.Millisecond):
		}
	}
	_ = a.exec(ctx, "DELETE FROM automatic_art WHERE book_id NOT IN (SELECT book_id FROM automatic_art ORDER BY attempted DESC LIMIT 64)")
}
