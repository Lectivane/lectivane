package core

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var hcRef = regexp.MustCompile(`^(?:https://hardcover\.app/series/)?[a-zA-Z0-9][a-zA-Z0-9_-]{0,149}/?$`)

const hcIdentify = `query Identify($name:String!,$q:String!,$codes:[String!]!,$titles:[String!]!,$lang:String!) {
 localized:editions(where:{title:{_in:$titles},language:{code2:{_eq:$lang}},book:{canonical_id:{_is_null:true},compilation:{_eq:false}}},limit:60){title book{book_series(limit:15){position series{id name canonical_id primary_books_count author{name}}}}}
 named:series(where:{name:{_eq:$name},canonical_id:{_is_null:true}},limit:10){id name author{name}}
 editions(where:{_or:[{isbn_13:{_in:$codes}},{isbn_10:{_in:$codes}}]},limit:12){isbn_10 isbn_13 book{book_series(limit:12){position series{id name canonical_id author{name}}}}}
 search(query:$q,query_type:"books",per_page:8,page:1){results}
}`

// The series count includes omnibus editions, partial volumes and variants.
// Inspect the actual positions of released works and use localized editions.
const hcSeriesPage = `query Collection($where:series_bool_exp!, $lang:String!, $offset:Int!, $date:date!) {
 series(where:$where,limit:1){
  id name slug author{name} primary_books_count is_completed
  book_series(limit:80,offset:$offset,order_by:[{position:asc},{id:asc}],
   where:{position:{_gt:0},compilation:{_eq:false},book:{canonical_id:{_is_null:true},compilation:{_eq:false},release_date:{_lte:$date}}}){
    position featured book{
     id title users_count contributions(limit:4,where:{contributor_role_id:{_eq:1}}){author{name}}
     book:editions(limit:5,where:{language:{code2:{_eq:$lang}},reading_format_id:{_in:[1,4]},title:{_is_null:false},release_date:{_lte:$date}},order_by:{users_count:desc}){` + hcEditionFields + `}
     audio:editions(limit:2,where:{language:{code2:{_eq:$lang}},reading_format_id:{_eq:2},title:{_is_null:false},release_date:{_lte:$date}},order_by:{users_count:desc}){` + hcEditionFields + `}
    }
   }
 }
}`

func hcSeriesEnabled(c M) bool {
	return enabled(c, "hardcover") && str(c, "key") != "" && c["series"] != false
}

