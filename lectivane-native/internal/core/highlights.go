package core

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"

	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	_ "golang.org/x/image/webp"
)

const maxBackground = 3 << 20

type highlightArt struct {
	book    M
	picture []byte
	mime    string
}

func backgroundType(p []byte) (string, error) {
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(p))
	if err != nil || !among(kind, "jpeg", "png", "webp") || len(p) > maxBackground || cfg.Width < 960 || cfg.Height < 360 || cfg.Width > 7680 || cfg.Height > 4320 || cfg.Width*cfg.Height > 16000000 || cfg.Width*10 < cfg.Height*16 {
		return "", bad("Choisissez une image panoramique JPEG, PNG ou WebP de 960 × 360 px minimum, au moins 1,6 fois plus large que haute et de 3 Mio maximum.")
	}
	if _, _, err = image.Decode(bytes.NewReader(p)); err != nil {
		return "", bad("L’image est incomplète ou illisible.")
	}
	return "image/" + kind, nil
}

func storeHighlight(tx *sql.Tx, origin string, h highlightArt) error {
	_, err := tx.Exec(`INSERT INTO highlight_art(origin,book_id,hash,mime,picture) VALUES(?,?,?,?,?)
 ON CONFLICT(origin,book_id) DO UPDATE SET hash=excluded.hash,mime=excluded.mime,picture=excluded.picture`, origin, h.book["id"], digest(string(h.picture)), h.mime, h.picture)
	return err
}

func (a *App) uploadHighlight(w http.ResponseWriter, r *http.Request) {
	u, e := a.identity(r)
	if e != nil {
		problem(w, e)
		return
	}
	if u.Admin != 1 {
		problem(w, forbidden)
		return
	}
	if !a.rate(r, "art:"+text(u.ID), 12, time.Minute) {
		problem(w, slowDown)
		return
	}
	if _, busy := a.synchronizing.LoadOrStore("highlight-upload", true); busy {
		problem(w, conflict("Un autre fond est en cours de traitement."))
		return
	}
	defer a.synchronizing.Delete("highlight-upload")
	var in struct {
		ID                         string
		Picture                    []byte
		Textless, Remove, TextOnly bool
		Caption                    *struct{ Title, Author, Description string }
		FocusX, FocusY, Brightness *int
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20+2048)).Decode(&in) != nil || in.ID == "" {
		problem(w, bad("Image invalide ou trop volumineuse."))
		return
	}
	ctx := r.Context()
	if in.Remove {
		e = a.exec(ctx, "DELETE FROM highlight_art WHERE origin='gallery' AND book_id=?", in.ID)
	} else {
		if in.TextOnly && (in.Caption == nil || len(in.Picture) > 0) {
			problem(w, invalid)
			return
		}
		if !in.TextOnly && !in.Textless {
			problem(w, bad("Confirmez que le fond est sans texte et distinct de la couverture."))
			return
		}
		book, err := a.book(ctx, in.ID)
		if err != nil {
			problem(w, err)
			return
		}
		x, y, light := 70, 50, 100
		if in.FocusX != nil {
			x = *in.FocusX
		}
		if in.FocusY != nil {
			y = *in.FocusY
		}
		if in.Brightness != nil {
			light = *in.Brightness
		}
		if x < 0 || x > 100 || y < 0 || y > 100 || light < 50 || light > 120 {
			problem(w, invalid)
			return
		}
		mime := ""
		if len(in.Picture) > 0 {
			mime, err = backgroundType(in.Picture)
			if err != nil {
				problem(w, err)
				return
			}
		}
		e = a.write(ctx, func(tx *sql.Tx) error {
			if c := in.Caption; c != nil {
				title, author, description := limit(strings.TrimSpace(c.Title), 160), limit(strings.TrimSpace(c.Author), 100), limit(strings.TrimSpace(c.Description), 500)
				var err error
				if title == "" && author == "" && description == "" {
					_, err = tx.Exec("DELETE FROM highlight_captions WHERE book_id=?", in.ID)
				} else {
					_, err = tx.Exec("INSERT OR REPLACE INTO highlight_captions(book_id,title,author,description) VALUES(?,?,?,?)", in.ID, title, author, description)
				}
				if err != nil || in.TextOnly {
					return err
				}
			}
			var n int
			if err := tx.QueryRow("SELECT count(*) FROM highlight_art WHERE origin='gallery' AND book_id<>?", in.ID).Scan(&n); err != nil {
				return err
			}
			if n >= 40 {
				return bad("La galerie est limitée à 40 fonds. Retirez un fond avant d’en ajouter un autre.")
			}
			if len(in.Picture) > 0 {
				if err := storeHighlight(tx, "gallery", highlightArt{book, in.Picture, mime}); err != nil {
					return err
				}
			}
			res, err := tx.Exec("UPDATE highlight_art SET focus_x=?,focus_y=?,brightness=? WHERE origin='gallery' AND book_id=?", x, y, light, in.ID)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return bad("Choisissez une image pour cette fiche.")
			}
			return nil
		})
	}
	if e != nil {
		problem(w, e)
		return
	}
	a.notify("refresh")
	send(w, 200, M{"ok": true})
}

