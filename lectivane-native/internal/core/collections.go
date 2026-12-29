package core

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
)

type shelfSeries struct {
	separate         bool
	aliases          []M
	disputed         map[string]bool
	reference, lang  string
	metadata         M
	id, name, author string
	total, through   int
	managed          bool
	numbered         map[string]*shelfVolume
	unnumbered       map[string]M
}
type shelfVolume struct {
	probe                   bool
	linked                  bool
	bookCopies, audioCopies []M
	copies                  M
	editions                M
	book                    M
	owned, pending          map[string]bool
}

// Different editions may have neither a common title nor a common ISBN. Use
// the same slot check for individual requests and just before a transfer.
func volumeState(tx *sql.Tx, bookID, format, personal string) (owned, pending bool, err error) {
	if bookID == "" {
		return
	}
	uid := number(strings.TrimPrefix(personal, "personal:"))
	list, err := resolveShelves(context.Background(), tx, uid, bookID)
	if err != nil {
		return false, false, err
	}
	for _, s := range list {
		for _, v := range s.numbered {
			if v.probe {
				return v.owned[format], v.pending[format], nil
			}
		}
	}
	return false, false, nil
}

func (s *shelfSeries) slot(pos string) *shelfVolume {
	if s.numbered[pos] == nil {
		s.numbered[pos] = &shelfVolume{owned: map[string]bool{}, pending: map[string]bool{}, copies: M{}}
	}
	return s.numbered[pos]
}

func (s *shelfSeries) includes(pos string) bool {
	if pos == "" {
		return false
	}
	if _, ok := s.numbered[pos]; ok {
		return true
	}
	n := number(pos)
	return n >= 1 && n <= int64(s.through)
}

// A missing volume may only have a provisional title. Inherit a comic genre
// from its siblings only when their explicit classifications agree.
func (s *shelfSeries) comicGenre() string {
	var kind string
	for _, v := range s.numbered {
		for _, b := range []M{v.book, obj(v.editions["book"])} {
			k := genreKind(str(b, "genre"))
			// A mapped catalogue is useful even for a missing volume.
			// Presentation-only archive labels never change permissions.
			if k == "" && among(str(b, "archiveShelf"), "bd", "manga") {
				k = str(b, "archiveShelf")
			}
			if k == "" {
				continue
			}
			if kind != "" && k != kind {
				return ""
			}
			kind = k
		}
	}
	return kind
}

// Each real number outside the integer run (zero, interludes) counts once.
// Keep gaps implicit, even for long, sparsely numbered series.
type seriesSummary struct {
	All     int `json:"all"`
	Owned   int `json:"owned"`
	Pending int `json:"pending"`
	Missing int `json:"missing"`
	Jacket  int `json:"jacket"`
}

func summarizeSeries(volumes []M, through int, format string) seriesSummary {
	c := seriesSummary{All: through, Jacket: -1}
	best := 0
	for i, v := range volumes {
		if n := str(v, "number"); n == "0" || strings.Contains(n, ".") {
			c.All++
		}
		switch v[format] {
		case "owned":
			c.Owned++
		case "pending":
			c.Pending++
		}
		priority := 0
		switch {
		case str(v, "cover") != "" && v[format] == "owned":
			priority = 4
		case str(v, "cover") != "":
			priority = 3
		case v[format] == "owned":
			priority = 2
		case !yes(v["provisional"]):
			priority = 1
		}
		if priority > best {
			best, c.Jacket = priority, i
		}
	}
	c.Missing = c.All - c.Owned - c.Pending
	return c
}

func (v *shelfVolume) displayBooks() (M, M) {
	b := visible(v.book)
	remote := obj(v.editions["book"])
	if len(remote) == 0 {
		remote = obj(v.editions["audio"])
	}
	if len(remote) > 0 && (v.book == nil || yes(b["provisional"])) {
		b = remote
	}
	return b, remote
}

