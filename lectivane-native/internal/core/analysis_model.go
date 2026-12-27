package core

import (
	"math"
	"sort"
	"strings"
)

// The local learner never receives a file, an account or a server connection.
// Training examples are labelled works, not individual copies of the same book.
type analysisBook struct {
	data                                                     M
	format, title, author, series, volume, genre, code, kind string
}

func analysisFeatures(b M, format string) analysisBook {
	a := str(b, "author")
	// Common OPDS placeholders include "Inconnu(e)" and "Auteur inconnu(e)".
	// Those labels must never become an author shared by unrelated works.
	authorKey := strings.ReplaceAll(canonical(a), " ", "")
	if among(authorKey, "unknown", "unknownauthor", "authorunknown", "auteurinconnu", "auteurinconnue", "anonyme", "anonymous", "inconnu", "inconnue", "collectif", "sansauteur", "na") {
		a = ""
	}
	code := isbn(str(b, "isbn"))
	if !validISBN(code) {
		code = ""
	}
	genre := strings.TrimSpace(str(b, "genre"))
	if among(canonical(genre), "non classe", "inconnu", "unknown", "divers", "autre", "autres", "sans genre") {
		genre = ""
	}
	kind := genreKind(genre)
	if shelf := str(b, "archiveShelf"); kind == "" && among(shelf, "bd", "manga") {
		kind = shelf
	}
	return analysisBook{data: b, format: format, title: canonical(str(b, "title")), author: authorSignature(a),
		series: canonical(str(b, "seriesName")), volume: volumeNumber(str(b, "seriesNumber")), genre: genre, code: code, kind: kind}
}

type localSuggestion struct {
	changes    M
	confidence int
	evidence   M
}
type genreExample struct {
	book  analysisBook
	words map[string]bool
}
type genreModel map[string]map[string]*genreExample

// Use author and medium as hard boundaries. Inside that neighbourhood the
// series, title and blurb determine the weights in a nearest-neighbour vote.
func (b analysisBook) neighbourhood() string { return b.format + "|" + b.kind + "|" + b.author }
func (b analysisBook) identity() string      { return b.title + "|" + b.volume }
func (b analysisBook) words() map[string]bool {
	out := map[string]bool{}
	for w := range strings.FieldsSeq(b.title + " " + canonical(limit(str(b.data, "description"), 1200))) {
		if len(w) >= 5 {
			out[w] = true
		}
	}
	return out
}
func (model genreModel) learn(b analysisBook) {
	if b.author == "" || b.title == "" || b.genre == "" || len(b.genre) > 100 {
		return
	}
	k, id := b.neighbourhood(), b.identity()
	if model[k] == nil {
		model[k] = map[string]*genreExample{}
	}
	if prev, seen := model[k][id]; seen {
		if prev != nil && (canonical(prev.book.genre) != canonical(b.genre) || prev.book.series != b.series) {
			model[k][id] = nil
		}
		return
	}
	model[k][id] = &genreExample{b, b.words()}
}
func (model genreModel) infer(b analysisBook) localSuggestion {
	group := model[b.neighbourhood()]
	if b.genre != "" || b.title == "" || b.author == "" || len(group) < 2 {
		return localSuggestion{}
	}
	type neighbour struct {
		label, id string
		weight    float64
	}
	var near []neighbour
	words := b.words()
	for id, n := range group {
		if n == nil || b.identity() == id || b.title == n.book.title && (b.volume == "" || n.book.volume == "") {
			continue
		}
		if b.series != "" && (b.series != n.book.series || b.volume != "" && b.volume == n.book.volume) {
			continue
		}
		common := 0
		for w := range words {
			if n.words[w] {
				common++
			}
		}
		similarity := float64(common) / math.Sqrt(float64(max(1, len(words)*len(n.words))))
		near = append(near, neighbour{n.book.genre, id, 1 + 2*similarity})
	}
	if len(near) < 2 || (b.series == "" && len(near) < 5) {
		return localSuggestion{}
	}
	sort.Slice(near, func(i, j int) bool {
		if near[i].weight == near[j].weight {
			return near[i].id < near[j].id
		}
		return near[i].weight > near[j].weight
	})
	// Expand ties at the cut-off to avoid an arbitrary vote by alphabetical order.
	k := min(7, len(near))
	for k < len(near) && near[k].weight == near[k-1].weight {
		k++
	}
	weights, counts := map[string]float64{}, map[string]int{}
	var total, best float64
	label := ""
	for _, vote := range near[:k] {
		g := canonical(vote.label)
		weights[g] += vote.weight
		counts[g]++
		total += vote.weight
		if weights[g] > best {
			label, best = vote.label, weights[g]
		}
	}
	agreement := best / total
	supporting := counts[canonical(label)]
	if agreement < 0.8 || supporting*5 < 4*k {
		return localSuggestion{}
	}
	// This is an evidence score, not a calibrated probability. Never give
	// author-only predictions the same tier as a series or verified edition.
	signal, score := "series", int(math.Round(agreement*float64(82+min(12, supporting*2))))
	if b.series == "" {
		if agreement < 0.9 || supporting < 5 {
			return localSuggestion{}
		}
		signal, score = "author", int(math.Round(agreement*float64(62+min(13, supporting))))
	}
	return localSuggestion{M{"genre": label}, score, M{"signal": signal, "support": supporting, "neighbours": k}}
}