func (a *App) background(w http.ResponseWriter, r *http.Request) {
	u, e := a.identity(r)
	if e == nil {
		e = a.canBrowse(r.Context(), u)
	}
	if e != nil {
		problem(w, e)
		return
	}
	var p []byte
	var mime string
	hash := chi.URLParam(r, "hash")
	if len(hash) != 64 || a.db.QueryRowContext(r.Context(), "SELECT mime,picture FROM highlight_art WHERE hash=?1 UNION ALL SELECT 'image/jpeg',picture FROM automatic_art WHERE hash=?1 LIMIT 1", hash).Scan(&mime, &p) != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", `"`+hash+`"`)
	if r.Header.Get("If-None-Match") == `"`+hash+`"` {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	_, _ = w.Write(p)
}

func highlightOptions(b M) (M, error) {
	options := M{}
	if v, ok := b["autoArt"]; ok {
		if _, ok := v.(bool); !ok {
			return nil, invalid
		}
		options["autoArt"] = v
	}
	if value, present := b["enabled"]; present {
		enabled, ok := value.(bool)
		if !ok {
			return nil, invalid
		}
		options["enabled"] = enabled
		// Changing visibility alone must leave the source and its cache intact.
		if _, hasSource := b["source"]; !hasSource {
			if _, hasURL := b["url"]; hasURL {
				return nil, invalid
			}
			return options, nil
		}
	}
	source := str(b, "source")
	if !among(source, "auto", "local", "gallery", "feed", "trending", "new", "rated", "audio", "sales", "personal", "requested") {
		return nil, invalid
	}
	raw := strings.TrimSpace(str(b, "url"))
	if raw != "" {
		parsed, err := webURL(raw)
		if err != nil || len(raw) > 1000 || parsed.Scheme != "https" && parsed.Scheme != "http" {
			return nil, bad("URL du flux illustré invalide.")
		}
	} else if source == "feed" {
		return nil, bad("Indiquez l’adresse du flux illustré.")
	}
	options["source"], options["url"] = source, raw
	if err := selectionOptions(b, options); err != nil {
		return nil, err
	}
	return options, nil
}

func saveHighlightSettings(ctx context.Context, tx *sql.Tx, c M) error {
	if v, ok := c["autoArt"].(bool); ok {
		if _, err := tx.Exec("UPDATE highlight_feed SET auto_art=? WHERE id=1", v); err != nil {
			return err
		}
	}
	if enabled, ok := c["enabled"].(bool); ok {
		if _, err := tx.Exec("UPDATE highlight_feed SET enabled=? WHERE id=1", enabled); err != nil {
			return err
		}
	}
	if key, ok := c["serpKey"].(string); ok {
		if _, err := tx.Exec("INSERT INTO services(id,config) VALUES('highlightSearch',?) ON CONFLICT(id) DO UPDATE SET config=excluded.config", encoded(M{"key": key})); err != nil {
			return err
		}
	}
	if _, changed := c["source"]; !changed {
		return nil
	}
	if err := saveRanking(ctx, tx, c); err != nil {
		return err
	}
	var old string
	if err := tx.QueryRow("SELECT url FROM highlight_feed WHERE id=1").Scan(&old); err != nil {
		return err
	}
	if old != c["url"] {
		if _, err := tx.Exec("DELETE FROM highlight_art WHERE origin='feed'"); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE highlight_feed SET refreshed=0,attempted=0,problem=''"); err != nil {
			return err
		}
	}
	_, err := tx.Exec("UPDATE highlight_feed SET source=?,url=? WHERE id=1", c["source"], c["url"])
	return err
}

