package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// A specific chart is independent of the source preferences of individual rows.
// In particular an unavailable provider must not be replaced by another one.
func rankingChoice(provider, source string) (discoveryChoice, bool) {
	if !among(source, "trending", "new", "rated", "audio", "sales") {
		return discoveryChoice{}, false
	}
	for _, c := range discoveryChoices[source] {
		if c.Source == provider {
			return c, true
		}
	}
	return discoveryChoice{}, false
}
func selectionOptions(in, out M) error {
	provider, source := str(in, "provider"), str(out, "source")
	mode := first(str(in, "mode"), "daily")
	if provider != "" {
		if _, ok := rankingChoice(provider, source); !ok {
			return bad("Ce classement n’est pas proposé par cette source.")
		}
	}
	if !among(mode, "daily", "manual") || mode == "manual" && provider == "" {
		return invalid
	}
	out["provider"], out["mode"], out["renew"] = provider, mode, yes(in["renew"])
	if v, ok := in["count"]; ok {
		n := number(v)
		if n < 1 || n > highlightLimit {
			return bad("Choisissez entre 1 et 24 titres.")
		}
		out["count"] = n
	}
	if v, ok := in["shuffleLocal"]; ok {
		shuffle, valid := v.(bool)
		if !valid || source != "local" {
			return invalid
		}
		out["shuffleLocal"] = shuffle
	}
	if v, ok := in["localIds"]; ok {
		ids := stringsOf(v)
		if source != "local" || len(ids) == 0 || len(ids) != len(asList(v)) {
			return bad("Choisissez au moins un classique de Lectivane.")
		}
		if len(ids) > highlightLimit {
			return bad("Choisissez entre 1 et 24 titres.")
		}
		known := map[string]bool{}
		for _, b := range defs.Catalogue {
			if str(b, "illustration") != "" {
				known[str(b, "id")] = true
			}
		}
		for _, id := range ids {
			if !known[id] {
				return bad("Sélection Lectivane invalide.")
			}
			delete(known, id)
		}
		out["localIds"] = ids
	}
	return nil
}

type rankingDB interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func loadChart(ctx context.Context, db rankingDB, provider, source string) ([]M, int64, error) {
	c, ok := rankingChoice(provider, source)
	if !ok {
		return nil, 0, invalid
	}
	raw := map[string][]M{}
	var latest int64
	for _, feed := range c.Feeds {
		rows, e := db.QueryContext(ctx, `SELECT b.data,f.refreshed FROM discovery_feeds f JOIN json_each(f.ids) ids JOIN books b ON b.id=ids.value WHERE f.id=? ORDER BY ids.key`, feed)
		if e != nil {
			return nil, 0, e
		}
		for rows.Next() {
			var data string
			var ts int64
			if e = rows.Scan(&data, &ts); e != nil {
				_ = rows.Close()
				return nil, 0, e
			}
			latest = max(latest, ts)
			raw[feed] = append(raw[feed], decode(data))
		}
		if e = rows.Err(); e != nil {
			return nil, 0, e
		}
	}
	return sectionBooks(source, c, raw), latest, nil
}

