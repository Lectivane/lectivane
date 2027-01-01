package core

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A fallback changes what is sent to the indexers, never the reference
// used to validate an automatic download.
var partMarker = regexp.MustCompile(`\b(?:integrale|tomes?|vol(?:ume)?|acte|partie|livre|t)\s*0*(\d{1,3})\b`)
var setMarker = regexp.MustCompile(`\b(?:pack|coffret|bundle|omnibus|anthologie|[0-9]+ (?:e ?books|tomes|livres|volumes)|t\d+ (?:a )?t\d+)\b`)
var integralMarker = regexp.MustCompile(`\bintegrales?\b`)

// "Intégrale" is a legitimate edition when explicitly requested. Otherwise
// do not equate an entire collection with one volume, even in distant results.
func releasePack(title, label string) bool {
	return setMarker.MatchString(withoutPhrase(label, title)) || integralMarker.MatchString(label) && !integralMarker.MatchString(canonical(title))
}

var nonBook = regexp.MustCompile(`\b(?:resume|preview|sample|chapitre|extrait|magazine|mkv|avi|mp4|iso|application|logiciel|torrent exe)\b`)
var releaseTags = regexp.MustCompile(`\b(?:notag|team|release|repack|proper|web|scene|scan|ocr|original|drm|v\d+|epub[23]|eac|aac|mp3|khz|[0-9]+k)\b`)

func titleWords(s string) []string {
	var result []string
	for word := range strings.FieldsSeq(partMarker.ReplaceAllString(canonical(s), " ")) {
		if len([]rune(word)) >= 3 && !among(word, "les", "des", "aux", "une", "and", "the", "pour", "dans", "sur", "saga", "cycle", "serie", "integrale", "tome", "volume", "livre", "acte", "partie") {
			result = append(result, word)
		}
	}
	return result
}

func searchTerms(b M, q, format string) []string {
	clean := strings.NewReplacer("’", "'", "‘", "'", "ʼ", "'").Replace(strings.TrimSpace(q))
	terms := []string{clean}
	if canonical(q) == canonical(str(b, "title")) {
		clean = releaseTitle(clean)
		terms[0] = clean
	}
	title, author, _ := identifiedTitle(b, format)
	if title == "" {
		return terms
	}
	add := func(term string) {
		term = limit(term, 160)
		if len(terms) >= 3 || len([]rune(term)) < 3 {
			return
		}
		for _, prev := range terms {
			if strings.EqualFold(term, prev) {
				return
			}
		}
		terms = append(terms, term)
	}
	// Refinements are the reader's own terms. Don't silently revert to the
	// original title or run a broad author search after a custom query.
	if canonical(q) != title && canonical(q) != canonical(str(b, "title")) {
		add(strings.ReplaceAll(clean, "'", ""))
		return terms
	}
	title = releaseKey(title)
	if p := partMarker.FindStringIndex(title); p != nil {
		core := strings.TrimSpace(title[:p[0]])
		raw := clean
		if i := strings.IndexAny(clean, ",:("); i >= 0 {
			raw = strings.TrimSpace(clean[:i])
		}
		if canonical(raw) == core {
			add(raw)
		} else if len(titleWords(core)) > 0 {
			add(core)
		}
	}
	if strings.Contains(clean, "'") && len(terms) == 1 {
		add(strings.ReplaceAll(clean, "'", ""))
	}
	if len(terms) == 1 {
		words := titleWords(title)
		if len(words) > 1 && (len(words) > 3 || partMarker.MatchString(title)) {
			add(strings.Join(words[max(0, len(words)-3):], " "))
		}
	}
	if _, ok := withoutAuthor(author, author); ok && len(strings.Fields(author)) >= 2 {
		// Titles like "Le Cercle" can fill a whole page with homonyms.
		// Try the author with the title before the broader author fallback.
		if len(titleWords(title)) <= 1 {
			add(clean + " " + str(b, "author"))
		}
		add(str(b, "author"))
	}
	return terms
}

