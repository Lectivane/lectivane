package core

import (
	"context"
	"slices"
	"strings"
)

// Only accept a numbered edition, not a series overview or an identically
// numbered issue from another series. Edition numbering is confirmed by hand.
func referenceMatchesVolume(s *shelfSeries, pos, f string, b M) bool {
	if volumeNumber(str(b, "seriesNumber")) != pos || !slices.Contains(stringsOf(b["formats"]), f) || yes(b["provisional"]) || yes(b["mangaSeries"]) {
		return false
	}
	if !s.named(str(b, "seriesName")) {
		return creditedSeries(s, b)
	}
	a, z := s.author, str(b, "author")
	return among(a, "", "Auteur inconnu") || among(z, "", "Auteur inconnu") || packAuthor(a, z) || compatibleWriters(a, z)
}

// An imported file may look like "Writer A, Writer B - Series". Only
// compare that suffix when a full credit independently matches the edition.
func splitSeriesCredits(s *shelfSeries) (string, []string) {
	if s.separate || analysisFeatures(M{"author": s.author}, "book").author != "" {
		return s.name, nil
	}
	credits, name, ok := strings.Cut(strings.NewReplacer(" — ", " - ", " – ", " - ").Replace(s.name), " - ")
	if !ok || canonical(name) == "" {
		return s.name, nil
	}
	var authors []string
	for credit := range strings.SplitSeq(credits, ",") {
		if len(strings.Fields(credit)) >= 2 {
			authors = append(authors, strings.TrimSpace(credit))
		}
	}
	if len(authors) == 0 {
		return s.name, nil
	}
	return strings.TrimSpace(name), authors
}

func creditedSeries(s *shelfSeries, b M) bool {
	name, authors := splitSeriesCredits(s)
	if len(authors) == 0 || canonical(name) != canonical(str(b, "seriesName")) {
		return false
	}
	for _, credit := range authors {
		for writer := range strings.SplitSeq(str(b, "author"), ",") {
			if authorSignature(credit) == authorSignature(writer) {
				return true
			}
		}
	}
	return false
}

func (a *App) cachedSeriesChoices(ctx context.Context, s *shelfSeries, pos, f string) ([]M, error) {
	rows, err := a.query(ctx, "SELECT b.data"+cachedMetadata+` AND json_extract(b.data,'$.seriesNumber') IS NOT NULL ORDER BY b.rowid DESC`)
	if err != nil {
		return nil, err
	}
	found := []M{}
	for _, row := range rows {
		b := decode(row["data"])
		if !referenceMatchesVolume(s, pos, f, b) || !creditedSeries(s, b) {
			continue
		}
		prefix, _, _ := strings.Cut(str(b, "id"), ":")
		if key := synopsisIDs[prefix]; key == "" || !a.on(key) {
			continue
		}
		if s.lang != "" && s.lang != "any" && str(b, "language") != "" && inLanguage(b, s.lang) == nil {
			continue
		}
		found = append(found, visible(b))
		if len(found) >= 20 {
			break
		}
	}
	return found, nil
}

func referenceQueries(s *shelfSeries, pos, q string) []string {
	if q != "" {
		return []string{q}
	}
	n := pos
	if len(n) == 1 {
		n = "0" + n
	}
	name, credits := splitSeriesCredits(s)
	author, writer := "", s.author
	if len(credits) > 0 {
		writer = credits[0]
	}
	if writer != "" && writer != "Auteur inconnu" {
		person, _, _ := strings.Cut(writer, ",")
		if words := strings.Fields(person); len(words) > 0 {
			author = words[len(words)-1]
		}
	}
	return []string{name + " Tome " + pos, strings.TrimSpace(name + " " + n + " " + author)}
}

