package core

import (
	"regexp"
	"strings"
)

var (
	mangaTitle      = regexp.MustCompile(`^(.+) tome ([1-9][0-9]{0,2})$`)
	mangaChapter    = regexp.MustCompile(`\b(?:chapters?|chapitres?|chaps?|chs?|scans?|episodes?) (?:n |no )?[0-9]{1,5}\b`)
	mangaDerivative = regexp.MustCompile(`\b(?:art ?books?|light novels?|one shot|special|anthologie|guide officiel|spin off)\b`)
	mangaSet        = regexp.MustCompile(`\b(?:volumes|vols|tomes|coffret|bundle|omnibus|integrale|box set|collection complete|pack)\b|\bv?[0-9]{1,3} (?:(?:au|a|et|to) )?(?:tome |v ?)?[0-9]{1,3}\b`)
	mangaNumber     = regexp.MustCompile(`^(?:(tome|vol|volume|t) (?:n|no|numero) |v ?)?([0-9]{1,4})\b`)
)

// Never drop a subtitle or turn a free search into a numbered request.
func mangaTarget(b M, format string) (string, string) {
	if format != "book" || torrentProfile(b, nil, format) != "manga" {
		return "", ""
	}
	title, _, _ := identifiedTitle(b, format)
	m := mangaTitle.FindStringSubmatch(releaseKey(title))
	if m == nil || partMarker.MatchString(m[1]) || len(titleWords(m[1])) == 0 {
		return "", ""
	}
	ed := obj(b["bookEdition"])
	name := first(str(ed, "seriesName"), str(b, "seriesName"))
	n := first(str(ed, "seriesNumber"), str(b, "seriesNumber"))
	if name != "" && canonical(name) != m[1] || n != "" && volumeNumber(n) != m[2] {
		return "", ""
	}
	return m[1], m[2]
}

// Restrict these markers to a requested manga volume. They can be part
// of the actual title of an explicitly requested special or chapter.
func mangaConflict(label, stem string) string {
	extra := withoutPhrase(label, stem)
	switch {
	case mangaChapter.MatchString(extra):
		return "chapter"
	case mangaSet.MatchString(extra):
		return "pack"
	case mangaDerivative.MatchString(extra):
		return "derivative"
	}
	return ""
}

// Handle V02, 002 and "tome n° 2" before generic edition noise (v2)
// can erase a mismatching number. Only the last spelling is unambiguous.
// The bool indicates that a number was present, including a rejected one.
func mangaCandidate(b, r M, lang string) (candidate, bool) {
	if r["source"] != "torrent" {
		return candidate{}, false
	}
	stem, want := mangaTarget(b, "book")
	if stem == "" {
		return candidate{}, false
	}
	label := releaseKey(releaseLabel(r))
	before, tail, ok := strings.Cut(" "+label+" ", " "+stem+" ")
	if !ok {
		return candidate{}, false
	}
	m := mangaNumber.FindStringSubmatch(tail)
	if m == nil || len(m[2]) > 3 {
		return candidate{}, false
	}
	if volumeNumber(m[2]) != want || m[1] == "" && m[0] == m[2] && !strings.HasPrefix(m[2], "0") {
		return candidate{}, true
	}
	title, author, id := identifiedTitle(b, "book")
	rest := strings.TrimPrefix(tail, m[0])
	if _, ok := withoutAuthor(before+" "+rest, author); !ok {
		return candidate{}, true
	}
	if _, conflict := isbnSignals(label, id); conflict {
		return candidate{}, true
	}
	label = strings.TrimSpace(before + " " + title + rest)
	label = publicationSuffix.ReplaceAllString(label, "$1$2")
	c, valid := assessText(b, combine(r, M{"title": label}), "book", "", lang)
	explicit := holdingLanguage(b, "book")
	if !valid || str(c.row, "language") == "" || explicit != "" && str(c.row, "language") != explicit || !compatible("book", str(c.row, "ext")) {
		return candidate{}, true
	}
	c.strict = false
	c.row["review"] = true
	c.row["detectedVolume"] = want
	c.row["volumeConfirmed"] = m[1] != ""
	c.score = 90 + quality[str(c.row, "ext")]
	if m[1] == "" {
		c.score -= 20
		c.row["ambiguousVolume"] = true
		c.row["match"] = "Tome à vérifier"
	}
	return c, true
}

// Use one of the existing three manual searches for the compact spelling.
// Keep automation, reader refinements and the catalogue reference intact.
func manualSearchTerms(b M, q, format string) []string {
	terms := searchTerms(b, q, format)
	title, _, _ := identifiedTitle(b, format)
	if title == "" || canonical(q) != title && canonical(q) != canonical(str(b, "title")) {
		return terms
	}
	short, _ := repeatedTitle(first(str(obj(b[format+"Edition"]), "title"), str(b, "title")))
	if stem, n := mangaTarget(b, format); stem != "" {
		if len(n) == 1 {
			n = "0" + n
		}
		short = stem + " T" + n
	}
	if len([]rune(short)) < 3 || len([]rune(short)) > 160 || canonical(short) == canonical(terms[0]) {
		return terms
	}
	result := []string{terms[0], short}
	for _, term := range terms[1:] {
		if canonical(term) != canonical(short) {
			result = append(result, term)
			break
		}
	}
	return result
}
