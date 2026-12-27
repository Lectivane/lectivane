package core

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

const mangaQuery = `query SearchManga($query: String!) {
 Page(page:1,perPage:12) {
  media(search:$query,type:MANGA,format:MANGA,isAdult:false,sort:SEARCH_MATCH) {
   id title { romaji english native } volumes description(asHtml:false)
   coverImage { large } startDate {year} averageScore isAdult format
   staff(page:1,perPage:6) { edges { role node {name {full}} } }
  }
 }
}`

var mdUUID = regexp.MustCompile(`(?i)^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var mdCover = regexp.MustCompile(`(?i)^[a-f0-9-]{36}\.(?:jpg|jpeg|png|webp)$`)
var mdLink = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)

func (a *App) mangaChart(ctx context.Context, provider string) ([]M, error) {
	var uri string
	var data M
	var payload any
	interval := 1100 * time.Millisecond
	switch provider {
	case "mangadex":
		uri = "https://api.mangadex.org/manga?" + url.Values{"includes[]": {"cover_art", "author", "artist"}, "limit": {"24"}, "contentRating[]": {"safe"}, "order[followedCount]": {"desc"}, "availableTranslatedLanguage[]": {"fr"}}.Encode()
	case "jikan":
		uri = "https://api.jikan.moe/v4/top/manga?type=manga&filter=bypopularity&sfw=true&limit=24"
	case "anilist":
		interval = 2100 * time.Millisecond
		uri = "https://graphql.anilist.co"
		q := strings.NewReplacer("SearchManga($query: String!)", "TrendingManga", "perPage:12", "perPage:24", "search:$query,", "", "SEARCH_MATCH", "TRENDING_DESC").Replace(mangaQuery)
		payload = M{"query": q}
	default:
		return nil, invalid
	}
	if err := a.mangaSlot(ctx, provider, interval); err != nil {
		return nil, err
	}
	job, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if _, err := a.fetch(job, uri, headers{"Accept": "application/json"}, payload, &data); err != nil {
		return nil, err
	}
	return mangaResults(provider, data, "any")
}

// A series record is not proof that a particular translated volume exists.
// Only MangaDex exposes available translation languages in these searches.
func (a *App) searchManga(ctx context.Context, provider, q, lang string) ([]M, error) {
	var uri string
	var payload any
	var interval time.Duration
	if lang != "any" && provider != "mangadex" {
		return nil, nil
	}
	switch provider {
	case "mangadex":
		params := url.Values{"title": {q}, "includes[]": {"cover_art", "author", "artist"}, "limit": {"12"}, "contentRating[]": {"safe"}, "order[relevance]": {"desc"}}
		if lang != "any" {
			params.Set("availableTranslatedLanguage[]", lang)
		}
		uri = "https://api.mangadex.org/manga?" + params.Encode()
		interval = 500 * time.Millisecond
	case "jikan":
		uri = "https://api.jikan.moe/v4/manga?" + url.Values{"q": {q}, "type": {"manga"}, "sfw": {"true"}, "limit": {"12"}}.Encode()
		interval = 1100 * time.Millisecond
	case "anilist":
		uri = "https://graphql.anilist.co"
		payload = M{"query": mangaQuery, "variables": M{"query": q}}
		interval = 2100 * time.Millisecond
	default:
		return nil, invalid
	}
	if err := a.mangaSlot(ctx, provider, interval); err != nil {
		return nil, err
	}
	job, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	var result M
	if _, err := a.fetch(job, uri, headers{"Accept": "application/json"}, payload, &result); err != nil {
		if safeError(err) == "HTTP 429" {
			a.lock.Lock()
			a.mangaNext[provider] = time.Now().Add(time.Minute)
			a.lock.Unlock()
		}
		return nil, err
	}
	return mangaResults(provider, result, lang)
}

func (a *App) mangaSlot(ctx context.Context, id string, interval time.Duration) error {
	a.lock.Lock()
	if a.mangaNext == nil {
		a.mangaNext = map[string]time.Time{}
	}
	wait := max(time.Until(a.mangaNext[id]), 0)
	if wait > interval {
		a.lock.Unlock()
		return slowDown
	}
	a.mangaNext[id] = time.Now().Add(wait + interval)
	a.lock.Unlock()
	if wait == 0 {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(wait):
		return nil
	}
}

func mangaResults(provider string, data M, lang string) ([]M, error) {
	rows := asList(data["data"])
	if provider == "anilist" {
		rows = asList(obj(obj(data["data"])["Page"])["media"])
	}
	if rows == nil || len(asList(data["errors"])) > 0 {
		return nil, bad("Catalogue de mangas indisponible.")
	}
	books := []M{}
	for _, v := range rows {
		entry := obj(v)
		b := M{"provider": definitionsByID[provider]["name"], "genre": "Manga", "formats": []string{"book"}, "mangaSeries": true}
		var id string
		var rating float64
		switch provider {
		case "mangadex":
			id = str(entry, "id")
			m := obj(entry["attributes"])
			if !mdUUID.MatchString(id) || str(m, "contentRating") != "safe" || entry["type"] != "manga" {
				continue
			}
			prefer := lang
			if lang == "any" {
				prefer = "fr"
			}
			if slices.Contains(stringsOf(m["availableTranslatedLanguages"]), prefer) {
				b["language"] = prefer
			} else if lang != "any" {
				continue
			}
			titles := combine(obj(m["title"]))
			for _, alt := range asList(m["altTitles"]) {
				for k, s := range obj(alt) {
					if str(titles, k) == "" {
						titles[k] = s
					}
				}
			}
			b["title"] = first(str(titles, prefer), str(titles, "en"), str(titles, "ja-ro"), str(titles, str(m, "originalLanguage")), str(titles, "ja"))
			desc := obj(m["description"])
			b["description"] = mdLink.ReplaceAllString(first(str(desc, prefer), str(desc, "fr"), str(desc, "en")), "$1")
			b["year"] = m["year"]
			if m["status"] == "completed" {
				b["seriesTotal"] = m["lastVolume"]
			}
			var authors, artists []string
			for _, raw := range asList(entry["relationships"]) {
				r := obj(raw)
				attr := obj(r["attributes"])
				switch r["type"] {
				case "author":
					authors = append(authors, str(attr, "name"))
				case "artist":
					artists = append(artists, str(attr, "name"))
				case "cover_art":
					if f := str(attr, "fileName"); mdCover.MatchString(f) {
						b["cover"] = "https://uploads.mangadex.org/covers/" + id + "/" + f + ".512.jpg"
					}
				}
			}
			b["author"] = first(strings.Join(authors, ", "), strings.Join(artists, ", "))
		case "jikan":
			id = str(entry, "mal_id")
			if !numeric.MatchString(id) || entry["type"] != "Manga" {
				continue
			}
			b["title"] = first(str(entry, "title"), str(entry, "title_english"), str(entry, "title_japanese"))
			authors := fieldList(entry["authors"], "name")
			for i, s := range authors {
				if last, first, ok := strings.Cut(s, ", "); ok {
					authors[i] = first + " " + last
				}
			}
			b["author"] = strings.Join(authors, ", ")
			b["description"] = entry["synopsis"]
			b["year"] = obj(entry["published"])["from"]
			b["seriesTotal"] = entry["volumes"]
			rating = float(entry["score"]) / 2
			jpg := obj(obj(entry["images"])["jpg"])
			if src := first(str(jpg, "large_image_url"), str(jpg, "image_url")); strings.HasPrefix(src, "https://cdn.myanimelist.net/") {
				b["cover"] = src
			}
		case "anilist":
			id = str(entry, "id")
			if !numeric.MatchString(id) || entry["isAdult"] != false || entry["format"] != "MANGA" {
				continue
			}
			titles := obj(entry["title"])
			b["title"] = first(str(titles, "romaji"), str(titles, "english"), str(titles, "native"))
			var writer, illustrator string
			for _, staff := range asList(obj(entry["staff"])["edges"]) {
				edge := obj(staff)
				name := str(obj(obj(edge["node"])["name"]), "full")
				switch canonical(str(edge, "role")) {
				case "story", "story art", "original creator", "original story":
					writer = first(writer, name)
				case "art":
					illustrator = first(illustrator, name)
				}
			}
			b["author"] = first(writer, illustrator)
			b["description"] = entry["description"]
			b["year"] = obj(entry["startDate"])["year"]
			b["seriesTotal"] = entry["volumes"]
			rating = float(entry["averageScore"]) / 20
			src := str(obj(entry["coverImage"]), "large")
			if strings.HasPrefix(src, "https://s4.anilist.co/") || strings.HasPrefix(src, "https://s.anilist.co/") {
				b["cover"] = src
			}
		default:
			return nil, invalid
		}
		if str(b, "title") == "" {
			continue
		}
		b["id"] = provider + ":" + id
		b["seriesName"] = b["title"]
		b["description"] = cleanSynopsis(str(b, "description"))
		if rating > 0 && rating <= 5 {
			b["rating"] = fmt.Sprintf("%.2f", rating)
		}
		books = append(books, shape(b))
	}
	return books, nil
}