// Match only compatible records from sources already cached in Lectivane.
// A title match alone cannot supply an author's identity or an edition.
func editionSuggestion(b analysisBook, candidates []analysisBook) localSuggestion {
	if b.title == "" {
		return localSuggestion{}
	}
	var best localSuggestion
	ambiguous := false
	for _, c := range candidates {
		if b.format != c.format || b.title != c.title || c.author == "" || str(b.data, "id") == str(c.data, "id") {
			continue
		}
		if b.author != "" && b.author != c.author || b.volume != "" && c.volume != "" && b.volume != c.volume ||
			b.series != "" && c.series != "" && b.series != c.series || b.kind != "" && c.kind != "" && b.kind != c.kind {
			continue
		}
		if b.code != "" && c.code != "" && b.code != c.code {
			continue
		}
		exact := b.code != "" && b.code == c.code
		if !exact && (b.author == "" || b.volume != c.volume || len(b.title) < 5) {
			continue
		}
		if x, y := str(b.data, "language"), str(c.data, "language"); x != "" && y != "" && canonical(x) != canonical(y) {
			continue
		}
		edits := M{}
		score, signal := 85, "work"
		if b.genre == "" && c.genre != "" && len(c.genre) <= 100 {
			edits["genre"] = c.genre
		}
		if exact {
			score, signal = 98, "isbn"
			if b.format == "book" && b.genre == "" && b.kind == "" && c.kind != "" && genreKind(c.genre) == c.kind &&
				!among(str(b.data, "archiveShelf"), "book", "bd", "manga") && genreKind(str(b.data, "title")) == "" {
				edits["category"] = c.kind
			}
			if b.author == "" {
				edits["author"] = str(c.data, "author")
				score = 94
			}
			if year := number(c.data["year"]); str(b.data, "year") == "" && year >= 1000 && year <= 2200 {
				edits["year"] = text(year)
			}
			if cover := mcpCachedCover(c.data); cover != "" && str(b.data, "cover") == "" && str(b.data, "opdsCover") == "" {
				edits["cover"] = cover
			}
		}
		if len(edits) == 0 {
			continue
		}
		if score > best.confidence {
			best = localSuggestion{edits, score, M{"signal": signal, "source": limit(str(c.data, "provider"), 80)}}
			ambiguous = false
		} else if score == best.confidence && encoded(edits) != encoded(best.changes) {
			ambiguous = true
		}
	}
	if ambiguous {
		return localSuggestion{}
	}
	return best
}
