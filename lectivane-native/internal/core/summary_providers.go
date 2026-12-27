package core

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// OPDS and the Web API have separate credentials. Never forward credentials
// from an import destination to a different catalogue or to a reader URL.
func (a *App) grimmorySummaryConfig() M {
	c := a.config("sendgrimmory")
	base := str(c, "url")
	if !yes(c["enabled"]) || c["mode"] != "upload" || base == "" || base != str(a.config("grimmory"), "url") || base != loginServer(c) {
		return nil
	}
	return c
}

func (a *App) grimmorySynopsis(ctx context.Context, b M) (string, error) {
	c := a.grimmorySummaryConfig()
	key := str(b, "readerId")
	if c == nil || !numeric.MatchString(key) {
		return "", nil
	}
	h, e := a.importAuth(ctx, "grimmory", c)
	if e != nil {
		return "", e
	}
	var book M
	if _, e = a.fetch(ctx, str(c, "url")+"/api/v1/books/"+key+"?withDescription=true", h, nil, &book); e != nil {
		return "", e
	}
	m := obj(book["metadata"])
	if str(book, "id") != key || canonical(str(m, "title")) != canonical(str(b, "title")) {
		return "", nil
	}
	if lang := code(m["language"]); lang != "" && code(b["language"]) != "" && lang != code(b["language"]) {
		return "", nil
	}
	if authors := stringsOf(m["authors"]); len(authors) > 0 && str(b, "author") != "Auteur inconnu" && !sameWriter(str(b, "author"), strings.Join(authors, ", ")) {
		return "", nil
	}
	return cleanSynopsis(str(m, "description")), nil
}

// Hardcover attaches the description to the work, not the edition. Only
// display it when the text itself gives enough evidence of the requested language.
var synopsisWords = map[string]string{
	"fr": "le la les des du une aux est dans sur que qui avec pour elle mais lui ses leur cette son sont au par pas",
	"en": "the a an with that in her his she and he of from for their is to who was but has this into will on",
	"de": "die der das in ist aus aber eine ein und den sie mit zu von für sich auf dem als im er auch",
	"it": "il lo la gli le una della nella che di ma per con si sono suo anche alla dei come un più del",
	"es": "el la los las una con del en de por que para es su pero sus se mientras al más ha como",
	"pt": "os as uma em para do da dos das com mas sua um na seu são que pelo por ao mais não como",
	"nl": "de een en het met op voor die dat van hij ze zij in zijn haar maar om te ook naar uit is",
}

func synopsisLanguage(s string) string {
	words := " " + strings.ToLower(strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) }), " ")) + " "
	var lang string
	score, other := 0, 0
	for id, list := range synopsisWords {
		count := 0
		for w := range strings.FieldsSeq(list) {
			if strings.Contains(words, " "+w+" ") {
				count++
			}
		}
		if count > score {
			lang, score, other = id, count, score
		} else {
			other = max(other, count)
		}
	}
	if score >= 3 && score >= other+2 {
		return lang
	}
	return ""
}

func likelySynopsisLanguage(s, lang string) bool {
	return lang != "" && synopsisLanguage(s) == lang
}

const hcSynopsis = `query Synopsis($titles:[String!]!,$isbns:[String!]!,$lang:String!){
 editions(limit:20,where:{_or:[{title:{_in:$titles}},{isbn_13:{_in:$isbns}}],language:{code2:{_eq:$lang}}}){
  title isbn_13 language{code2} book{id description contributions(limit:5,where:{contributor_role_id:{_eq:1}}){author{name}}}
 }
}`

func (a *App) hardcoverSynopsis(ctx context.Context, c, b M, lang string) (string, error) {
	codes := []string{}
	if n := isbn(str(b, "isbn")); n != "" {
		codes = append(codes, n)
	}
	vars := M{"titles": []string{str(b, "title")}, "isbns": codes, "lang": lang}
	h := headers{"Authorization": "Bearer " + strings.TrimSpace(strings.TrimPrefix(str(c, "key"), "Bearer "))}
	var result M
	if _, e := a.fetch(ctx, "https://api.hardcover.app/v1/graphql", h, M{"query": hcSynopsis, "variables": vars}, &result); e != nil {
		return "", e
	}
	if len(asList(result["errors"])) > 0 || result["data"] == nil {
		return "", invalid
	}
	var candidates []M
	for _, row := range asList(obj(result["data"])["editions"]) {
		ed := obj(row)
		work := obj(ed["book"])
		var authors []string
		for _, v := range asList(work["contributions"]) {
			if name := str(obj(obj(v)["author"]), "name"); name != "" {
				authors = append(authors, name)
			}
		}
		candidates = append(candidates, M{"workId": work["id"], "language": obj(ed["language"])["code2"], "title": ed["title"], "author": strings.Join(authors, ", "), "isbn": ed["isbn_13"], "description": work["description"]})
	}
	s := cleanSynopsis(str(bestSynopsis(b, lang, candidates), "description"))
	if !likelySynopsisLanguage(s, lang) {
		return "", nil
	}
	return s, nil
}