func (a *App) searchIndexers(ctx context.Context, c, b M, q, format, lang string, rules M, terms []string) ([]M, error) {
	ctx, cancel := context.WithTimeout(ctx, 24*time.Second)
	defer cancel()
	var results []M
	seen := map[string]bool{}
	for i, term := range terms {
		rows, e := a.indexers(ctx, c, term, format)
		if e != nil {
			if i == 0 || len(results) == 0 {
				return nil, e
			}
			break
		}
		exact := false
		for _, r := range rows {
			if rules[str(r, "source")] == "deny" {
				continue
			}
			key := str(r, "url")
			if seen[key] {
				continue
			}
			seen[key] = true
			results = append(results, r)
			if candidate, ok := assess(b, r, format, q, lang); ok && candidate.strict && (lang == "any" || candidate.row["language"] == lang) {
				exact = true
			}
		}
		if exact || ctx.Err() != nil {
			break
		}
	}
	return results, nil
}

func showDistant(u user, rules, config M) bool {
	if u.Admin == 1 {
		return true
	}
	switch str(rules, "distantResults") {
	case "allow", "confirm":
		return true
	case "", "inherit":
		return yes(config["distantResults"])
	default:
		return false
	}
}

// A format is not a genre. CBZ/CBR and Books/Comics tell us this is an
// illustrated edition, but cannot distinguish a manga from a BD.
func illustratedRelease(r M) bool {
	label := canonical(first(str(r, "title"), str(r, "filename"), str(r, "name")))
	if comicFormat.MatchString(label) || among(strings.ToLower(str(r, "ext")), "cbz", "cbr") {
		return true
	}
	cats := stringsOf(r["categories"])
	return (slices.Contains(cats, "7030") && !slices.Contains(cats, "7020")) ||
		genreKind(str(r, "categoryHint")) != "" || genreKind(label) != ""
}

func illustratedBook(book M) bool {
	return mediaProfile(book, "book") != "book" || among(str(book, "archiveFormat"), "cbz", "cbr") ||
		among(fileKind(obj(book["release"]), ""), "cbz", "cbr")
}

// Only an existing request can supply an explicit category for a linked
// work. Do not change the stored metadata or the access checks.
func searchReference(book, request M) M {
	if among(requestKind(request), "manga", "bd", "review") {
		return combine(book, M{"illustratedRequest": true, "illustratedKind": requestKind(request)})
	}
	return book
}

func excludesComic(book, row M, format string) bool {
	if str(book, "title") == "" || format != "audio" && (yes(book["illustratedRequest"]) || illustratedBook(book)) {
		return false
	}
	if !illustratedRelease(row) {
		return false
	}
	// A repeated title such as "Le guide du manga" is not a comics tag.
	if genreKind(str(book, "title")) != "" && titleKind(str(book, "title")) == "" {
		label := first(str(row, "title"), str(row, "filename"), str(row, "name"))
		return illustratedRelease(combine(row, M{"title": withoutPhrase(canonical(label), canonical(str(book, "title"))), "filename": "", "name": ""}))
	}
	return true
}

// Keep this opt-in path out of assess and autoSelect. We only relax the
// bibliographic comparison. Source, language and type checks follow as usual.
func manualTextCandidate(book, r M, format, q, lang string, allowDistant bool) (candidate, string) {
	info, reason := manualMatch(book, r, format, q, lang)
	if reason != "edition" || !allowDistant || r["provider"] != "prowlarr" || str(book, "title") == "" {
		return info, reason
	}
	label := releaseLabel(r)
	title, _, _ := identifiedTitle(book, format)
	if nonBook.MatchString(withoutPhrase(label, title)) || suspicious.MatchString(label) || releasePack(title, label) {
		return info, reason
	}
	base, ok := assessText(M{}, r, format, "", lang)
	if !ok || !compatible(format, str(base.row, "ext")) {
		return candidate{}, "format"
	}
	base.row["match"] = "Correspondance éloignée"
	base.row["review"] = true
	base.row["distant"] = true
	base.strict = false
	base.score = 0
	return base, ""
}

