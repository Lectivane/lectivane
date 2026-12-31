package core

import (
	"regexp"
	"strings"
)

// These are exclusion signals for a linked work. Free searches and explicit
// chapter, omnibus and side-series titles retain their own wording.
var (
	torrentChapter   = regexp.MustCompile(`\b(?:c|ch|chap|chapter|chapitre|episode|ep) *[0-9]{1,5}\b`)
	numberedSet      = regexp.MustCompile(`\b[0-9]{1,3} (?:a|au|to) (?:tome )?[0-9]{1,3}\b`)
	derivativeMarker = regexp.MustCompile(`\b(?:hors serie|spin off|spinoff|side story|data ?book|fan ?book|guide officiel|hs)\b`)
	seriesQualifier  = regexp.MustCompile(`^(?:(?:le |la )?(?:cycle|saga|serie) (?:de |du |des )?)`)
	// Only known publication tags following a medium are discarded, and
	// only on the secondary manual path. Preserve arbitrary proper names.
	publicationSuffix = regexp.MustCompile(`\b(mp3|m4b|m4a|flac|ogg|opus|wav|epub|cbz|cbr|pdf|mobi|azw3) (?:lieskey|bibliobulles|toner|treast|printer paprika|notag)( (?:epub|cbz|cbr|pdf|mp3|m4b))?$`)
)

var editionMarkers = []struct {
	pattern *regexp.Regexp
	name    string
}{
	{regexp.MustCompile(`\b(?:(?:edition|version) )?(?:noir et blanc|noir blanc|n b|black and white)\b`), "Noir et blanc"},
	{regexp.MustCompile(`\b(?:(?:edition|version|en) )?(?:couleurs?|colorisee|colou?r)\b`), "Couleur"},
	{regexp.MustCompile(`\b(?:edition originale|version originale|original edition)\b`), "Édition originale"},
	{regexp.MustCompile(`\b(?:(?:edition )?collector|collector s edition)\b`), "Édition collector"},
	{regexp.MustCompile(`\b(?:edition limitee|limited edition)\b`), "Édition limitée"},
}

// Match annotations outside the requested title. The original source label,
// including any variant information, remains unchanged on the ticket.
func publicationEdition(label, title string) (string, string) {
	before, after, ok := strings.Cut(" "+label+" ", " "+title+" ")
	if !ok {
		return label, ""
	}
	for _, v := range editionMarkers {
		if v.pattern.MatchString(after) {
			after = v.pattern.ReplaceAllString(after, " ")
			// Some editions put the imprint next to the colour specification.
			after = withoutPhrase(strings.Join(strings.Fields(after), " "), "moulinsart")
			return strings.Join(strings.Fields(before+" "+title+" "+after), " "), v.name
		}
	}
	return label, ""
}

func torrentConflict(book, r M, format string) string {
	if r["source"] != "torrent" || str(book, "title") == "" {
		return ""
	}
	title, author, _ := identifiedTitle(book, format)
	label := releaseKey(releaseLabel(r))
	title = releaseKey(titleInLabel(label, title, book, format))
	extra := withoutPhrase(label, title)
	if stem, _ := mangaTarget(book, format); stem != "" {
		if why := mangaConflict(label, stem); why != "" {
			return why
		}
	}
	if torrentChapter.MatchString(extra) {
		return "chapter"
	}
	if numberedSet.MatchString(label) && !numberedSet.MatchString(title) {
		return "pack"
	}
	if derivativeMarker.MatchString(extra) {
		return "derivative"
	}
	// A subtitle inserted between the parent series and its number denotes
	// a different work. Do not compare publishers, bylines or dates as titles.
	want := partMarker.FindStringIndex(title)
	if want == nil || hasWords(label, title) {
		return ""
	}
	stem := strings.TrimSpace(title[:want[0]])
	if stem == "" {
		return ""
	}
	_, tail, found := strings.Cut(" "+label+" ", " "+stem+" ")
	if !found {
		return ""
	}
	pos := partMarker.FindStringIndex(tail)
	if pos == nil {
		return ""
	}
	gap, _ := withoutAuthor(strings.TrimSpace(tail[:pos[0]]), author)
	rest, _ := publicationEdition(stem+" "+gap, stem)
	gap = withoutPhrase(rest, stem)
	for word := range strings.FieldsSeq(remainingText(gap, book, format)) {
		if code(word) == "" && word != "tome" {
			return "derivative"
		}
	}
	return ""
}