// Only the admin receives the feed URL. Serve validated images locally so that
// the browser never contacts the feed or has to expose the reader's address.
func (a *App) highlights(ctx context.Context, u user) M {
	var source, uri, msg, provider, mode, local string
	var refreshed, count, ts int64
	var enabled, shuffle bool
	if a.db.QueryRowContext(ctx, "SELECT enabled,source,url,problem,refreshed,max_titles,provider,renewal,local_ids,frozen_at,shuffle_local FROM highlight_feed WHERE id=1").Scan(&enabled, &source, &uri, &msg, &refreshed, &count, &provider, &mode, &local, &ts, &shuffle) != nil {
		return M{"enabled": false}
	}
	if !enabled && u.Admin != 1 {
		return M{"enabled": false}
	}
	out := M{"source": source, "enabled": enabled, "count": count, "provider": provider, "mode": mode, "rankedAt": ts}
	if source == "local" {
		out["shuffleLocal"] = shuffle
	}
	var auto bool
	var retry int64
	_ = a.db.QueryRowContext(ctx, "SELECT auto_art,openverse_retry FROM highlight_feed WHERE id=1").Scan(&auto, &retry)
	out["autoArt"] = auto
	if source == "local" && u.Admin != 1 {
		// The originals ship with the application. No overrides or credits are
		// needed by readers. Keep the saved gallery for the owner's other sources.
		out["localIds"] = readLocalIDs(local)
		out["autoArt"] = false
		out["items"] = []M{}
		return out
	}
	if auto && enabled {
		out["automatic"], _ = a.query(ctx, `SELECT a.book_id AS id,a.hash,a.credit,a.page FROM automatic_art a
			JOIN books b ON b.id=a.book_id AND b.work=a.work WHERE a.hash IS NOT NULL AND a.work<>''`)
	}
	if u.Admin == 1 {
		out["openverseRetry"] = retry
	}
	if u.Admin == 1 {
		out["localIds"] = readLocalIDs(local)
	}
	out["captions"], _ = a.query(ctx, "SELECT book_id AS id,title,author,description FROM highlight_captions")
	if u.Admin == 1 {
		out["googleImages"] = str(a.config("highlightSearch"), "key") != ""
		out["url"], out["problem"], out["refreshed"], out["loading"] = uri, msg, refreshed, a.busy("highlight-feed")
	}
	entries, _ := a.query(ctx, `SELECT h.origin,h.hash,h.focus_x,h.focus_y,h.brightness,b.data FROM highlight_art h JOIN books b ON b.id=h.book_id ORDER BY h.origin,h.rowid`)
	items := []M{}
	for _, r := range entries {
		b := decode(r["data"])
		item := M{"origin": r["origin"], "hash": r["hash"], "focusX": r["focus_x"], "focusY": r["focus_y"], "brightness": r["brightness"]}
		for _, k := range []string{"id", "title", "author", "seriesNumber", "isbn", "formats", "preferred", "language", "description", "year", "genre", "publisher", "illustration", "art", "pages", "duration", "provider"} {
			if v, ok := b[k]; ok {
				item[k] = v
			}
		}
		items = append(items, item)
	}
	out["items"] = items
	return out
}

