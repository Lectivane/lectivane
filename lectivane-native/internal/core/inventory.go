package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

type link struct {
	Rel    string `xml:"rel,attr"`
	Type   string `xml:"type,attr"`
	Href   string `xml:"href,attr"`
	Title  string `xml:"title,attr"`
	Length string `xml:"length,attr"`
}
type atomEntry struct {
	Meta []struct {
		ID       string `xml:"id,attr"`
		Property string `xml:"property,attr"`
		Name     string `xml:"name,attr"`
		Refines  string `xml:"refines,attr"`
		Content  string `xml:"content,attr"`
		Value    string `xml:",chardata"`
	} `xml:"meta"`
	Series struct {
		Name  string `xml:"name,attr"`
		Index string `xml:"index,attr"`
		Value string `xml:",chardata"`
	} `xml:"series"`
	SeriesIndex string   `xml:"series_index"`
	ID          string   `xml:"id"`
	Title       string   `xml:"title"`
	Content     opdsText `xml:"content"`
	Description opdsText `xml:"description"`
	Authors     []string `xml:"author>name"`
	ISBNs       []string `xml:"identifier"`
	Summary     opdsText `xml:"summary"`
	Language    string   `xml:"language"`
	Publisher   string   `xml:"publisher"`
	Published   string   `xml:"published"`
	Date        string   `xml:"date"`
	Categories  []struct {
		Term string `xml:"term,attr"`
	} `xml:"category"`
	Links []link `xml:"link"`
}
type atomFeed struct {
	XMLName xml.Name    `xml:"feed"`
	ID      string      `xml:"id"`
	Title   string      `xml:"title"`
	Links   []link      `xml:"link"`
	Entries []atomEntry `xml:"entry"`
}

var htmlRE = regexp.MustCompile(`<[^>]*>`)
var urnID = regexp.MustCompile(`(?i)^urn:(?:booklore|grimmory|bookorbit):book:([1-9]\d{0,18})$`)
var calibreID = regexp.MustCompile(`(?i)/opds/(?:download|cover(?:_\d+_\d+)?)/([1-9]\d{0,18})(?:/|$)`)
var audioRE = regexp.MustCompile(`(?i)audio/|m4[ab]|mp3|flac|\.opus|\.ogg|\.wav`)
var bookRE = regexp.MustCompile(`(?i)epub|pdf|mobi|azw|cb[rz]|fb2|text/plain`)

