package core

import (
	"context"
	"encoding/xml"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const gutenbergOrigin = "https://www.gutenberg.org"

var gutenbergEntry = regexp.MustCompile(`^/ebooks/([1-9]\d{0,9})\.opds$`)

// Limit both the number of edition lookups and the entire fallback duration.
// The search feed only supplies a title. The detail feed specifies the language
// and actual acquisition formats for this edition.
func (a *App) gutenbergOPDS(ctx context.Context, q, lang string) ([]M, error) {
	ctx, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	feedURL := gutenbergOrigin + "/ebooks/search.opds/?" + url.Values{"query": {q}}.Encode()
	load := func(uri string) (atomFeed, error) {
		data, _, e := request(ctx, a.client, uri, headers{"Accept": "application/atom+xml"}, nil)
		if e != nil {
			return atomFeed{}, e
		}
		var feed atomFeed
		if e = xml.Unmarshal(data, &feed); e != nil {
			return atomFeed{}, bad("Catalogue Gutenberg illisible.")
		}
		return feed, nil
	}
	titles, e := load(feedURL)
	if e != nil {
		return nil, e
	}
	books := []M{}
	seen := map[string]bool{}
	good := 0
	for _, summary := range titles.Entries {
		if len(seen) >= 6 || ctx.Err() != nil {
			break
		}
		id := ""
		for _, l := range summary.Links {
			if l.Rel != "subsection" {
				continue
			}
			u, e := url.Parse(sameOrigin(feedURL, l.Href))
			if e != nil {
				continue
			}
			if m := gutenbergEntry.FindStringSubmatch(u.Path); len(m) > 0 {
				id = m[1]
				break
			}
		}
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		uri := gutenbergOrigin + "/ebooks/" + id + ".opds"
		details, err := load(uri)
		if err != nil {
			if safeError(err) == "HTTP 429" {
				break
			}
			continue
		}
		good++
		var best M
		quality := 0
		for _, item := range details.Entries {
			if lang != "any" && lang != code(item.Language) {
				continue
			}
			cover := ""
			for _, l := range item.Links {
				if l.Rel == "http://opds-spec.org/image" && l.Type == "image/jpeg" {
					cover = sameOrigin(uri, l.Href)
				}
			}
			for _, l := range item.Links {
				if !strings.HasPrefix(l.Rel, "http://opds-spec.org/acquisition") || l.Type != "application/epub+zip" {
					continue
				}
				href := sameOrigin(uri, l.Href)
				if href == "" {
					continue
				}
				score := 1
				if !strings.Contains(strings.ToLower(l.Title), "no images") {
					score++
				}
				if strings.Contains(l.Title, "EPUB3") {
					score++
				}
				if score <= quality {
					continue
				}
				title := first(item.Title, summary.Title)
				if title == "" {
					continue
				}
				author := strings.TrimSpace(string(summary.Content))
				if author == "" {
					author = strings.Join(item.Authors, ", ")
				}
				language := first(langNames[code(item.Language)], item.Language)
				best = shape(M{"id": "pg:" + id, "title": title, "author": author, "cover": cover, "formats": []string{"book"}, "language": language, "provider": definitionsByID["gutenberg"]["name"], "release": M{"format": "book", "ext": "epub", "language": language, "source": "web", "url": href, "name": "Gutenberg · EPUB · " + language + " · " + title}})
				quality = score
			}
		}
		if best != nil {
			books = append(books, best)
		}
	}
	if len(titles.Entries) > 0 && good == 0 {
		return nil, bad("Fiches Gutenberg indisponibles.")
	}
	return books, nil
}
