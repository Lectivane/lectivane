package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// A number alone is useful for review, never for automatic delivery. In particular
// "R4", "04", "40", "04.5" and "04-06" are not interchangeable.
var packNumber = regexp.MustCompile(`(?i)(?:^|[^\p{L}\d])(?:tome|vol(?:ume)?|t|n[°º])[\s._-]*([0-9]{1,4})(?:$|[^\p{L}\d])`)
var packRange = regexp.MustCompile(`(?i)\d[\s._-]*(?:au|à|et|&|/|[-–—]|[.,])\s*\d`)

const packReview = "Un tome a été repéré dans une intégrale déjà téléchargée. Un administrateur doit vérifier l’édition."

func partName(name string) string { return filepath.Base(strings.ReplaceAll(name, "\\", "/")) }

func packPosition(name string) (string, string) {
	if packRange.MatchString(name) {
		return "", ""
	}
	matches := packNumber.FindAllStringSubmatchIndex(name, -1)
	if len(matches) != 1 {
		return "", ""
	}
	m := matches[0]
	return volumeNumber(name[m[2]:m[3]]), canonical(name[m[3]:])
}

func packAuthor(left, right string) bool {
	for l := range strings.SplitSeq(left, ",") {
		for r := range strings.SplitSeq(right, ",") {
			if key := authorSignature(l); key != "" && key != "auteur inconnu" && key == authorSignature(r) {
				return true
			}
		}
	}
	return false
}

func packLanguage(name string) string {
	// Only explicit release markers count. Avoid interpreting ordinary words
	// in the title ("de", "en", etc.) as a language.
	lang := ""
	for word := range strings.FieldsSeq(canonical(name)) {
		if !among(word, "fr", "french", "francais", "anglais", "english", "eng", "spa", "espagnol", "german", "allemand", "italian", "italien") {
			continue
		}
		v := code(word)
		if lang != "" && v != "" && lang != v {
			return "multi"
		}
		lang = first(lang, v)
	}
	return lang
}

// Only the application can bind a hash or legacy tag to a prior request. A completed torrent
// added elsewhere is eligible for admin review, never silent distribution.
func (a *App) packSources(ctx context.Context, series string, p downloadScope) (map[string]M, error) {
	rows, err := a.query(ctx, `SELECT r.remote,r.category,r.options,b.data,r.source,r.responsible,r.resource_revision,r.status FROM requests r
  JOIN outputs o ON o.request_id=r.id JOIN books b ON b.id=r.book_id
  WHERE r.status='done' AND r.source='torrent' AND r.format='book' AND (r.remote LIKE 'lectivane-%' OR r.remote LIKE 'qbittorrent:%') AND r.responsible=? AND r.resource_revision=?`, p.manager, p.revision)
	if err != nil {
		return nil, err
	}
	tags := map[string]M{}
	for _, row := range rows {
		b := decode(row["data"])
		setSeries(b)
		if canonical(str(b, "seriesName")) == series && qbTracked(str(row, "remote")) && p.clientFor(row)["enabled"] != false {
			tags[str(row, "remote")] = row
		}
	}
	return tags, nil
}

func packBook(book M) bool {
	setSeries(book)
	return str(book, "seriesName") != "" && str(book, "seriesNumber") != "" && !yes(book["provisional"])
}