func (s *shelfSeries) describe() M {
	volumes := []M{}
	for pos, v := range s.numbered {
		b, remote := v.displayBooks()
		m := M{"number": pos, "id": b["id"], "title": b["title"], "author": b["author"], "cover": b["cover"], "art": b["art"], "provisional": yes(b["provisional"])}
		if v.linked && v.book != nil {
			m["linkedBook"] = visible(v.book)
		}
		m["copies"] = v.copies
		if len(remote) > 0 {
			m["hardcover"] = true
			if str(b, "cover") == "" {
				m["cover"] = remote["cover"]
			}
			editions := M{}
			for format, value := range v.editions {
				edition := obj(value)
				editions[format] = M{"title": edition["title"], "cover": edition["cover"], "isbn": edition["isbn"], "confirmedBy": edition["confirmedBy"]}
			}
			m["editions"] = editions
		}
		for _, f := range []string{"book", "audio"} {
			if v.owned[f] {
				m[f] = "owned"
			} else if v.pending[f] {
				m[f] = "pending"
			}
		}
		volumes = append(volumes, m)
	}
	slices.SortFunc(volumes, func(a, b M) int {
		x, _ := strconv.ParseFloat(str(a, "number"), 64)
		y, _ := strconv.ParseFloat(str(b, "number"), 64)
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
		return 0
	})
	loose := []M{}
	for _, v := range s.unnumbered {
		loose = append(loose, v)
	}
	slices.SortFunc(loose, func(a, b M) int { return strings.Compare(str(a, "title"), str(b, "title")) })
	counts := M{"book": summarizeSeries(volumes, s.through, "book"), "audio": summarizeSeries(volumes, s.through, "audio")}
	return M{"id": s.id, "name": s.name, "author": s.author, "counts": counts, "genre": s.comicGenre(), "managed": s.managed, "through": s.through, "total": s.total, "volumes": volumes, "unplaced": loose, "metadata": s.metadata, "reference": s.reference, "language": s.lang, "aliases": s.aliases, "separate": s.separate}
}

// Read a single consistent snapshot. Private marks and favourites participate only
// in their owner's shelf. A pending request from another reader reveals no account data.
func readSeries(ctx context.Context, tx *sql.Tx, uid int64, only string) (map[string]*shelfSeries, error) {
	list, err := resolveShelves(ctx, tx, uid, "")
	if err != nil || only == "" {
		return list, err
	}
	if s := list[only]; s != nil {
		return map[string]*shelfSeries{only: s}, nil
	}
	return map[string]*shelfSeries{}, nil
}

func resolveShelves(ctx context.Context, tx *sql.Tx, uid int64, probe string) (map[string]*shelfSeries, error) {
	return resolveShelfScope(ctx, tx, uid, probe, false)
}

