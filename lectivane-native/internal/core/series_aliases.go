package core

import (
	"context"
	"database/sql"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type shelfRecord struct {
	book                              M
	work, isbn, kind, format, id, pos string
	fixed                             bool
}

var cyclePrefix = regexp.MustCompile(`^(?:\d+(?:e|eme|er|re) epoque )?(?:cycle|saga|serie) (?:du |de la |de l |de |des )?`)
var article = regexp.MustCompile(`^(?:le|la|les|l|the) `)
var titlePrefix = regexp.MustCompile(`(?i)^.+?(?:\[\s*\d+\s*\]|(?:\(|\s)(?:tome|vol(?:ume)?|t)\.?\s*\d+\s*\)?)\s*[-–—:]\s*`)
var editionTag = regexp.MustCompile(`(?i)\s*\((?:French|English|German|Spanish) Edition\)$`)
var byline = regexp.MustCompile(`(?i)^\[(?:tome|vol|t)\.?\s*(\d+)\]\s*([^-–—]+?)\s+[-–—]\s+(.+?)\s+[-–—]\s+(.+)$`)

func shortTitle(t string) string {
	return strings.TrimSpace(editionTag.ReplaceAllString(titlePrefix.ReplaceAllString(t, ""), ""))
}
func cycleKey(name string) string {
	key := canonical(name)
	if cyclePrefix.MatchString(key) {
		key = cyclePrefix.ReplaceAllString(key, "")
		key = strings.NewReplacer(" et de l ", " et l ", " et de la ", " et la ", " et du ", " et le ", " et des ", " et les ").Replace(key)
	}
	return article.ReplaceAllString(key, "")
}
func positionShift(pos string, shift int) string {
	if shift == 0 || pos == "" {
		return pos
	}
	n, err := strconv.ParseFloat(pos, 64)
	if err != nil || n+float64(shift) < 1 {
		return ""
	}
	return volumeNumber(strconv.FormatFloat(n+float64(shift), 'f', -1, 64))
}

type seriesAlias struct {
	target string
	shift  int
	manual bool
}

func resolveAliases(ctx context.Context, tx *sql.Tx, list map[string]*shelfSeries, records []*shelfRecord) error {
	rows, err := tx.QueryContext(ctx, "SELECT source,target,shift FROM series_aliases")
	if err != nil {
		return err
	}
	defer rows.Close()
	aliases := map[string]seriesAlias{}
	locked := map[string]bool{}
	primary := map[string]bool{}
	for rows.Next() {
		var src, dst string
		var shift int
		if err := rows.Scan(&src, &dst, &shift); err != nil {
			return err
		}
		if list[src] != nil && list[dst] != nil {
			aliases[src] = seriesAlias{dst, shift, true}
			locked[src], primary[dst] = true, true
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	exceptions, err := tx.QueryContext(ctx, "SELECT id FROM series_separate")
	if err != nil {
		return err
	}
	defer exceptions.Close()
	for exceptions.Next() {
		var id string
		if err := exceptions.Scan(&id); err != nil {
			return err
		}
		locked[id] = true
		if s := list[id]; s != nil {
			s.separate = true
		}
	}
	if err := exceptions.Err(); err != nil {
		return err
	}
	titles := map[string]map[string]string{}
	conflicts := map[string]bool{}
	for _, r := range records {
		if r.id == "" || r.kind == "probe" || yes(r.book["provisional"]) {
			continue
		}
		s := list[r.id]
		if !sameWriter(s.author, str(r.book, "author")) {
			conflicts[r.id] = true
		}
		if r.pos == "" {
			continue
		}
		if titles[r.id] == nil {
			titles[r.id] = map[string]string{}
		}
		t := canonical(shortTitle(str(r.book, "title")))
		if v := titles[r.id][r.pos]; v != "" && v != t {
			conflicts[r.id] = true
		}
		titles[r.id][r.pos] = t
	}
	// Only variations within a single writer, with compatible numbered works.
	// Prefer an explicit collection, then the short name with its original article.
	groups := map[string][]string{}
	for id, s := range list {
		key := cycleKey(s.name)
		if len(key) < 4 || conflicts[id] || locked[id] || s.author == "" || s.author == "Auteur inconnu" {
			continue
		}
		k := authorSignature(s.author) + "|" + key
		groups[k] = append(groups[k], id)
	}
	for _, ids := range groups {
		if len(ids) < 2 {
			continue
		}
		rank := func(id string) int {
			s := list[id]
			if s.managed || primary[id] {
				return 0
			}
			if cyclePrefix.MatchString(canonical(s.name)) {
				return 3
			}
			if article.MatchString(canonical(s.name)) {
				return 1
			}
			return 2
		}
		slices.SortFunc(ids, func(a, b string) int {
			if n := rank(a) - rank(b); n != 0 {
				return n
			}
			return strings.Compare(a, b)
		})
		dst := ids[0]
		seen := map[string]string{}
		compatible := true
		for _, id := range ids {
			if id != dst && (list[id].managed || primary[id] || list[dst].total > 0 && list[id].total > 0 && list[dst].total != list[id].total) {
				compatible = false
			}
			for p, t := range titles[id] {
				if list[dst].total > 0 && number(p) > int64(list[dst].total) {
					compatible = false
				}
				if seen[p] != "" && seen[p] != t {
					compatible = false
				}
				seen[p] = t
			}
		}
		if !compatible {
			continue
		}
		titles[dst] = seen
		for _, id := range ids[1:] {
			aliases[id] = seriesAlias{target: dst}
		}
	}
	// An alternate name derived from volume 1 needs a second clue: the
	// alternate collection explicitly appears in a numbered local title.
	candidates := map[string][]string{}
	for id, s := range list {
		if locked[id] || conflicts[id] || aliases[id].target != "" {
			continue
		}
		if t := titles[id]["1"]; t != "" {
			candidates[authorSignature(s.author)+"|"+t] = append(candidates[authorSignature(s.author)+"|"+t], id)
		}
	}
	for _, r := range records {
		if r.id == "" || r.kind != "owned" || r.fixed || number(r.pos) <= 1 || aliases[r.id].target != "" || locked[r.id] || conflicts[r.id] {
			continue
		}
		s := list[r.id]
		ids := candidates[authorSignature(s.author)+"|"+canonical(s.name)]
		if len(ids) != 1 || ids[0] == r.id || s.managed || primary[r.id] || titles[r.id]["1"] != "" || !sameWriter(s.author, list[ids[0]].author) {
			continue
		}
		m := volumeTitle.FindStringSubmatch(str(r.book, "title"))
		if m == nil || canonical(m[1]) != canonical(s.name) || volumeNumber(m[2]) != r.pos {
			continue
		}
		dst := ids[0]
		if aliases[dst].target != "" || list[dst].total > 0 && number(r.pos) > int64(list[dst].total) {
			continue
		}
		ok := true
		for pos, t := range titles[r.id] {
			if other := titles[dst][pos]; other != "" && other != t {
				ok = false
			}
		}
		if ok {
			aliases[r.id] = seriesAlias{target: dst}
		}
	}
	for src, a := range aliases {
		for aliases[a.target].target != "" {
			a.target = aliases[a.target].target
		}
		aliases[src] = a
	}
	for src, a := range aliases {
		s, d := list[src], list[a.target]
		d.aliases = append(d.aliases, M{"name": s.name, "id": src, "manual": a.manual, "shift": a.shift})
		if !d.managed && s.total > 0 && s.total+a.shift <= maxVolumes {
			d.total = max(d.total, s.total+a.shift)
		}
		delete(list, src)
	}
	for _, r := range records {
		if a, ok := aliases[r.id]; ok {
			r.pos = positionShift(r.pos, a.shift)
			r.id = a.target
			r.fixed = r.fixed || a.manual
		}
	}
	return nil
}

// Admin-only. Check both shelves again in the write transaction, including
// offsets and overlapping positions. The imported books stay untouched.
func (a *App) mergeSeries(ctx context.Context, u user, b M) (M, error) {
	if u.Admin != 1 {
		return nil, forbidden
	}
	src, dst := str(b, "source"), str(b, "target")
	shift := int(number(b["shift"]))
	if len(src) != 64 || (!yes(b["resume"]) && len(dst) != 64) || src == dst || first(str(b, "shift"), "0") != text(shift) || shift < -maxVolumes || shift > maxVolumes {
		return nil, invalid
	}
	err := a.write(ctx, func(tx *sql.Tx) error {
		if yes(b["resume"]) {
			_, e := tx.Exec("DELETE FROM series_separate WHERE id=?", src)
			return e
		}
		if yes(b["remove"]) {
			all, e := readSeries(ctx, tx, u.ID, dst)
			if e != nil {
				return e
			}
			if all[dst] == nil || !slices.ContainsFunc(all[dst].aliases, func(alias M) bool { return str(alias, "id") == src }) {
				return missing
			}
			if _, e := tx.Exec("DELETE FROM series_aliases WHERE source=? AND target=?", src, dst); e != nil {
				return e
			}
			_, e = tx.Exec("INSERT OR IGNORE INTO series_separate VALUES(?)", src)
			return e
		}
		shelves, e := readSeries(ctx, tx, u.ID, "")
		if e != nil {
			return e
		}
		s, d := shelves[src], shelves[dst]
		if s == nil || d == nil {
			return missing
		}
		var chain bool
		if e := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM series_aliases WHERE source IN (?,?) OR target=?)", src, dst, src).Scan(&chain); e != nil {
			return e
		}
		if chain || len(s.aliases) > 0 {
			return conflict("Dissociez d’abord les séries liées à la série à déplacer.")
		}
		for pos, v := range s.numbered {
			p := positionShift(pos, shift)
			if p == "" || d.total > 0 && number(p) > int64(d.total) {
				return bad("Vérifiez le décalage et le nombre de tomes de la série principale.")
			}
			if prev := d.numbered[p]; prev != nil {
				x, y := v.book, prev.book
				if x == nil {
					x = obj(v.editions["book"])
				}
				if y == nil {
					y = obj(prev.editions["book"])
				}
				if len(x) > 0 && len(y) > 0 && !yes(x["provisional"]) && !yes(y["provisional"]) && canonical(shortTitle(str(x, "title"))) != canonical(shortTitle(str(y, "title"))) && (str(x, "isbn") == "" || str(x, "isbn") != str(y, "isbn")) {
					return conflict("Deux titres différents occuperaient le tome " + p + ". Ajustez le décalage.")
				}
			}
		}
		if _, e = tx.Exec("DELETE FROM series_separate WHERE id=?", src); e != nil {
			return e
		}
		_, e = tx.Exec("INSERT INTO series_aliases(source,target,shift) VALUES(?,?,?)", src, dst, shift)
		return e
	})
	return M{"id": dst}, err
}