// One query at a time for series. Reserve room in the shared Hardcover budget
// for interactive search and discovery even during a background pass.
func (a *App) seriesQuery(ctx context.Context, query string, vars M, cost int) (M, error) {
	select {
	case a.seriesGate <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-a.seriesGate }()
	if wait := time.Until(a.nextSeriesCall); wait > 0 {
		if wait > 12*time.Second {
			return nil, fail{429, "Hardcover demande une pause. Réessayez plus tard."}
		}
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	conf := a.config("hardcover")
	if a.cfg.Offline || !hcSeriesEnabled(conf) {
		return nil, forbidden
	}
	a.nextSeriesCall = time.Now().Add(time.Duration(cost) * 1250 * time.Millisecond)
	var response M
	h := headers{"Authorization": "Bearer " + strings.TrimSpace(strings.TrimPrefix(str(conf, "key"), "Bearer "))}
	_, err := a.fetch(ctx, "https://api.hardcover.app/v1/graphql", h, M{"query": query, "variables": vars}, &response)
	if err != nil {
		switch safeError(err) {
		case "HTTP 429":
			a.nextSeriesCall = time.Now().Add(time.Minute)
			return nil, fail{429, "Limite Hardcover atteinte. Réessayez plus tard."}
		case "HTTP 401", "HTTP 403":
			return nil, fail{502, "Hardcover refuse l’accès. Vérifiez la clé et le droit de lecture du catalogue."}
		}
		return nil, fail{502, "Hardcover est momentanément inaccessible."}
	}
	if len(asList(response["errors"])) != 0 || response["data"] == nil {
		return nil, fail{502, "Hardcover n’a pas pu lire les données de cette série."}
	}
	return obj(response["data"]), nil
}

func authorSignature(name string) string {
	parts := strings.Fields(canonical(name))
	slices.Sort(parts)
	return strings.Join(parts, " ")
}
func sameWriter(local, external string) bool {
	if external == "" || local == "" || local == "Auteur inconnu" {
		return false
	}
	if authorSignature(local) == authorSignature(external) {
		return true
	}
	for person := range strings.SplitSeq(local, ", ") {
		if len(strings.Fields(person)) >= 2 && authorSignature(person) == authorSignature(external) {
			return true
		}
	}
	return false
}

type hcSeed struct {
	localized []string
	codes     map[string]string
	titles    map[string]string
	query     string
}

func (s *shelfSeries) seed() hcSeed {
	seed := hcSeed{codes: map[string]string{}, titles: map[string]string{}, localized: []string{}}
	for i := 1; i <= s.through; i++ {
		pos := text(i)
		v := s.numbered[pos]
		if v == nil || v.book == nil || yes(v.book["provisional"]) || str(v.book, "provider") == "Hardcover" {
			continue
		}
		if id := isbn(str(v.book, "isbn")); id != "" && len(seed.codes) < 5 {
			seed.codes[id] = pos
		}
		title := shortTitle(str(v.book, "title"))
		if m := byline.FindStringSubmatch(str(v.book, "title")); m != nil && sameWriter(s.author, m[2]) && s.named(m[3]) {
			title = m[4]
		}
		if len(seed.localized) < 16 && len(title) > 2 {
			plain := strings.ReplaceAll(title, "’", "'")
			runes := []rune(plain)
			sentence := string(runes[0]) + strings.ToLower(string(runes[1:]))
			for _, t := range []string{plain, strings.ReplaceAll(plain, "'", "’"), sentence, strings.ReplaceAll(sentence, "'", "’")} {
				if !slices.Contains(seed.localized, t) {
					seed.localized = append(seed.localized, t)
				}
			}
		}
		seed.titles[pos] = canonical(title)
		if seed.query == "" {
			seed.query = title
		}
	}
	seed.query = limit(first(seed.query, s.name)+" "+s.author, 160)
	return seed
}

// Only accept unique matches. A search ranking or a series name alone is not
// evidence: translations need the same position and an ISBN or title + writer.
func identifySeries(s *shelfSeries, seed hcSeed, result M) (id string, verify bool) {
	scores := map[string]int{}
	positions := map[string]map[string]bool{}
	add := func(id string, score int) {
		if numeric.MatchString(id) {
			scores[id] = max(scores[id], score)
		}
	}
	for _, raw := range asList(result["localized"]) {
		ed := obj(raw)
		for _, item := range asList(obj(ed["book"])["book_series"]) {
			link := obj(item)
			r := obj(link["series"])
			pos := volumeNumber(str(link, "position"))
			if r["canonical_id"] != nil || seed.titles[pos] == "" || canonical(str(ed, "title")) != seed.titles[pos] || !sameWriter(s.author, str(obj(r["author"]), "name")) {
				continue
			}
			k := str(r, "id")
			if positions[k] == nil {
				positions[k] = map[string]bool{}
			}
			positions[k][pos] = true
			add(k, 4+min(len(positions[k])-1, 2))
		}
	}
	for _, raw := range asList(result["named"]) {
		r := obj(raw)
		if canonical(str(r, "name")) == canonical(s.name) && sameWriter(s.author, str(obj(r["author"]), "name")) {
			add(str(r, "id"), 3)
		}
	}
	for _, raw := range asList(result["editions"]) {
		ed := obj(raw)
		pos := first(seed.codes[str(ed, "isbn_13")], seed.codes[str(ed, "isbn_10")])
		if pos == "" {
			continue
		}
		for _, item := range asList(obj(ed["book"])["book_series"]) {
			link := obj(item)
			r := obj(link["series"])
			if r["canonical_id"] != nil || volumeNumber(str(link, "position")) != pos {
				continue
			}
			score := 7
			if canonical(str(r, "name")) == canonical(s.name) {
				score++
			}
			if sameWriter(s.author, str(obj(r["author"]), "name")) {
				score++
			}
			add(str(r, "id"), score)
		}
	}
	for _, hit := range asList(obj(obj(result["search"])["results"])["hits"]) {
		doc := obj(obj(hit)["document"])
		link := obj(doc["featured_series"])
		r := obj(link["series"])
		pos := volumeNumber(str(link, "position"))
		if !slices.ContainsFunc(stringsOf(doc["author_names"]), func(name string) bool { return sameWriter(s.author, name) }) {
			continue
		}
		switch {
		case canonical(str(r, "name")) == canonical(s.name):
			add(str(r, "id"), 3)
		case seed.titles[pos] != "" && seed.titles[pos] == canonical(str(doc, "title")):
			add(str(r, "id"), 2)
		case seed.titles[pos] != "":
			add(str(r, "id"), 1)
		}
	}
	best := 0
	for candidate, n := range scores {
		if n > best {
			best = n
			id = candidate
		} else if n == best {
			id = ""
		}
	}
	return id, best == 1 || best == 4 && len(positions[id]) == 1 || best == 3 && len(seed.titles) > 0
}

func hcSeriesEdition(s *shelfSeries, pos, f string, work M) M {
	authors := []string{}
	for _, v := range asList(work["contributions"]) {
		if name := str(obj(obj(v)["author"]), "name"); name != "" {
			authors = append(authors, name)
		}
	}
	var selected M
	best := -1
	for _, item := range asList(work[f]) {
		ed := obj(item)
		if !numeric.MatchString(str(ed, "id")) || str(obj(ed["language"]), "code2") != s.lang || strings.TrimSpace(str(ed, "title")) == "" || (number(ed["reading_format_id"]) == 2) != (f == "audio") {
			continue
		}
		cover := str(obj(ed["image"]), "url")
		if !strings.HasPrefix(cover, "https://assets.hardcover.app/") {
			cover = ""
		}
		score := 0
		if cover != "" {
			score++
		}
		if pos == "1" || !s.named(str(ed, "title")) {
			score += 2
		}
		if v := s.numbered[pos]; v != nil && !yes(v.book["provisional"]) && canonical(shortTitle(str(v.book, "title"))) == canonical(str(ed, "title")) {
			score += 4
		}
		if score <= best {
			continue
		}
		best = score
		selected = shape(M{"id": "hcs:" + s.id + ":" + pos + ":" + str(ed, "id"), "title": ed["title"], "author": first(strings.Join(authors, ", "), s.author), "language": langNames[s.lang], "formats": []string{f}, "isbn": ed["isbn_13"], "pages": ed["pages"], "year": ed["release_date"], "published": ed["release_date"], "cover": cover, "provider": "Hardcover", "seriesName": s.name, "seriesNumber": pos})
	}
	return selected
}

func assembleSeries(s *shelfSeries, series M, links []any, seed hcSeed, verify bool) M {
	primary := int(number(series["primary_books_count"]))
	if primary < 0 || primary > maxVolumes {
		primary = 0
	}
	works := map[string]M{}
	scores := map[string]int64{}
	tied := map[string]bool{}
	matched := !verify
	high := 0
	for _, item := range links {
		l := obj(item)
		work := obj(l["book"])
		pos := volumeNumber(str(l, "position"))
		n := int(number(pos))
		if n < 1 || n > maxVolumes || !numeric.MatchString(str(work, "id")) {
			continue
		}
		// A decimal entry may be an alternate split of an existing volume.
		// Never synthesize fractional gaps or try to turn it into the next book.
		if primary > 0 && n > primary && n > s.through {
			continue
		}
		high = max(high, n)
		rank := number(work["users_count"]) + 1
		if yes(l["featured"]) {
			rank += 1 << 40
		}
		if rank < scores[pos] {
			continue
		}
		if rank == scores[pos] && str(works[pos], "id") != str(work, "id") {
			tied[pos] = true
			continue
		}
		scores[pos], works[pos], tied[pos] = rank, work, false
	}
	volumes := M{}
	for pos, work := range works {
		if tied[pos] {
			continue
		}
		editions := M{}
		for _, f := range []string{"book", "audio"} {
			ed := hcSeriesEdition(s, pos, f, work)
			if ed == nil {
				continue
			}
			if seed.titles[pos] != "" && seed.titles[pos] == canonical(str(ed, "title")) && sameWriter(s.author, str(ed, "author")) {
				matched = true
			}
			editions[f] = ed
		}
		if len(editions) > 0 {
			volumes[pos] = editions
		}
	}
	if !matched || high == 0 {
		return nil
	}
	// A primary count alone may include announced books. Only extend a shelf
	// through released positions, and mark a final total when the series is closed.
	complete := yes(series["is_completed"]) && high == primary && len(works) == primary
	if high > len(works)+5 && !complete {
		return nil
	}
	return M{"id": str(series, "id"), "name": limit(series["name"], 180), "slug": limit(series["slug"], 150), "through": high, "complete": complete, "volumes": volumes}
}

func (a *App) fetchSeries(ctx context.Context, s *shelfSeries) (M, error) {
	seed := s.seed()
	ref, verify := s.reference, false
	if ref == "" {
		ids := []string{}
		for code := range seed.codes {
			ids = append(ids, code)
		}
		found, err := a.seriesQuery(ctx, hcIdentify, M{"name": s.name, "q": seed.query, "codes": ids, "titles": seed.localized, "lang": s.lang}, 4)
		if err != nil {
			return nil, err
		}
		ref, verify = identifySeries(s, seed, found)
		if ref == "" {
			return nil, nil
		}
	}
	where := M{"slug": M{"_eq": ref}, "canonical_id": M{"_is_null": true}}
	if numeric.MatchString(ref) {
		key, err := strconv.ParseInt(ref, 10, 32)
		if err != nil {
			return nil, invalid
		}
		delete(where, "slug")
		where["id"] = M{"_eq": key}
	}
	var links []any
	date := time.Now().UTC().Format(time.DateOnly)
	for offset := 0; offset < maxVolumes; offset += 80 {
		data, err := a.seriesQuery(ctx, hcSeriesPage, M{"where": where, "lang": s.lang, "offset": offset, "date": date}, 1)
		if err != nil {
			return nil, err
		}
		rows := asList(data["series"])
		if len(rows) != 1 {
			return nil, nil
		}
		series := obj(rows[0])
		page := asList(series["book_series"])
		links = append(links, page...)
		if len(page) < 80 {
			data := assembleSeries(s, series, links, seed, verify)
			if data != nil && len(s.disputed) > 0 {
				a.confirmBylines(ctx, s, data)
			}
			return data, nil
		}
	}
	return nil, bad(fmt.Sprintf("Cette série dépasse la limite de %d entrées.", maxVolumes))
}

func (a *App) confirmBylines(ctx context.Context, s *shelfSeries, data M) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	checks := 0
	for pos, raw := range obj(data["volumes"]) {
		ed := obj(obj(raw)["book"])
		title := str(ed, "title")
		if !s.disputed[pos+"|"+canonical(title)] || !sameWriter(s.author, str(ed, "author")) {
			continue
		}
		if checks >= 2 || ctx.Err() != nil {
			return
		}
		checks++
		for _, provider := range []string{"applebooks", "bnf"} {
			if !a.on(provider) {
				continue
			}
			var books []M
			q := title + " " + s.author
			if provider == "applebooks" {
				books, _ = a.appleSearch(ctx, q, "any", "book")
			} else {
				books, _ = a.bnfSearch(ctx, q, s.lang)
			}
			for _, b := range books {
				if sameWriter(s.author, str(b, "author")) && (canonical(shortTitle(str(b, "title"))) == canonical(title) || str(ed, "isbn") != "" && str(ed, "isbn") == str(b, "isbn")) {
					ed["confirmedBy"] = map[string]string{"applebooks": "Apple Books", "bnf": "BnF"}[provider]
					break
				}
			}
			if ed["confirmedBy"] != nil {
				break
			}
		}
	}
}