// Shared resolution uses the reader's language, but never reads a private
// library or favourites. The caller must first check snapshot eligibility.
func resolveShelfScope(ctx context.Context, tx *sql.Tx, uid int64, probe string, shared bool) (map[string]*shelfSeries, error) {
	list := map[string]*shelfSeries{}
	get := func(id string) *shelfSeries {
		if list[id] == nil {
			list[id] = &shelfSeries{id: id, numbered: map[string]*shelfVolume{}, unnumbered: map[string]M{}}
		}
		return list[id]
	}
	rows, err := tx.QueryContext(ctx, "SELECT id,name,author,total,hardcover_ref FROM series_catalog")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, name, author, reference string
		var total int
		if err := rows.Scan(&id, &name, &author, &total, &reference); err != nil {
			_ = rows.Close()
			return nil, err
		}
		s := get(id)
		s.name, s.author, s.total, s.managed = name, author, total, true
		s.reference = reference
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Match other editions by work or ISBN as well as by an explicit series position.
	var personal, favoriteUID any = "personal:" + text(uid), uid
	if shared {
		personal, favoriteUID = nil, nil
	}
	rows, err = tx.QueryContext(ctx, `WITH entries(book_id,kind,format,origin) AS (
  SELECT book_id,'owned',format,origin FROM library WHERE origin NOT LIKE 'personal:%' OR origin=?1
  UNION ALL SELECT book_id,'pending',format,'' FROM requests WHERE status IN ('pending','waiting','queued','running','failed')
  UNION ALL SELECT book_id,'favorite','','' FROM favorites WHERE user_id=?2
  UNION ALL SELECT book_id,'linked','','' FROM series_links
  UNION ALL SELECT ?3,'probe','','' WHERE ?3<>''
 ) SELECT b.data,b.work,b.isbn,e.kind,e.format,coalesce(l.series_id,''),coalesce(l.position,''),d.data,d.revision
 FROM entries e JOIN books b ON b.id=e.book_id LEFT JOIN series_links l ON l.book_id=e.book_id
 LEFT JOIN library_editions d ON (d.origin,d.book_id,d.format)=(e.origin,e.book_id,e.format)
 ORDER BY e.kind='probe',b.id`, personal, favoriteUID, probe)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []*shelfRecord
	for rows.Next() {
		var raw string
		r := new(shelfRecord)
		var correction, revision sql.NullString
		if err := rows.Scan(&raw, &r.work, &r.isbn, &r.kind, &r.format, &r.id, &r.pos, &correction, &revision); err != nil {
			return nil, err
		}
		r.book = decode(raw)
		r.fixed = r.id != ""
		if !r.fixed {
			if str(r.book, "seriesId") == "" {
				setSeries(r.book)
			}
			r.id, r.pos = str(r.book, "seriesId"), str(r.book, "seriesNumber")
		}
		if correction.Valid {
			applyEdition(r.book, decode(correction.String), r.format, revision.String)
			r.work, r.isbn = workKey(r.book), str(r.book, "isbn")
		}
		records = append(records, r)
		if r.id == "" {
			continue
		}
		s := get(r.id)
		if s.name == "" {
			s.name = str(r.book, "seriesName")
		}
		if s.author == "" || s.author == "Auteur inconnu" {
			s.author = str(r.book, "author")
		}
		if total := int(number(r.book["seriesTotal"])); !s.managed && total <= maxVolumes {
			s.total = max(s.total, total)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := resolveAliases(ctx, tx, list, records); err != nil {
		return nil, err
	}
	if err := mergeSeriesCache(ctx, tx, uid, "", list); err != nil {
		return nil, err
	}
	assignVolumes(list, records)
	return list, nil
}
func (a *App) seriesPage(ctx context.Context, u user) (M, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	list, err := readSeries(ctx, tx, u.ID, "")
	if err != nil {
		return nil, err
	}
	out := []M{}
	for _, s := range list {
		out = append(out, s.describe())
	}
	slices.SortFunc(out, func(a, b M) int { return strings.Compare(str(a, "name"), str(b, "name")) })
	return M{"series": out}, nil
}

// Keep overrides separate from imported records. A manual link can be removed
// without deleting the original book, requests or any files.
func (a *App) saveSeries(ctx context.Context, b M) (M, error) {
	name, author := limit(b["name"], 180), limit(b["author"], 250)
	id := collectionID(name)
	total := number(b["total"])
	book := str(b, "bookId")
	title := limit(b["title"], 300)
	pos := volumeNumber(str(b, "number"))
	if canonical(name) == "" || total < 0 || total > maxVolumes || first(str(b, "total"), "0") != text(total) || (book != "" || title != "") && pos == "" {
		return nil, invalid
	}
	err := a.write(ctx, func(tx *sql.Tx) error {
		requestOnly := false
		if yes(b["confirmReference"]) {
			var raw string
			if err := tx.QueryRow("SELECT data FROM books WHERE id=?", book).Scan(&raw); err != nil {
				return missing
			}
			item := decode(raw)
			list, err := readSeries(ctx, tx, 0, id)
			if err != nil {
				return err
			}
			s := list[id]
			if s == nil || !s.includes(pos) || !referenceMatchesVolume(s, pos, str(b, "format"), item) {
				return conflict("La série ou l’édition a changé. Relancez la recherche de la fiche.")
			}
			if v := s.numbered[pos]; v != nil && v.book != nil && !yes(v.book["provisional"]) && !strings.HasPrefix(str(v.book, "id"), "series:") && str(v.book, "id") != book {
				return conflict("Une autre fiche est déjà confirmée pour ce tome.")
			}
			author, total = s.author, int64(s.total)
			// A malformed imported series must not replace the real series of
			// an existing edition. Only repair the explicit provisional request.
			requestOnly = !s.named(str(item, "seriesName"))
		}
		if requestOnly {
			return updatePendingReference(tx, book, id, pos, true)
		}
		if yes(b["remove"]) {
			if book != "" {
				_, err := tx.Exec("DELETE FROM series_links WHERE book_id=? AND series_id=?", book, id)
				return err
			}
			if _, err := tx.Exec("DELETE FROM series_metadata WHERE series_id=?", id); err != nil {
				return err
			}
			_, err := tx.Exec("DELETE FROM series_catalog WHERE id=?", id)
			return err
		}
		if _, err := tx.Exec(`INSERT INTO series_catalog(id,name,author,total) VALUES(?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET author=excluded.author,name=excluded.name,total=excluded.total`, id, name, author, total); err != nil {
			return err
		}
		if _, ok := b["reference"]; ok {
			ref := strings.TrimSpace(str(b, "reference"))
			if ref != "" && !hcRef.MatchString(ref) {
				return bad("Indiquez le lien de la série Hardcover ou son numéro.")
			}
			ref = strings.TrimSuffix(strings.TrimPrefix(ref, "https://hardcover.app/series/"), "/")
			if _, err := tx.Exec("UPDATE series_catalog SET hardcover_ref=? WHERE id=?", ref, id); err != nil {
				return err
			}
		}
		if title != "" && book == "" {
			book = "series:" + digest(id+"|"+pos+"|"+canonical(title)+"|"+canonical(author))
			entry := shape(M{"id": book, "title": title, "author": author, "provider": "Série", "formats": []string{"book", "audio"}, "seriesName": name, "seriesNumber": pos})
			if err := saveBooks(tx, []M{entry}); err != nil {
				return err
			}
			if _, err := tx.Exec("DELETE FROM series_links WHERE series_id=? AND position=? AND book_id LIKE 'series:%'", id, pos); err != nil {
				return err
			}
		}
		if book != "" {
			var present bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM books WHERE id=?)", book).Scan(&present); err != nil {
				return err
			}
			if !present {
				return missing
			}
			if total > 0 && number(strings.Split(pos, ".")[0]) > total {
				return bad("Le tome dépasse le total indiqué.")
			}
			_, err := tx.Exec(`INSERT INTO series_links(book_id,series_id,position) VALUES(?,?,?)
 ON CONFLICT(book_id) DO UPDATE SET series_id=excluded.series_id,position=excluded.position`, book, id, pos)
			if err != nil {
				return err
			}
			// A librarian may identify a provisional volume after a reader
			// requested it. Keep the approval state and any mail preference.
			// Never change an agreed file or start a transfer on an edit.
			if err := updatePendingReference(tx, book, id, pos, yes(b["confirmReference"])); err != nil {
				return err
			}
		}
		if total > 0 {
			list, err := readSeries(ctx, tx, 0, id)
			if err != nil {
				return err
			}
			if list[id] == nil {
				return conflict("Modifiez la série principale ou annulez sa fusion.")
			}
			if list[id].through > int(total) {
				return bad("Un tome connu dépasse ce total. Vérifiez la numérotation.")
			}
		}
		return nil
	})
	return M{"id": id}, err
}