// The feed and its images must share an origin. Never follow a redirection
// from the user-configured endpoint to an unrelated service.
func (a *App) highlightData(ctx context.Context, uri string, max int64) ([]byte, error) {
	res, err := httpRequest(ctx, a.client, http.MethodGet, uri, nil, nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return readLimited(res.Body, max)
}

func (a *App) readHighlights(ctx context.Context, uri string) ([]highlightArt, int, error) {
	var data struct {
		Items []M `json:"items"`
	}
	payload, e := a.highlightData(ctx, uri, 256<<10)
	if e != nil {
		return nil, 0, e
	}
	if json.Unmarshal(payload, &data) != nil || len(data.Items) == 0 || len(data.Items) > 12 {
		return nil, 0, bad("Le flux doit contenir de 1 à 12 titres dans « items ».")
	}
	list := []highlightArt{}
	seen := map[string]bool{}
	for _, item := range data.Items {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		path := sameOrigin(uri, str(item, "background"))
		if path == "" || path == sameOrigin(uri, str(item, "cover")) || item["textless"] != true || str(item, "title") == "" || str(item, "author") == "" {
			continue
		}
		format := first(str(item, "format"), "book")
		if !among(format, "book", "audio") {
			continue
		}
		book := M{"formats": []string{format}, "preferred": format, "provider": "À la une"}
		for _, k := range []string{"title", "author", "language", "description", "year", "genre", "isbn", "publisher"} {
			book[k] = str(item, k)
		}
		book = shape(book)
		id := "highlight:" + digest(encoded([]string{workKey(book), str(book, "isbn"), str(book, "language"), format}))
		if seen[id] {
			continue
		}
		book["id"] = id
		picture, err := a.highlightData(ctx, path, maxBackground)
		if err != nil {
			continue
		}
		mime, err := backgroundType(picture)
		if err != nil {
			continue
		}
		list = append(list, highlightArt{book, picture, mime})
		seen[id] = true
	}
	if len(list) == 0 {
		return nil, 0, bad("Aucun fond valide. Vérifiez le format des images, le domaine du flux et la mention textless.")
	}
	return list, len(data.Items) - len(list), nil
}

func (a *App) syncHighlights(ctx context.Context, uri string) error {
	fetch, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	list, skipped, err := a.readHighlights(fetch, uri)
	if err != nil {
		_ = a.exec(ctx, `UPDATE highlight_feed SET attempted=?,problem=? WHERE id=1 AND enabled=1 AND url=?`, now(), safeError(err), uri)
		return err
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		var current string
		var enabled bool
		if e := tx.QueryRow("SELECT url,enabled FROM highlight_feed WHERE id=1").Scan(&current, &enabled); e != nil {
			return e
		}
		if !enabled || current != uri {
			return nil
		}
		if _, e := tx.Exec("DELETE FROM highlight_art WHERE origin='feed'"); e != nil {
			return e
		}
		books := make([]M, len(list))
		for i, h := range list {
			books[i] = h.book
		}
		if e := saveBooks(tx, books); e != nil {
			return e
		}
		for _, h := range list {
			if e := storeHighlight(tx, "feed", h); e != nil {
				return e
			}
		}
		msg := ""
		if skipped != 0 {
			msg = text(skipped) + " fiche(s) ignorée(s) faute de fond ou de métadonnées valides."
		}
		_, e := tx.Exec("UPDATE highlight_feed SET attempted=?1,refreshed=?1,problem=?2 WHERE id=1", now(), msg)
		return e
	})
}

func (a *App) refreshHighlights(force bool) {
	if a.cfg.Offline {
		return
	}
	var uri, source string
	var attempted, refreshed int64
	if a.db.QueryRow("SELECT url,source,attempted,refreshed FROM highlight_feed WHERE id=1 AND enabled=1").Scan(&uri, &source, &attempted, &refreshed) != nil || uri == "" || among(source, "local", "gallery") {
		return
	}
	interval := day
	if attempted > refreshed {
		interval = 3600000
	}
	if !force && now()-attempted < interval {
		return
	}
	a.job("highlight-feed", func(ctx context.Context) { _ = a.syncHighlights(ctx, uri) })
}