var olEditionKey = regexp.MustCompile("^OL[1-9][0-9]{0,16}M$")

func (a *App) openSynopsis(ctx context.Context, b M, lang string) (string, error) {
	id := strings.TrimPrefix(str(b, "id"), "ol:")
	if !olEditionKey.MatchString(id) {
		items, e := a.metadata(ctx, "openlibrary", nil, first(str(b, "isbn"), str(b, "title")), lang)
		if e != nil {
			return "", e
		}
		id = strings.TrimPrefix(str(bestSynopsis(b, lang, items), "id"), "ol:")
		if !olEditionKey.MatchString(id) {
			return "", nil
		}
		// Space out the search and edition requests to this public endpoint.
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Second):
		}
	}
	var row M
	if _, e := a.fetch(ctx, "https://openlibrary.org/books/"+id+".json", nil, nil, &row); e != nil {
		return "", e
	}
	if str(row, "key") != "/books/"+id || canonical(str(row, "title")) != canonical(str(b, "title")) {
		return "", nil
	}
	s := cleanSynopsis(first(str(row, "description"), str(obj(row["description"]), "value")))
	if !likelySynopsisLanguage(s, lang) {
		return "", nil
	}
	return s, nil
}

// A French storefront includes books in many languages. Search a short title
// and check the actual prose before considering metadata for this work.
func (a *App) appleSynopsis(ctx context.Context, b M, lang string) (string, error) {
	title := shortTitle(str(b, "title"))
	format := first(str(b, "preferred"), "book")
	items, err := a.appleSearch(ctx, title, "any", format)
	if err != nil {
		return "", err
	}
	var candidates []M
	for _, item := range items {
		if !likelySynopsisLanguage(str(item, "description"), lang) {
			continue
		}
		if language := str(item, "language"); language != "" && code(language) != lang {
			continue
		}
		// The estimate belongs to this text only, never to the saved edition.
		candidate := combine(item, M{"language": lang})
		if synopsisRank(b, candidate, lang) > 0 {
			candidates = append(candidates, candidate)
		}
	}
	match := bestSynopsis(b, lang, candidates)
	return cleanSynopsis(str(match, "description")), nil
}

func (a *App) providerSynopsis(ctx context.Context, provider string, b M, lang string) (string, error) {
	c := a.config(provider)
	if !enabled(c, provider) {
		return "", nil
	}
	title := str(b, "title")
	switch provider {
	case "grimmory":
		return a.grimmorySynopsis(ctx, b)
	case "hardcover":
		return a.hardcoverSynopsis(ctx, c, b, lang)
	case "openlibrary":
		return a.openSynopsis(ctx, b, lang)
	case "applebooks":
		return a.appleSynopsis(ctx, b, lang)
	case "google", "bnf":
		q := title
		if provider == "google" {
			// Searching only the foreign ISBN would exclude translated editions.
			q = title + " " + str(b, "author")
			if code(b["language"]) == lang && str(b, "description") == "" {
				q = first(str(b, "isbn"), q)
			}
		}
		items, err := a.metadata(ctx, provider, c, q, lang)
		if err != nil {
			return "", err
		}
		return cleanSynopsis(str(bestSynopsis(b, lang, items), "description")), nil
	}
	return "", nil
}

func (a *App) lookupSynopsis(parent context.Context, uid int64, b M, lang string, active []string) (M, bool) {
	ctx, stop := context.WithTimeout(parent, 12*time.Second)
	defer stop()
	failed := false
	original := b
	resolved := false
	for _, provider := range active {
		if ctx.Err() != nil {
			failed = true
			break
		}
		if !resolved && provider != "grimmory" {
			b = a.synopsisEdition(ctx, uid, original, lang)
			resolved = true
		}
		req, cancel := context.WithTimeout(ctx, 4*time.Second)
		description, err := a.providerSynopsis(req, provider, b, lang)
		cancel()
		if err != nil {
			failed = true
			continue
		}
		if description != "" && (lang != "fr" || likelySynopsisLanguage(description, lang)) {
			return M{"description": description, "source": str(definitionsByID[provider], "name")}, false
		}
	}
	return M{"description": "", "source": ""}, failed
}