// Freeze the provider's ordered IDs on the server. No library ID from a browser
// can be made public by submitting it as a manual chart.
func saveRanking(ctx context.Context, tx *sql.Tx, c M) error {
	var oldSource, oldProvider, mode, frozen, local string
	var ts, count int64
	if err := tx.QueryRow("SELECT source,provider,renewal,frozen_ids,local_ids,frozen_at,max_titles FROM highlight_feed WHERE id=1").Scan(&oldSource, &oldProvider, &mode, &frozen, &local, &ts, &count); err != nil {
		return err
	}
	if v, ok := c["count"]; ok {
		count = number(v)
	}
	if ids, ok := c["localIds"].([]string); ok {
		// Old clients also submit a ceiling. New selections define their own size.
		if _, supplied := c["count"]; supplied && int64(len(ids)) > count {
			return bad("Votre sélection dépasse le nombre de titres choisi.")
		}
		count = int64(len(ids))
		local = encoded(ids)
	}
	if shuffle, ok := c["shuffleLocal"].(bool); ok {
		if _, err := tx.Exec("UPDATE highlight_feed SET shuffle_local=? WHERE id=1", shuffle); err != nil {
			return err
		}
	}
	if c["mode"] != "manual" {
		frozen, ts = "[]", 0
	} else if mode != "manual" || oldSource != c["source"] || oldProvider != c["provider"] || yes(c["renew"]) {
		books, _, err := loadChart(ctx, tx, str(c, "provider"), str(c, "source"))
		if err != nil {
			return err
		}
		if len(books) == 0 {
			return bad("Aucun classement disponible à conserver. Actualisez la source et réessayez.")
		}
		frozen, ts = encoded(fieldList(books, "id")), now()
	}
	_, err := tx.Exec("UPDATE highlight_feed SET provider=?,max_titles=?,renewal=?,local_ids=?,frozen_ids=?,frozen_at=? WHERE id=1", c["provider"], count, c["mode"], local, frozen, ts)
	return err
}
func (a *App) addHighlightRanking(ctx context.Context, h M, lang string) {
	p, s := str(h, "provider"), str(h, "source")
	h["ranked"] = []M{}
	if _, ok := rankingChoice(p, s); !ok || !a.on(p) {
		h["rankProblem"] = "Cette source est désactivée dans Connexions."
		return
	}
	var books []M
	if h["mode"] == "manual" {
		rows, err := a.query(ctx, `SELECT b.data FROM highlight_feed f JOIN json_each(f.frozen_ids) ids JOIN books b ON b.id=ids.value WHERE f.id=1 ORDER BY ids.key`)
		if err != nil {
			return
		}
		for _, r := range rows {
			books = append(books, decode(r["data"]))
		}
	} else {
		list, ts, err := loadChart(ctx, a.db, p, s)
		if err != nil {
			return
		}
		books = list
		h["rankedAt"] = ts
	}
	filtered := []M{}
	for _, book := range books {
		if b := inLanguage(visible(book), lang); b != nil {
			filtered = append(filtered, b)
			if len(filtered) >= 48 {
				break
			}
		}
	}
	h["ranked"] = filtered
}
func (a *App) previewRanking(ctx context.Context, u user, b M) (any, error) {
	provider, source := str(b, "provider"), str(b, "source")
	choice, ok := rankingChoice(provider, source)
	if !ok {
		return nil, invalid
	}
	if !a.on(provider) {
		return nil, bad("Activez cette source dans Connexions pour utiliser son classement.")
	}
	if yes(b["refresh"]) {
		if a.cfg.Offline {
			return nil, bad("Actualisation impossible en mode hors ligne.")
		}
		if _, busy := a.synchronizing.LoadOrStore("highlight-rank", true); busy {
			return nil, conflict("Actualisation déjà en cours.")
		}
		defer a.synchronizing.Delete("highlight-rank")
		job, stop := context.WithTimeout(ctx, 40*time.Second)
		defer stop()
		batch := map[string][]M{}
		for _, feed := range choice.Feeds {
			books, err := a.feed(job, feed)
			if err != nil || len(books) == 0 {
				return nil, bad("Classement indisponible. Votre sélection est conservée.")
			}
			if provider == "applebooks" {
				a.keepAppleLanguages(job, books)
			}
			batch[feed] = books
		}
		if !a.on(provider) {
			return nil, forbidden
		}
		if err := a.write(job, func(tx *sql.Tx) error {
			for feed, books := range batch {
				if err := storeChart(tx, feed, books); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return nil, err
		}
		a.notify("refresh")
		if provider == "applebooks" {
			a.job("highlight-apple", func(ctx context.Context) {
				for _, books := range batch {
					a.enrichApple(ctx, books)
				}
				a.notify("refresh")
			})
		}
	}
	h := M{"provider": provider, "source": source}
	a.addHighlightRanking(ctx, h, a.language(u.ID))
	return h, nil
}

func storeChart(tx *sql.Tx, id string, books []M) error {
	if err := saveBooks(tx, books); err != nil {
		return err
	}
	_, err := tx.Exec("INSERT OR REPLACE INTO discovery_feeds(id,ids,refreshed,attempted,failed) VALUES(?,?,?,?,0)", id, encoded(fieldList(books, "id")), now(), now())
	return err
}

// The Apple chart omits language. Reuse an edition language verified earlier
// for that same store ID until the new detail pages have been checked.
func (a *App) keepAppleLanguages(ctx context.Context, books []M) {
	saved, _ := a.query(ctx, `SELECT id,json_extract(data,'$.language') AS lang FROM books WHERE id IN (SELECT value FROM json_each(?))`, encoded(fieldList(books, "id")))
	langs := map[string]string{}
	for _, b := range saved {
		langs[str(b, "id")] = str(b, "lang")
	}
	for _, b := range books {
		if lang := langs[str(b, "id")]; lang != "" && str(b, "language") == "" {
			b["language"] = lang
		}
	}
}

func readLocalIDs(raw string) []string {
	var ids []string
	_ = json.Unmarshal([]byte(raw), &ids)
	return ids
}
