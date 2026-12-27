package core

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"time"
)

// A French storefront also lists editions in other languages. Never assign the
// storefront language to an edition, including when its product page is missing.
func appleMetadata(b M, data []byte) {
	for _, m := range appleLD.FindAllSubmatch(data, 8) {
		row := decode(m[1])
		if lang := code(row["inLanguage"]); lang != "" {
			b["language"] = langNames[lang]
			b["isbn"] = isbn(str(row, "isbn"))
			b["pages"] = row["numberOfPages"]
			return
		}
	}
	if m := appleLang.FindSubmatch(data); len(m) > 0 {
		b["language"] = langNames[code(m[1])]
	}
}

func appleBook(row M, format string) M {
	key, dimensions := "track", "360x540bb.jpg"
	if format == "audio" {
		key, dimensions = "collection", "540x540bb.jpg"
	}
	id, title := str(row, key+"Id"), str(row, key+"Name")
	if !numeric.MatchString(id) || title == "" {
		return nil
	}
	uri, _, _ := strings.Cut(str(row, key+"ViewUrl"), "?")
	if !applePage.MatchString(uri) || !strings.HasSuffix(uri, "/id"+id) {
		uri = ""
	}
	cover := ""
	if u, err := webURL(str(row, "artworkUrl100")); err == nil && u.Scheme == "https" && strings.HasSuffix(u.Hostname(), ".mzstatic.com") && u.User == nil {
		u.Path = u.Path[:strings.LastIndex(u.Path, "/")+1] + dimensions
		u.RawQuery = ""
		cover = u.String()
	}
	date := limit(row["releaseDate"], 10)
	return shape(M{"id": "apple:" + id, "title": title, "author": row["artistName"], "cover": cover, "published": date, "year": date, "genre": primaryGenre(row["genres"]), "description": plain(str(row, "description")), "rating": row["averageUserRating"], "provider": "Apple Books France", "formats": []string{format}, "applePage": uri})
}

func (a *App) appleSearch(ctx context.Context, q, lang, format string) ([]M, error) {
	ctx, stop := context.WithTimeout(ctx, 11*time.Second)
	defer stop()
	var books []M
	var problem error
	successes := 0
	for _, f := range []string{"book", "audio"} {
		if format == "book" && f != "book" || format == "audio" && f != "audio" {
			continue
		}
		kind := "ebook"
		if f == "audio" {
			kind = "audiobook"
		}
		params := url.Values{"country": {"fr"}, "limit": {"12"}, "media": {kind}, "entity": {kind}, "term": {first(isbn(q), q)}}
		var data M
		if _, err := a.fetch(ctx, "https://itunes.apple.com/search?"+params.Encode(), nil, nil, &data); err != nil {
			problem = err
			continue
		}
		successes++
		candidates := []M{}
		for _, item := range asList(data["results"]) {
			if b := appleBook(obj(item), f); b != nil {
				candidates = append(candidates, b)
			}
		}
		term := canonical(q)
		sort.SliceStable(candidates, func(i, j int) bool {
			return canonical(str(candidates[i], "title")) == term && canonical(str(candidates[j], "title")) != term
		})
		lookups := 0
		for _, b := range candidates {
			if prev, e := a.book(ctx, str(b, "id")); e == nil && code(prev["language"]) != "" {
				for _, key := range []string{"language", "isbn", "pages", "publisher"} {
					if prev[key] != nil {
						b[key] = prev[key]
					}
				}
			}
			if lang != "any" && str(b, "language") == "" && str(b, "applePage") != "" && lookups < 4 && ctx.Err() == nil {
				lookups++
				req, cancel := context.WithTimeout(ctx, 2200*time.Millisecond)
				page, _, err := request(req, a.client, str(b, "applePage"), nil, nil)
				cancel()
				if err != nil {
					problem = err
					continue
				}
				appleMetadata(b, page)
			}
			if b = inLanguage(shape(b), lang); b != nil {
				books = append(books, b)
			}
		}
	}
	if successes == 0 || len(books) == 0 && problem != nil {
		return nil, problem
	}
	return books, nil
}