// Relax only the manual list. A related result is always labelled and
// cannot become the automatic choice. Reject explicit conflicts and packs.
func manualMatch(book, r M, format, q, lang string) (candidate, string) {
	if excludesComic(book, r, format) {
		return candidate{}, "comic"
	}
	if r["provider"] != "prowlarr" || str(book, "title") == "" {
		if info, ok := assessText(book, r, format, q, lang); ok {
			return info, ""
		}
		return candidate{}, "edition"
	}
	title, author, identifier := identifiedTitle(book, format)
	label := releaseLabel(r)
	extra := withoutPhrase(label, title)
	if releasePack(title, label) {
		return candidate{}, "pack"
	}
	if nonBook.MatchString(extra) || suspicious.MatchString(label) {
		return candidate{}, "edition"
	}
	if format == "book" {
		if c, numbered := mangaCandidate(book, r, lang); numbered {
			if c.row == nil {
				return candidate{}, "edition"
			}
			return c, ""
		}
	}
	if info, ok := assessText(book, r, format, q, lang); ok {
		return info, ""
	}
	// Reuse the media, category and language parser without the exact title check.
	base, ok := assessText(M{}, r, format, "", lang)
	if !ok {
		return candidate{}, "format"
	}
	if label == "" || str(base.row, "ext") == "" {
		return candidate{}, "edition"
	}
	if id := isbnInLabel.FindString(label); identifier != "" && id != "" && !matchesISBN(label, identifier) {
		return candidate{}, "edition"
	}
	if info, matched := structuredTorrent(book, r, format, lang); matched {
		return info, ""
	}
	title, label = releaseKey(title), releaseKey(label)
	wanted, got := partMarker.FindStringSubmatch(title), partMarker.FindAllStringSubmatch(label, -1)
	if len(got) > 1 || len(got) == 1 && (len(wanted) == 0 || wanted[1] != got[0][1]) {
		return candidate{}, "edition"
	}
	remaining, by := withoutAuthor(label, author)
	if !by && str(r, "author") != "" {
		return candidate{}, "edition"
	}
	remaining = partMarker.ReplaceAllString(remaining, " ")
	remaining = canonical(releaseTags.ReplaceAllString(remainingText(remaining, book, format), " "))
	if sequence.MatchString(remaining) {
		return candidate{}, "edition"
	}
	raw := first(str(obj(book[format+"Edition"]), "title"), str(book, "title"))
	stem := canonical(partMarker.ReplaceAllString(title, " "))
	joined := canonical(partMarker.ReplaceAllString(canonical(strings.NewReplacer("’", "", "'", "").Replace(raw)), " "))
	// Remove language flags only after identifying title words. A French title
	// can itself contain « en » and « de ».
	keys := titleWords(stem)
	complete := hasWords(remaining, stem) || hasWords(remaining, joined)
	found := 0
	for _, word := range keys {
		if hasWords(remaining, word) {
			found++
		}
	}
	authorAndTitle := by && found >= 2 && (found == len(keys) || len(wanted) > 0 && found*3 >= len(keys)*2)
	if !complete && !authorAndTitle {
		return candidate{}, "edition"
	}
	if !by && (!complete || len(keys) < 2) {
		return candidate{}, "edition"
	}
	rest := withoutPhrase(remaining, stem)
	if hasWords(remaining, joined) {
		rest = withoutPhrase(remaining, joined)
	}
	if !complete {
		for _, word := range keys {
			rest = withoutPhrase(rest, word)
		}
	}
	leftovers := 0
	languages := map[string]bool{}
	if k := code(r["language"]); k != "" {
		languages[k] = true
	}
	for word := range strings.FieldsSeq(rest) {
		if k := code(word); k != "" && word != "de" {
			languages[k] = true
			continue
		}
		if !among(word, "le", "la", "les", "de", "du", "des", "et", "l", "un", "une", "saga", "cycle", "serie") {
			leftovers++
		}
	}
	if leftovers > 0 && (!by || len(keys) < 2 || leftovers > 3) {
		return candidate{}, "edition"
	}
	base.row["language"] = ""
	if len(languages) == 1 {
		for k := range languages {
			base.row["language"] = k
		}
	}
	base.row["match"] = "Édition à vérifier"
	if !by {
		base.row["match"] = "Auteur à vérifier"
	} else if len(wanted) > 0 {
		base.row["match"] = "Tome à vérifier"
	}
	base.row["review"] = true
	base.strict = false
	base.score = 15 + min(found, 10)
	return base, ""
}