func (a *App) packCandidates(ctx context.Context, r M) (torrentSelection, error) {
	var s torrentSelection
	if r["format"] != "book" || requestKind(r) == "review" {
		return s, nil
	}
	book := decode(r["data"])
	if !packBook(book) {
		return s, nil
	}
	series, volume := canonical(str(book, "seriesName")), str(book, "seriesNumber")
	p := a.access(ctx, number(r["user_id"]))
	if !p.matches(r) || !p.on("torrent") {
		return s, nil
	}
	rules := obj(a.policy(number(r["user_id"]))["rules"])
	if rules["torrent"] == "deny" || permission(rules, requestKind(r)) == "deny" {
		return s, nil
	}
	c := p.config("torrent")
	if torrentClient(c) != "qbittorrent" || c["retrieval"] == "folder" {
		return s, nil
	}
	s.job, s.client = r, c
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	tags, err := a.packSources(ctx, series, p)
	if err != nil {
		return s, err
	}
	data, err := a.qb(ctx, c, "torrents/info?filter=completed", nil)
	if err != nil {
		return s, err
	}
	var rows []M
	if json.Unmarshal(data, &rows) != nil || rows == nil {
		return s, bad("Liste des transferts terminés illisible.")
	}
	counts := map[string]int{}
	for _, row := range rows {
		for tag := range strings.SplitSeq(str(row, "tags"), ",") {
			counts[strings.TrimSpace(tag)]++
		}
	}
	checked := 0
	for _, row := range rows {
		hash, name := str(row, "hash"), str(row, "name")
		if !torrentHashRE.MatchString(hash) || float(row["progress"]) != 1 || !among(str(row, "state"), "uploading", "stalledUP", "pausedUP", "stoppedUP", "forcedUP", "queuedUP") {
			continue
		}
		src := tags[qbPrefix+strings.ToLower(hash)]
		for tag := range strings.SplitSeq(str(row, "tags"), ",") {
			t := strings.TrimSpace(tag)
			if src == nil && lectivaneTag.MatchString(t) && counts[t] == 1 && tags[t] != nil {
				src = tags[t]
				break
			}
		}
		trusted := false
		if src != nil {
			if str(src, "category") != requestKind(r) {
				continue
			}
			other := decode(src["data"])
			trusted = packAuthor(str(book, "author"), str(other, "author"))
			if !trusted && !among(str(other, "author"), "", "Auteur inconnu") && !among(str(book, "author"), "", "Auteur inconnu") {
				continue
			}
			opts := decode(src["options"])
			name += " " + first(str(opts, "packLabel"), str(opts, "chosenLabel"))
		} else if len([]rune(series)) < 3 || !hasWords(canonical(name), series) || suspicious.MatchString(canonical(name)) {
			continue
		}
		if checked >= 8 {
			return s, conflict("Trop d’intégrales possibles. Vérifiez la série dans qBittorrent.")
		}
		checked++
		files, err := a.torrentInventory(ctx, c, hash)
		if err != nil {
			return s, err
		}
		parts, err := selectableParts(files)
		if err != nil {
			return s, err
		}
		if len(parts) < 2 {
			continue
		}
		positions := map[string]bool{}
		for _, p := range parts {
			base := partName(p.Name)
			if n, _ := packPosition(strings.TrimSuffix(base, filepath.Ext(base))); n != "" {
				positions[n] = true
			}
		}
		if len(positions) < 2 || !positions[volume] {
			continue
		}
		title := str(book, "title")
		titleNum, want := packPosition(title)
		if titleNum == "" {
			want = canonical(title)
		}
		for _, p := range parts {
			base := partName(p.Name)
			n, suffix := packPosition(strings.TrimSuffix(base, filepath.Ext(base)))
			tier := torrentFormatTier(requestKind(r), extension(base))
			if n != volume || suspicious.MatchString(canonical(base)) || tier == torrentExcluded {
				continue
			}
			lang := packLanguage(name + " " + base)
			if required := str(r, "language"); required != "" && required != "any" && lang != required {
				continue
			}
			if kind, _ := transferKind(r, M{"source": "torrent", "chosenLabel": base}, rules, base); kind != requestKind(r) {
				continue
			}
			exact := tier >= torrentSecondary && trusted && (titleNum == volume || titleNum == "") && want != series && len([]rune(want)) >= 4 && want == suffix && lang != "multi"
			if language := code(book["language"]); language != "" && lang != language {
				exact = false
			}
			s.add(hash, p, str(row, "name"), exact)
		}
	}
	return s, nil
}

// Called before external search or a reader-initiated transfer. An ambiguous
// pack stays on the request. An administrator may still select another source.
func (a *App) tryPack(ctx context.Context, r M) bool {
	s, err := a.packCandidates(ctx, r)
	if err != nil || len(s.choices) == 0 {
		return false
	}
	id := number(r["id"])
	if len(s.choices) == 1 && s.choices[0].exact {
		if err = a.storeTorrentChoice(ctx, s, s.choices[0], true); err == nil {
			return true
		}
	}
	if ctx.Err() != nil {
		return true
	}
	_ = a.write(ctx, func(tx *sql.Tx) error {
		if r["status"] == "queued" {
			res, err := tx.Exec("UPDATE requests SET status='waiting',options=NULL,source=NULL,updated=? WHERE id=? AND updated=? AND status='queued'", now(), id, r["updated"])
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return missing
			}
			_, err = tx.Exec("INSERT OR REPLACE INTO autoselect(request_id,phase,label) VALUES(?,'review',?)", id, packReview)
			return err
		}
		_, err := tx.Exec("UPDATE autoselect SET phase='review',label=? WHERE request_id=? AND phase='searching'", packReview, id)
		return err
	})
	a.notify("refresh")
	return true
}