func plain(v string) string { return html.UnescapeString(htmlRE.ReplaceAllString(v, "")) }
func parseFeed(id, current string, data []byte) (books []M, next string, skipped int, err error) {
	var feed atomFeed
	if xml.Unmarshal(data, &feed) != nil {
		return nil, "", 0, bad("Catalogue OPDS attendu. Vérifiez le chemin et les identifiants.")
	}
	for _, l := range feed.Links {
		if l.Rel == "next" {
			next = sameOrigin(current, l.Href)
			if next == "" {
				return nil, "", 0, bad("Lien de pagination OPDS hors du serveur.")
			}
		}
	}
	for _, item := range feed.Entries {
		title := strings.TrimSpace(item.Title)
		if title == "" {
			skipped++
			continue
		}
		author := strings.Join(item.Authors, ", ")
		b := M{"id": id + ":" + digest(first(item.ID, title+author)), "title": title, "author": author, "description": first(cleanSynopsis(string(item.Summary)), cleanSynopsis(string(item.Description)), cleanSynopsis(string(item.Content))), "language": item.Language, "publisher": item.Publisher, "year": item.Published, "provider": definitionsByID[id]["name"]}
		// Calibre uses Atom "published" for the date added to the library.
		if id == "calibreserver" {
			b["year"] = item.Date
		}
		for _, v := range item.ISBNs {
			if code := isbn(v); code != "" {
				b["isbn"] = code
				break
			}
		}
		if len(item.Categories) > 0 {
			genres := make([]string, 0, len(item.Categories))
			for _, category := range item.Categories {
				genres = append(genres, category.Term)
			}
			b["genre"] = primaryGenre(genres)
		}
		if m := urnID.FindStringSubmatch(strings.TrimSpace(item.ID)); len(m) > 0 && id != "calibre" {
			b["readerId"] = m[1]
		}
		audio, book, acquisitionLink := false, false, false
		for _, l := range item.Links {
			if strings.Contains(l.Rel, "acquisition") {
				acquisitionLink = true
				desc := l.Type + " " + l.Href + " " + l.Title
				if audioRE.MatchString(desc) {
					audio = true
				} else if bookRE.MatchString(desc) {
					book = true
				}
			}
			href := sameOrigin(current, l.Href)
			if href == "" {
				continue
			}
			if asset := acquisition(l, href); asset != nil {
				b["opdsFiles"] = append(asList(b["opdsFiles"]), asset)
				if asset["format"] == "book" {
					book = true
				} else {
					audio = true
				}
			}
			if id == "calibre" {
				u, _ := url.Parse(href)
				if m := calibreID.FindStringSubmatch(u.Path); len(m) > 0 {
					if other := str(b, "readerId"); other != "" && other != m[1] {
						return nil, "", 0, bad("Liens Calibre-Web contradictoires pour une même fiche.")
					}
					b["readerId"] = m[1]
				}
			}
			if strings.Contains(l.Rel, "opds-spec.org/") {
				// Calibre's thumbnail is an icon, too small for the book details.
				// Other feeds keep their existing preference for thumbnails.
				thumb := strings.Contains(l.Rel, "thumbnail")
				preferred := thumb
				if id == "calibreserver" {
					preferred = !thumb
				}
				if (thumb || strings.Contains(l.Rel, "image") || strings.Contains(l.Rel, "cover")) && (b["opdsCover"] == nil || preferred) {
					b["opdsCover"] = href
				}
			}
		}
		if among(id, "opds", "calibreserver") && !acquisitionLink {
			skipped++
			continue
		}
		// Calibre-Web can emit the literal "urn:uuid:None" for every new
		// upload in a library without Calibre's UUID trigger. Never merge
		// their acquisition links, even when titles and authors are equal.
		if id == "calibre" && among(strings.ToLower(strings.TrimSpace(item.ID)), "", "urn:uuid:", "urn:uuid:none", "urn:uuid:null") {
			if key := str(b, "readerId"); key != "" {
				b["id"] = id + ":" + digest("calibre:book:"+key)
			} else if strings.TrimSpace(item.ID) != "" {
				skipped++
				continue
			}
		}
		fs := []string{}
		if book || !audio {
			fs = append(fs, "book")
		}
		if audio {
			fs = append(fs, "audio")
		}
		b["formats"] = fs
		item.addSeries(b)
		books = append(books, shape(b))
	}
	return
}
func (a *App) inventory(ctx context.Context, id string, c M, test bool) (books []M, report M, err error) {
	instance := id
	id = connector(id)
	name := libraryName(instance, c)
	if instance != id {
		defer func() {
			if err != nil {
				return
			}
			for _, b := range books {
				_, tail, ok := strings.Cut(str(b, "id"), ":")
				if !ok || tail == "" {
					err = invalid
					return
				}
				b["id"] = instance + ":" + tail
				b["provider"] = name
			}
		}()
	}
	defer func() {
		if err == nil {
			return
		}
		switch safeError(err) {
		case "HTTP 401":
			msg := "Vérifiez la clé API du compte."
			if id == "lectivane" {
				msg = "Vérifiez la clé de partage sur l’autre instance Lectivane."
			} else if id == "calibreserver" {
				msg = "Vérifiez le compte du serveur de contenu Calibre et le mode d’authentification Basic sous HTTPS."
			} else if id == "jellyfin" {
				msg = "Vérifiez le compte Jellyfin et son mot de passe."
			} else if !among(id, "komga", "kavita", "audiobookshelf") {
				msg = "Utilisez l’identifiant et le mot de passe du compte OPDS autorisé à lire le catalogue."
			}
			err = fail{502, name + " a refusé la connexion (HTTP 401). " + msg}
		case "HTTP 403":
			err = fail{502, name + " refuse la lecture. Vérifiez les droits sur les bibliothèques et le proxy (HTTP 403)."}
		case "HTTP 404":
			err = fail{502, "Catalogue introuvable. Vérifiez l’adresse, le chemin et l’activation du service (HTTP 404)."}
		}
	}()
	report = M{"message": "Connexion à " + name + " réussie."}
	if id == "lectivane" {
		return a.peerInventory(ctx, c, test)
	}
	if id == "jellyfin" {
		return a.jellyInventory(ctx, c, test)
	}
	if id == "audiobookshelf" {
		return a.audioInventory(ctx, c, test)
	}
	if id == "kavita" {
		books, err = a.kavita(ctx, c, test)
		if err == nil && (test || len(obj(c["shelfTypes"])) > 0) {
			var list []M
			if _, e := a.fetch(ctx, str(c, "url")+"/api/Library/libraries", credentials(c), nil, &list); e == nil {
				choices := []M{}
				types := map[string]string{}
				for _, s := range list {
					key, name := str(s, "id"), limit(s["name"], 150)
					if !numeric.MatchString(key) || name == "" {
						continue
					}
					choices = append(choices, M{"id": key, "name": name, "hint": shelfKind(name)})
					types[key] = libraryKind(c, key, name)
				}
				report["shelves"] = choices
				for _, book := range books {
					if kind := types[str(obj(book["readerId"]), "library")]; kind != "" {
						book["archiveShelf"] = kind
					}
				}
			}
		}
		return
	}
	if id == "komga" {
		return a.komga(ctx, c, test)
	}
	current := str(c, "url") + "/api/v1/opds/catalog"
	if id == "calibreserver" {
		current, err = a.calibreCatalogue(ctx, c)
		if err != nil {
			return nil, nil, err
		}
	}
	if id == "opds" {
		current = str(c, "url")
	}
	if id == "calibre" {
		current = str(c, "url") + "/opds/new"
	}
	visited := map[string]bool{}
	skipped := 0
	for current != "" {
		if visited[current] || len(visited) >= 2000 {
			return nil, nil, bad("Pagination OPDS invalide.")
		}
		visited[current] = true
		data, _, e := request(ctx, a.client, current, credentials(c), nil)
		if e != nil {
			return nil, nil, e
		}
		batch, next, n, e := parseFeed(id, current, data)
		if e != nil {
			return nil, nil, e
		}
		if among(id, "opds", "calibreserver") && len(batch) == 0 && len(books) == 0 {
			return nil, nil, bad("Indiquez un flux OPDS contenant des livres, par exemple les ajouts récents.")
		}
		if len(books)+len(batch) > 100000 {
			return nil, nil, bad("Catalogue OPDS trop volumineux.")
		}
		skipped += n
		books = append(books, batch...)
		if test {
			break
		}
		current = next
	}
	if skipped > 0 && len(books) == 0 {
		return nil, nil, bad("Aucune notice avec un titre. Inventaire précédent conservé.")
	}
	report["skipped"] = skipped
	if !test {
		a.detectArchiveShelves(ctx, id, c, books)
	}
	if test {
		if among(id, "grimmory", "bookorbit") {
			if choices, e := a.opdsShelves(ctx, c); e == nil {
				report["shelves"] = choices
			}
		}
		report["message"] = "Catalogue OPDS accessible. " + text(len(books)) + " notices sur la première page, " + text(skipped) + " ignorées."
	}
	return
}
func (a *App) scheduleSync(id string) {
	a.job("sync:"+id, func(ctx context.Context) { _, _ = a.syncInventory(ctx, id) })
}
func (a *App) syncInventory(ctx context.Context, id string) (int, error) {
	return a.readInventory(ctx, id, false)
}
func (a *App) readInventory(ctx context.Context, id string, scheduled bool) (int, error) {
	if _, busy := a.synchronizing.LoadOrStore(id, true); busy {
		return 0, conflict("Synchronisation déjà en cours.")
	}
	started, recorded := false, false
	defer func() {
		a.synchronizing.Delete(id)
		if recorded {
			a.replanSync()
		}
		if started {
			a.notify("refresh")
		}
	}()
	row, err := a.one(ctx, "SELECT config,synced,sync_failed,sync_minutes,refresh_series FROM services WHERE id=?", id)
	if err != nil {
		return 0, err
	}
	c := decode(row["config"])
	if !libraryID(id) || !enabled(c, id) {
		return 0, invalid
	}
	// A manual run or a settings edit can win the race with the timer.
	if scheduled && (number(row["sync_minutes"]) == 0 || syncDeadline(row) > now()) {
		return 0, nil
	}
	started = true
	a.notify("sync")
	books, report, err := a.inventory(ctx, id, c, false)
	if err == nil {
		err = a.replaceInventory(ctx, id, c, books, number(report["skipped"]))
	}
	if err != nil {
		if ctx.Err() == nil {
			if e := a.exec(ctx, "UPDATE services SET problem=?,sync_failed=?,refresh_series=0 WHERE id=? AND config=?", safeError(err), now(), id, row["config"]); e != nil {
				return 0, e
			}
			recorded = true
		}
		return 0, err
	}
	recorded = true
	return len(books), nil
}
func (a *App) replaceInventory(ctx context.Context, id string, c M, books []M, skipped int64) error {
	err := a.write(ctx, func(tx *sql.Tx) error {
		var raw string
		if tx.QueryRow("SELECT config FROM services WHERE id=?", id).Scan(&raw) != nil || encoded(decode(raw)) != encoded(c) {
			return conflict("La configuration a changé. Relancez la synchronisation.")
		}
		if err := applyImportReceipts(ctx, tx, id, str(c, "url"), books); err != nil {
			return err
		}
		type asset struct {
			key  string
			file M
		}
		var assets []asset
		for i, b := range books {
			if b["opdsFiles"] == nil {
				continue
			}
			for _, file := range asList(b["opdsFiles"]) {
				assets = append(assets, asset{str(b, "id"), obj(file)})
			}
			books[i] = combine(b)
			delete(books[i], "opdsFiles")
		}
		if err := saveBooks(tx, books); err != nil {
			return err
		}
		if _, err := tx.Exec("CREATE TEMP TABLE IF NOT EXISTS incoming_inventory(book_id TEXT,format TEXT,PRIMARY KEY(book_id,format));DELETE FROM incoming_inventory"); err != nil {
			return err
		}
		insert, err := tx.Prepare("INSERT OR IGNORE INTO incoming_inventory VALUES(?,?)")
		if err != nil {
			return err
		}
		defer insert.Close()
		projected, err := tx.Prepare("INSERT OR IGNORE INTO library_public(book_id,data,path) VALUES(?,?,?)")
		if err != nil {
			return err
		}
		defer projected.Close()
		for _, b := range books {
			key := str(b, "id")
			if !strings.HasPrefix(key, id+":") {
				return invalid
			}
			for _, format := range stringsOf(b["formats"]) {
				if _, err = insert.Exec(key, format); err != nil {
					return err
				}
			}
			path := readerPath(id, json.RawMessage(encoded(b["readerId"])), str(b, "opdsCover"))
			if _, err = projected.Exec(key, encoded(visible(b)), path); err != nil {
				return err
			}
		}
		if _, err = tx.Exec("INSERT OR IGNORE INTO library SELECT ?,book_id,format FROM incoming_inventory", id); err != nil {
			return err
		}
		if _, err = tx.Exec("DELETE FROM library WHERE origin=? AND (book_id,format) NOT IN (SELECT book_id,format FROM incoming_inventory)", id); err != nil {
			return err
		}
		if _, err = tx.Exec("DELETE FROM incoming_inventory"); err != nil {
			return err
		}
		if _, err = tx.Exec("DELETE FROM library_files WHERE origin=?", id); err != nil {
			return err
		}
		files, err := tx.Prepare("INSERT OR IGNORE INTO library_files(origin,book_id,format,extension,url,bytes) VALUES(?,?,?,?,?,?)")
		if err != nil {
			return err
		}
		defer files.Close()
		for _, asset := range assets {
			f := asset.file
			if _, err = files.Exec(id, asset.key, f["format"], f["ext"], f["url"], max(0, number(f["bytes"]))); err != nil {
				return err
			}
		}
		if _, err = tx.Exec("UPDATE services SET synced=?,sync_failed=NULL,problem=NULL,refresh_series=0 WHERE id=?", now(), id); err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT OR REPLACE INTO native_sync VALUES(?,?)", id, skipped); err != nil {
			return err
		}
		// An explicit, one-shot retry may only run against a fresh catalogue.
		// sendFile rechecks the destination, rights, verified file and duplicates.
		if _, err = tx.Exec("UPDATE imports SET status='queued',updated=? WHERE target=? AND status='deferred'", now(), id); err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE imports SET status='confirmed',error=NULL,updated=? WHERE target=? AND status IN ('accepted','delivered') AND EXISTS (
 SELECT 1 FROM requests r JOIN books b ON r.book_id=b.id JOIN library l ON l.format=r.format AND l.origin=imports.target JOIN books m ON m.id=l.book_id WHERE r.id=imports.request_id AND `+sameBookSQL+`)`, now(), id)
		return err
	})
	if err == nil && a.runtimeState != nil {
		a.covers.synced(id)
	}
	return err
}
func (a *App) cover(ctx context.Context, w http.ResponseWriter, id string) error {
	return a.libraryCover(ctx, w, id, "")
}
func (a *App) libraryCover(ctx context.Context, w http.ResponseWriter, id, match string) error {
	origin, _, _ := strings.Cut(id, ":")
	if !libraryID(origin) {
		return missing
	}
	row, e := a.one(ctx, "SELECT b.data FROM library l JOIN books b ON b.id=l.book_id WHERE origin=? AND book_id=? LIMIT 1", origin, id)
	if e != nil {
		return e
	}
	c := a.config(origin)
	uri := sameOrigin(str(c, "url"), str(decode(row["data"]), "opdsCover"))
	if !enabled(c, origin) || uri == "" {
		return missing
	}
	data, err := a.covers.load(ctx, a.client, origin, uri, digest(encoded(c)), func() (headers, error) { return a.assetHeaders(ctx, c, false) })
	if err != nil {
		return err
	}
	mime := http.DetectContentType(data)
	w.Header().Set("Content-Type", mime)
	return writeCover(w, match, data)
}
