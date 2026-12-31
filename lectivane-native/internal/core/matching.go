package core

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	authorDates    = regexp.MustCompile(`\s+\d{4}(?: \d{4})?$`)
	editionNumbers = regexp.MustCompile(`\b(?:1[5-9]\d\d|20\d\d|notag|unabridged|azw|ebook|ebooks|broche|reli[eé]|audiobook|numerique|edition|integral|illustre|livre|audio|lu par|fichier|sans drm|no drm|drm free|version|isbn|kbps|khz|kbits|[0-9]{2,3}k)\b`)
	isbnInLabel    = regexp.MustCompile(`\b(?:97[89] ?)?[0-9](?: ?[0-9]){8} ?[0-9x]\b`)
	notAnEdition   = regexp.MustCompile(`\b(preview|sample|resume|collection|bundle|pack|omnibus|extrait|chapitre|integrale)\b`)
)

// Remove a contiguous phrase only. "Dune" must not match "Dunes".
func withoutPhrase(label, phrase string) string {
	if phrase == "" {
		return label
	}
	return strings.Join(strings.Fields(strings.Replace(" "+label+" ", " "+phrase+" ", " ", 1)), " ")
}

func knownByline(author string) bool {
	return author != "" && !among(author, "auteur inconnu", "inconnu", "unknown", "unknown author", "anonyme")
}

// A surname or a shared first name alone cannot identify an author. Accept a
// complete byline, including inverted names and multi-word family names.
func withoutAuthor(label, author string) (string, bool) {
	parts := strings.Fields(authorDates.ReplaceAllString(author, ""))
	if len(parts) == 0 || len(parts) > 30 || !knownByline(author) {
		return label, false
	}
	for i := range parts {
		byline := strings.TrimSpace(strings.Join(parts[i:], " ") + " " + strings.Join(parts[:i], " "))
		if hasWords(label, byline) {
			return withoutPhrase(label, byline), true
		}
	}
	return label, false
}

func matchesISBN(label, expected string) bool {
	expected = isbn(expected)
	if expected == "" {
		return false
	}
	for _, raw := range isbnInLabel.FindAllString(label, -1) {
		if isbn(raw) == expected {
			return true
		}
	}
	return false
}

// Only rewrite explicit volume designators. An act, omnibus, bare number or
// a word such as "mix" is not interchangeable with a numbered volume.
var releaseVolume = regexp.MustCompile(`\b(?:tome|vol(?:ume)?|t) *(?:0*[0-9]{1,3}|(?:viii|vii|iii|xii|ii|iv|vi|ix|xi|i|v|x))\b`)
var romanVolumes = map[string]int{"i": 1, "ii": 2, "iii": 3, "iv": 4, "v": 5, "vi": 6, "vii": 7, "viii": 8, "ix": 9, "x": 10, "xi": 11, "xii": 12}

func releaseKey(s string) string {
	return releaseVolume.ReplaceAllStringFunc(s, func(token string) string {
		for _, prefix := range []string{"volume", "vol", "tome", "t"} {
			if suffix, ok := strings.CutPrefix(token, prefix); ok {
				raw := strings.TrimSpace(suffix)
				if n := romanVolumes[raw]; n > 0 {
					if token == prefix+raw {
						return token
					} // "ti" is not "tome I".
					return "tome " + strconv.Itoa(n)
				}
				if n := volumeNumber(raw); n != "" {
					return "tome " + n
				}
				break
			}
		}
		return token
	})
}

// Reject invalid check digits, including before converting ISBN-10 to 13.
func releaseISBN(raw string) string {
	value := isbnClean.Replace(strings.ToUpper(strings.TrimSpace(raw)))
	if len(value) == 10 {
		n := 0
		for i, r := range value {
			if i == 9 && r == 'X' {
				n += 10
			} else if r >= '0' && r <= '9' {
				n += (10 - i) * int(r-'0')
			} else {
				return ""
			}
		}
		if n%11 != 0 {
			return ""
		}
	}
	if id := isbn(value); validISBN(id) {
		return id
	}
	return ""
}

func isbnSignals(label, expected string) (equal, different bool) {
	want := releaseISBN(expected)
	for _, s := range isbnInLabel.FindAllString(label, -1) {
		if value := releaseISBN(s); value != "" && want != "" {
			if value == want {
				equal = true
			} else {
				different = true
			}
		}
	}
	return
}

