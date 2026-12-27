package core

import (
	"context"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

var langNames = map[string]string{"fr": "Français", "en": "Anglais", "es": "Espagnol", "de": "Allemand", "it": "Italien", "pt": "Portugais", "nl": "Néerlandais"}
var iso = map[string]string{"fr": "fre", "en": "eng", "es": "spa", "de": "ger", "it": "ita", "pt": "por", "nl": "dut"}
var aliases = map[string]string{"fr": "fr fre fra francais francaise french vf vff", "en": "en eng english anglais anglaise", "es": "es spa spanish espagnol espanol", "de": "de ger deu german deutsch allemand", "it": "it ita italian italien italiano", "pt": "pt por portuguese portugais portugues", "nl": "nl dut nld dutch neerlandais nederlands"}
var region = regexp.MustCompile(`(?i)^([a-z]{2,3})[-_][a-z]{2}$`)

func code(v any) string {
	values := stringsOf(v)
	if len(values) == 0 {
		values = strings.FieldsFunc(text(v), func(r rune) bool { return strings.ContainsRune(",;/+", r) })
	}
	lang := ""
	for _, raw := range values {
		k := canonical(region.ReplaceAllString(strings.TrimSpace(raw), "$1"))
		current := ""
		for id, names := range aliases {
			if slices.Contains(strings.Fields(names), k) {
				current = id
				break
			}
		}
		if current == "" || lang != "" && current != lang {
			return ""
		}
		lang = current
	}
	return lang
}
func inLanguage(b M, lang string) M {
	if lang == "any" || lang == "" {
		return b
	}
	formats := []string{}
	for _, f := range stringsOf(b["formats"]) {
		if code(first(str(obj(b[f+"Edition"]), "language"), str(b, "language"))) == lang {
			formats = append(formats, f)
		}
	}
	if len(formats) == 0 {
		return nil
	}
	out := combine(b, M{"formats": formats})
	if !slices.Contains(formats, str(out, "preferred")) {
		out["preferred"] = formats[0]
	}
	return out
}

var searchIDs = []string{"hardcover", "openlibrary", "google", "applebooks", "bnf", "comicvine", "mangadex", "jikan", "anilist", "gutenberg", "librivox"}

func publicMetadata(id string) bool {
	return !among(id, "google", "hardcover", "comicvine", "mangadex", "jikan", "anilist")
}
func providers(u user, configs map[string]M) []string {
	ids := []string{}
	for _, id := range searchIDs {
		if enabled(configs[id], id) && (u.ID != 0 || publicMetadata(id)) {
			ids = append(ids, id)
		}
	}
	return ids
}
func (a *App) search(ctx context.Context, u user, params url.Values) (any, error) {
	lang := first(params.Get("lang"), "any")
	if u.ID != 0 {
		lang = a.language(u.ID)
	}
	q := limit(params.Get("q"), 140)
	if len([]rune(q)) < 2 || lang != "any" && iso[lang] == "" {
		return nil, bad("Vérifiez la langue et saisissez au moins deux caractères.")
	}
	configs := map[string]M{}
	for _, id := range searchIDs {
		configs[id] = a.config(id)
	}
	ids := providers(u, configs)
	if id := params.Get("provider"); id != "" {
		if !slices.Contains(ids, id) {
			return nil, bad("Fournisseur indisponible.")
		}
		ids = []string{id}
	}
	jobs := map[string]func() ([]M, error){}
	for _, id := range ids {
		if id == "comicvine" && (params.Get("format") == "audio" || !among(params.Get("category"), "", "all", "bd") || lang != "any" || isbn(q) != "") {
			continue
		}
		if among(id, "mangadex", "jikan", "anilist") && (params.Get("format") == "audio" || among(params.Get("category"), "book", "bd", "review") || lang != "any" && id != "mangadex" || isbn(q) != "") {
			continue
		}
		if params.Get("format") == "audio" && among(id, "gutenberg", "bnf") || params.Get("format") == "book" && id == "librivox" {
			continue
		}
		jobs[id] = func() ([]M, error) {
			if id == "applebooks" {
				return a.appleSearch(ctx, q, lang, params.Get("format"))
			}
			return a.metadata(ctx, id, configs[id], q, lang)
		}
	}
	books, problems := a.collect(ctx, jobs)
	public := []M{}
	for _, b := range books {
		public = append(public, visible(b))
	}
	if len(books) > 0 {
		if err := a.saveBooks(ctx, books); err != nil {
			return nil, err
		}
	}
	return M{"books": public, "errors": problems}, nil
}
func (a *App) collect(ctx context.Context, jobs map[string]func() ([]M, error)) ([]M, []string) {
	var wg sync.WaitGroup
	var mu sync.Mutex
	items := []M{}
	problems := []string{}
	for id, fn := range jobs {
		wg.Go(func() {
			select {
			case <-ctx.Done():
				return
			case a.searchSlots <- struct{}{}:
				defer func() { <-a.searchSlots }()
			}
			rows, e := fn()
			mu.Lock()
			defer mu.Unlock()
			if e != nil {
				problems = append(problems, first(str(definitionsByID[id], "name"), id))
				return
			}
			items = append(items, rows...)
		})
	}
	wg.Wait()
	return items, problems
}

var printingYear = regexp.MustCompile(`\b[12][0-9]{3}\b`)

const olFields = "key,title,author_name,first_publish_year,cover_i,subject,ratings_average,ratings_count,number_of_pages_median,editions,editions.key,editions.title,editions.isbn,editions.cover_i,editions.language,editions.publisher"

func openBook(w M, lang string) M {
	var edition M
	preferred := lang
	if lang == "any" {
		preferred = "fr"
	}
	for _, v := range asList(obj(w["editions"])["docs"]) {
		e := obj(v)
		if code(e["language"]) == preferred {
			edition = e
			break
		}
		if lang == "any" && edition == nil {
			edition = e
		}
	}
	if str(w, "key") == "" || lang != "any" && str(edition, "title") == "" {
		return nil
	}
	cover := first(str(edition, "cover_i"), str(w, "cover_i"))
	image := ""
	if numeric.MatchString(cover) {
		image = "https://covers.openlibrary.org/b/id/" + cover + "-M.jpg?default=false"
	}
	b := M{"id": "ol:" + path.Base(first(str(edition, "key"), str(w, "key"))), "title": first(str(edition, "title"), str(w, "title")), "author": strings.Join(stringsOf(w["author_name"]), ", "), "year": w["first_publish_year"], "genre": primaryGenre(w["subject"]), "pages": w["number_of_pages_median"], "publisher": head(edition["publisher"]), "language": first(langNames[code(edition["language"])], head(edition["language"])), "cover": image, "isbn": head(edition["isbn"]), "rating": w["ratings_average"], "provider": "Open Library"}
	return shape(b)
}
func (a *App) metadata(ctx context.Context, id string, c M, q, lang string) ([]M, error) {
	return a.metadataResults(ctx, id, c, q, lang, false)
}

func (a *App) metadataResults(ctx context.Context, id string, c M, q, lang string, editions bool) ([]M, error) {
	var uri, key string
	var payload any
	h := headers{}
	params := url.Values{}
	term := first(isbn(q), q)
	switch id {
	case "comicvine":
		return a.comicVineSearch(ctx, c, q)
	case "mangadex", "jikan", "anilist":
		return a.searchManga(ctx, id, q, lang)
	case "applebooks":
		return a.appleSearch(ctx, q, lang, "all")
	case "bnf":
		return a.bnfSearch(ctx, q, lang)
	case "openlibrary":
		uri = "https://openlibrary.org/search.json"
		key = "docs"
		params.Set("lang", "fr")
		params.Set("fields", olFields)
		if editions {
			params.Set("fields", olFields+",editions.publish_date")
		}
		params.Set("limit", "24")
		if lang != "any" {
			term = "(" + term + ") AND language:" + iso[lang]
			params.Set("lang", lang)
		}
		params.Set("q", term)
	case "google":
		uri = "https://www.googleapis.com/books/v1/volumes"
		key = "items"
		if isbn(q) != "" {
			term = "isbn:" + term
		}
		params = url.Values{"q": {term}, "maxResults": {"16"}, "printType": {"books"}, "key": {str(c, "key")}}
		if lang != "any" {
			params.Set("langRestrict", lang)
		}
	case "hardcover":
		uri = "https://api.hardcover.app/v1/graphql"
		key = "hits"
		h["Authorization"] = "Bearer " + strings.TrimSpace(strings.TrimPrefix(str(c, "key"), "Bearer "))
		payload = M{"query": `query Search($q: String!) { search(query: $q, query_type: "books", per_page: 20, page: 1) { results } }`, "variables": M{"q": term}}
	case "gutenberg":
		uri = "https://gutendex.com/books/"
		key = "results"
		params.Set("search", q)
		if lang != "any" {
			params.Set("languages", lang)
		}
	case "librivox":
		uri = "https://librivox.org/api/feed/audiobooks/"
		key = "books"
		params = url.Values{"format": {"json"}, "title": {"^" + q}, "limit": {"12"}, "coverart": {"1"}, "extended": {"1"}}
	default:
		return nil, invalid
	}
	if len(params) > 0 {
		uri += "?" + params.Encode()
	}
	var data M
	requestCtx := ctx
	if id == "gutenberg" {
		var stop context.CancelFunc
		requestCtx, stop = context.WithTimeout(ctx, 4*time.Second)
		defer stop()
	}
	if _, e := a.fetch(requestCtx, uri, h, payload, &data); e != nil {
		if id == "gutenberg" && ctx.Err() == nil {
			return a.gutenbergOPDS(ctx, q, lang)
		}
		if id == "librivox" && safeError(e) == "HTTP 404" {
			return nil, nil
		}
		return nil, e
	}
	if id == "hardcover" {
		v := obj(obj(data["data"])["search"])["results"]
		data = obj(v)
		if text(v) != "" {
			data = decode(v)
		}
		if data["hits"] == nil {
			return nil, invalid
		}
		if editions || lang != "any" && iso[lang] != "" {
			return a.hardcoverEditions(ctx, asList(data["hits"]), lang, editions)
		}
	}
	books := []M{}
	for _, v := range asList(data[key]) {
		row := obj(v)
		var b M
		switch id {
		case "openlibrary":
			if editions {
				// first_publish_year belongs to the work and can be decades
				// earlier than this specific printing.
				for _, item := range asList(obj(row["editions"])["docs"]) {
					ed := obj(item)
					if str(ed, "key") == "" || str(ed, "title") == "" {
						continue
					}
					one := combine(row, M{"editions": M{"docs": []M{ed}}, "first_publish_year": printingYear.FindString(text(ed["publish_date"])), "cover_i": nil})
					if copy := openBook(one, lang); copy != nil {
						copy["formats"] = []string{"book"}
						books = append(books, copy)
					}
				}
				continue
			}
			b = openBook(row, lang)
		case "google":
			m := obj(row["volumeInfo"])
			b = M{"id": "gb:" + str(row, "id"), "title": m["title"], "author": strings.Join(stringsOf(m["authors"]), ", "), "year": m["publishedDate"], "publisher": m["publisher"], "language": m["language"], "cover": strings.Replace(str(obj(m["imageLinks"]), "thumbnail"), "http://", "https://", 1), "genre": primaryGenre(m["categories"]), "description": m["description"], "pages": m["pageCount"], "rating": m["averageRating"]}
			for _, v := range asList(m["industryIdentifiers"]) {
				if obj(v)["type"] == "ISBN_13" {
					b["isbn"] = obj(v)["identifier"]
				}
			}
		case "hardcover":
			m := obj(row["document"])
			l := obj(m["language"])
			names := stringsOf(m["author_names"])
			if len(names) == 0 {
				for _, v := range asList(m["cached_contributors"]) {
					names = append(names, str(obj(obj(v)["author"]), "name"))
				}
			}
			b = M{"id": "hc:" + str(m, "id"), "title": m["title"], "author": strings.Join(names, ", "), "year": first(str(m, "release_year"), str(m, "release_date")), "language": first(str(m, "language_code"), str(l, "code2"), str(l, "name"), str(m, "language")), "description": m["description"], "genre": primaryGenre(m["genres"]), "cover": first(str(obj(m["image"]), "url"), str(obj(m["cached_image"]), "url")), "pages": m["pages"], "rating": m["rating"], "isbn": head(m["isbns"])}
		case "gutenberg":
			formats := obj(row["formats"])
			link := str(formats, "application/epub+zip")
			if link == "" {
				continue
			}
			authors := fieldList(row["authors"], "name")
			for i, s := range authors {
				last, firstName, found := strings.Cut(s, ", ")
				if found {
					authors[i] = firstName + " " + last
				}
			}
			language := strings.Join(stringsOf(row["languages"]), ", ")
			b = M{"id": "pg:" + str(row, "id"), "title": row["title"], "author": strings.Join(authors, ", "), "language": language, "genre": primaryGenre(row["bookshelves"]), "description": head(row["summaries"]), "cover": formats["image/jpeg"], "formats": []string{"book"}, "release": M{"source": "web", "format": "book", "ext": "epub", "language": language, "url": link, "name": "Gutenberg · EPUB · " + language + " · " + str(row, "title")}}
		case "librivox":
			authors := []string{}
			readers := []string{}
			for _, v := range asList(row["authors"]) {
				authors = append(authors, strings.TrimSpace(str(obj(v), "first_name")+" "+str(obj(v), "last_name")))
			}
			for _, v := range asList(row["sections"]) {
				for _, s := range fieldList(obj(v)["readers"], "display_name") {
					if len(readers) < 4 && !slices.Contains(readers, s) {
						readers = append(readers, s)
					}
				}
			}
			b = M{"id": "lv:" + str(row, "id"), "title": row["title"], "author": strings.Join(authors, ", "), "year": row["copyright_year"], "description": plain(str(row, "description")), "duration": row["totaltime"], "language": row["language"], "formats": []string{"audio"}, "cover": first(str(row, "coverart_thumbnail"), str(row, "coverart_jpg")), "genre": primaryGenre(fieldList(row["genres"], "name")), "narrator": strings.Join(readers, ", ")}
			if str(row, "url_zip_file") != "" {
				b["release"] = M{"source": "web", "format": "audio", "ext": "zip", "language": row["language"], "url": row["url_zip_file"], "name": "LibriVox · MP3 (ZIP) · " + str(row, "language") + " · " + str(row, "title")}
			}
		}
		if b == nil || limit(b["title"], 300) == "" || strings.HasSuffix(str(b, "id"), ":") {
			continue
		}
		b["provider"] = definitionsByID[id]["name"]
		shape(b)
		if inLanguage(b, lang) != nil {
			books = append(books, b)
		}
		if len(books) >= 36 {
			break
		}
	}
	return books, nil
}