// An explicit lookup bypasses the cached Hardcover series result. It never
// links a title, launches a transfer or changes a pending approval.
func (a *App) seriesReferences(ctx context.Context, u user, b M) (any, error) {
	id, pos, f := str(b, "id"), volumeNumber(str(b, "number")), str(b, "format")
	if len(id) != 64 || pos == "" || !among(f, "book", "audio") {
		return nil, invalid
	}
	shelves, e := a.seriesSnapshot(ctx, u.ID, id)
	if e != nil {
		return nil, e
	}
	s := shelves[id]
	if s == nil || !s.includes(pos) {
		return nil, missing
	}
	// Review the original cached records without saving their public projection
	// over a local book. An explicit provider or query still forces a lookup.
	var cached []M
	if _, credits := splitSeriesCredits(s); len(credits) > 0 && str(b, "q") == "" && str(b, "provider") == "" {
		found, err := a.cachedSeriesChoices(ctx, s, pos, f)
		if err != nil {
			return nil, err
		}
		if len(found) > 0 && !yes(b["refresh"]) {
			return M{"books": found, "errors": []string{}, "cached": true}, nil
		}
		if len(found) > 0 {
			cached = found
		}
	}
	matches, problems, e := a.referenceCandidates(ctx, u, b, s, pos, f, nil)
	if e != nil {
		return nil, e
	}
	if len(matches) > 0 {
		if e = a.saveBooks(ctx, matches); e != nil {
			return nil, e
		}
	}
	for i, match := range matches {
		matches[i] = visible(match)
	}
	if len(matches) == 0 && len(cached) > 0 {
		return M{"books": cached, "errors": problems, "cached": true}, nil
	}
	return M{"books": matches, "errors": problems}, nil
}

// Searching for a correction is read-only. In particular a returned provider
// ID may also be the ID of an existing local download.
func (a *App) referenceCandidates(ctx context.Context, u user, b M, s *shelfSeries, pos, f string, original M) ([]M, []string, error) {
	lang := a.language(u.ID)
	if lang == "any" {
		lang = first(s.lang, "any")
	}
	filter := str(b, "provider")
	terms := referenceQueries(s, pos, limit(b["q"], 140))
	if pos == "" && str(b, "q") == "" {
		terms = []string{strings.TrimSpace(s.name + " " + s.author), s.name}
	}
	jobs := map[string]func() ([]M, error){}
	for _, key := range searchIDs {
		if key == "comicvine" && (f != "book" || filter == "" && genreKind(s.comicGenre()) != "bd") {
			continue
		}
		if filter != "" && key != filter || f == "audio" && among(key, "bnf", "gutenberg", "mangadex", "anilist", "jikan") || f == "book" && key == "librivox" {
			continue
		}
		if among(key, "mangadex", "anilist", "jikan") && (genreKind(s.comicGenre()) != "manga" || key != "mangadex" && lang != "any") {
			continue
		}
		c := a.config(key)
		if !enabled(c, key) {
			continue
		}
		jobs[key] = func() ([]M, error) {
			var matches []M
			for _, term := range terms {
				var books []M
				var err error
				if key == "comicvine" && pos != "" && str(b, "q") == "" {
					name, _ := splitSeriesCredits(s)
					books, err = a.comicVineVolume(ctx, c, name, pos)
				} else if key == "applebooks" {
					books, err = a.appleSearch(ctx, term, lang, f)
				} else {
					books, err = a.metadataResults(ctx, key, c, term, lang, true)
				}
				if err != nil {
					return nil, err
				}
				for _, book := range books {
					if original == nil && referenceMatchesVolume(s, pos, f, book) ||
						original != nil && matchesEdition(s, pos, f, original, book, isbn(str(b, "q"))) {
						matches = append(matches, book)
					}
				}
				if len(matches) > 0 || key == "comicvine" {
					break
				}
			}
			return matches, nil
		}
	}
	if len(jobs) == 0 {
		return nil, nil, bad("Aucune source active compatible avec ce format et cette langue.")
	}
	matches, problems := a.collect(ctx, jobs)
	slices.SortFunc(matches, func(x, y M) int {
		return strings.Compare(str(x, "provider")+str(x, "id"), str(y, "provider")+str(y, "id"))
	})
	results := []M{}
	seen := map[string]bool{}
	for _, book := range matches {
		if key := str(book, "id"); key != "" && !seen[key] {
			seen[key] = true
			results = append(results, book)
		}
	}
	return results, problems, nil
}