func updatePendingReference(tx *sql.Tx, book, id, pos string, confirmed bool) error {
	if _, err := tx.Exec(`UPDATE requests SET book_id=?,updated=?
 WHERE ((status IN ('pending','waiting') AND source IS NULL) OR
  (?=1 AND status='failed' AND source='torrent' AND error LIKE ?)) AND book_id IN (
 SELECT id FROM books WHERE json_extract(data,'$.seriesId')=? AND json_extract(data,'$.seriesNumber')=?
 AND json_extract(data,'$.provisional')=1)
 AND NOT EXISTS (SELECT 1 FROM proposals p WHERE p.request_id=requests.id)
 AND NOT EXISTS (SELECT 1 FROM autoselect a WHERE a.request_id=requests.id AND a.phase<>'review')
 AND format IN (SELECT value FROM books, json_each(books.data,'$.formats') WHERE books.id=?)`, book, now(), confirmed, qbMissing+"%", id, pos, book); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE autoselect SET label='Titre confirmé. Relancez la recherche ou choisissez la source.'
 WHERE phase='review' AND request_id IN (SELECT id FROM requests WHERE book_id=? AND status IN ('waiting','failed'))
 AND label='Titre du tome à vérifier avant de choisir un fichier.'`, book); err != nil {
		return err
	}
	return nil
}

func (a *App) requestVolumes(ctx context.Context, u user, b M) (M, error) {
	id, f := str(b, "id"), str(b, "format")
	selected := asList(b["numbers"])
	if id == "" || !among(f, "book", "audio") || len(selected) == 0 || len(selected) > 50 {
		return nil, bad("Sélectionnez entre 1 et 50 tomes d’un même format.")
	}
	var mail *bool
	if value, present := b["mail"]; present {
		flag, ok := value.(bool)
		if !ok {
			return nil, invalid
		}
		mail = &flag
	}
	created := 0
	err := a.write(ctx, func(tx *sql.Tx) error {
		var raw string
		if err := tx.QueryRow("SELECT rules FROM policies WHERE user_id=?", u.ID).Scan(&raw); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if !allowVolumeRequests(decode(raw), f) {
			return forbidden
		}
		list, err := readSeries(ctx, tx, u.ID, id)
		if err != nil {
			return err
		}
		s := list[id]
		if s == nil {
			return missing
		}
		genre := s.comicGenre()
		seen := map[string]bool{}
		for _, value := range selected {
			pos := volumeNumber(text(value))
			if !s.includes(pos) {
				return bad("Ce tome ne figure plus dans la série. Actualisez la liste.")
			}
			v := s.slot(pos)
			if seen[pos] || v.owned[f] || v.pending[f] {
				continue
			}
			seen[pos] = true
			book := v.book
			if edition := obj(v.editions[f]); len(edition) > 0 && (book == nil || yes(book["provisional"]) || !slices.Contains(stringsOf(book["formats"]), f)) {
				if err := saveBooks(tx, []M{edition}); err != nil {
					return err
				}
				book = edition
			}
			if book == nil || !slices.Contains(stringsOf(book["formats"]), f) {
				// Don't advertise an edition or ISBN that a provider never supplied.
				title := first(str(book, "title"), str(obj(v.editions["book"]), "title"), str(obj(v.editions["audio"]), "title"), s.name+" — Tome "+pos)
				entry := shape(M{"genre": genre, "title": title, "author": first(str(book, "author"), s.author), "seriesName": s.name, "seriesNumber": pos,
					"provider": "Série", "provisional": book == nil || yes(book["provisional"]), "formats": []string{"book", "audio"}})
				entry["id"] = "volume:" + digest(id+"|"+pos+"|"+workKey(entry))
				if err := saveBooks(tx, []M{entry}); err != nil {
					return err
				}
				book = entry
			}
			in := input{ID: str(book, "id"), Format: f, Note: str(b, "note"), Mail: mail, MailAddress: str(b, "mailAddress")}
			in.Category = str(b, "category")
			in.seriesGenre = genre
			if err := changeCheckedBookTx(tx, u, "requests", in, true); err != nil {
				var problem fail
				if errors.As(err, &problem) && problem.code == 409 {
					continue
				}
				return err
			}
			created++
		}
		return nil
	})
	return M{"created": created, "skipped": len(selected) - created}, err
}