func comparison(book, row M, format string, match M) string {
	return (offerView{}).comparison(book, row, format, match)
}

func (v offerView) comparison(book, row M, format string, match M) string {
	tr := func(key string) string { return interfaceText(v.lang, key) }
	value := func(key, n string) string { return strings.ReplaceAll(tr(key), "{n}", n) }
	title, author, id := identifiedTitle(book, format)
	if title == "" {
		return ""
	}
	label := releaseKey(canonical(first(str(row, "title"), str(row, "name"), str(row, "filename"))))
	title = releaseKey(titleInLabel(label, title, book, format))
	signals := []string{}
	// Only structuredTorrent sets detectedVolume, after checking the whole
	// title even if a series number interrupts it in the original label.
	if hasWords(label, title) || str(match, "detectedVolume") != "" {
		signals = append(signals, tr("Titre retrouvé"))
	} else {
		signals = append(signals, tr("Titre différent ou incomplet"))
	}
	if _, ok := withoutAuthor(withoutPhrase(label, title)+" "+canonical(str(row, "author")), author); ok {
		signals = append(signals, tr("auteur retrouvé"))
	} else {
		signals = append(signals, tr("auteur non confirmé"))
	}
	want, got := partMarker.FindString(title), partMarker.FindAllString(label, -1)
	if n := str(match, "detectedVolume"); n != "" {
		if yes(match["volumeConfirmed"]) {
			signals = append(signals, value("tome {n} confirmé", n))
		} else {
			signals = append(signals, value("tome {n} à vérifier", n))
		}
	} else if len(got) > 1 {
		signals = append(signals, tr("plusieurs tomes indiqués"))
	} else if len(got) > 0 && got[0] != want {
		signals = append(signals, value("numéro à vérifier ({n})", partMarker.FindStringSubmatch(got[0])[1]))
	} else if want != "" && len(got) == 0 {
		signals = append(signals, tr("tome non indiqué"))
	} else if want != "" {
		signals = append(signals, value("tome {n} confirmé", partMarker.FindStringSubmatch(want)[1]))
	}
	if same, other := isbnSignals(label, id); other {
		signals = append(signals, tr("autre ISBN"))
	} else if same {
		signals = append(signals, tr("même ISBN"))
	}
	if y := str(book, "year"); len(y) == 4 && hasWords(label, y) {
		signals = append(signals, value("année {n}", y))
	}
	return strings.Join(signals, " · ")
}

// Some stores append a review quote and promotional copy to the title.
// Never strip plain subtitles or a numbered volume.
var marketingQuote = regexp.MustCompile(`(?i)\s+[-–—]\s+["«“][^"»”]{3,160}["»”].*\b(?:bestseller|best-seller|nouveaut[eé]|auteur|autrice)\b.*$`)

func releaseTitle(s string) string {
	if !partMarker.MatchString(canonical(s)) {
		return marketingQuote.ReplaceAllString(s, "")
	}
	return s
}
func identifiedTitle(book M, format string) (string, string, string) {
	ed := obj(book[format+"Edition"])
	title := canonical(releaseTitle(first(str(ed, "title"), str(book, "title"))))
	author := canonical(first(str(ed, "author"), str(book, "author")))
	id := str(ed, "isbn")
	if id == "" && (format == "book" || len(stringsOf(book["formats"])) == 1) {
		id = str(book, "isbn")
	}
	return title, author, id
}

// Some clients remove apostrophes when creating a file (l’eau → leau).
// Use the original title to join only those words, keeping word boundaries
// everywhere else so short titles cannot match unrelated substrings.
func titleInLabel(label, title string, book M, format string) string {
	if hasWords(label, title) || title == "" {
		return title
	}
	raw := first(str(obj(book[format+"Edition"]), "title"), str(book, "title"))
	joined := canonical(strings.NewReplacer("'", "", "’", "", "ʼ", "", "‘", "").Replace(raw))
	if hasWords(label, joined) {
		return joined
	}
	return title
}

func remainingText(extra string, book M, format string) string {
	ed := obj(book[format+"Edition"])
	for _, key := range []string{"publisher", "narrator"} {
		extra = withoutPhrase(extra, canonical(first(str(ed, key), str(book, key))))
	}
	return strings.TrimSpace(editionNumbers.ReplaceAllString(allowedNoise.ReplaceAllString(extra, " "), " "))
}
