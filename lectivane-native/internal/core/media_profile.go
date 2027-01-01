package core

import (
	"regexp"
	"strings"
)

// A subject is metadata. In a title the same word may just be the subject of
// an essay. Only explicit format tags count, never a word in running prose.
var titleTag = regexp.MustCompile(`(?i)(?:^|[\[({]|\s[-–—|:]\s*)(mangas?|manhwas?|manhuas?|bds?|bandes? dessin[ée]es?|comics?|romans? graphiques?|graphic novels?)\s*(?:[\])}]|:|\s[-–—|]|$)`)

func titleKind(title string) string {
	var kind string
	for _, match := range titleTag.FindAllStringSubmatch(title, -1) {
		k := genreKind(match[1])
		if kind != "" && k != kind {
			return ""
		}
		kind = k
	}
	return kind
}

func mixedComics(subjects []string) bool {
	mixed := false
	for _, s := range subjects {
		n := canonical(s)
		if among(n, "roman", "novel", "essai", "essay", "guide", "documentaire", "non fiction") || genreKind(s) != "" {
			return false
		}
		if bdGenre.MatchString(n) && mangaGenre.MatchString(n) {
			mixed = true
		}
	}
	return mixed
}

// Only use intrinsic evidence here. Display overrides, neighbouring copies,
// and API projection fields must not influence permissions or routing.
func printEvidence(b M) (kind, source string) {
	edition, _ := b["bookEdition"].(M)
	if k := genreKind(str(edition, "genre")); k != "" {
		return k, "genre"
	}
	if k := genreKind(str(b, "genre")); k != "" {
		return k, "genre"
	}
	if yes(b["mangaSeries"]) {
		return "manga", "genre"
	}
	if k := titleKind(first(str(edition, "title"), str(b, "title"))); k != "" {
		return k, "label"
	}
	return "", ""
}

// A profile describes one edition, not the container or the user's rights.
// Keep "review" as an explicit workflow state for contradictory sources.
func mediaProfile(b M, format string) string {
	if format == "audio" {
		return "audio"
	}
	for _, kind := range []string{str(b, "archiveLabel"), str(obj(b["annotation"]), "category"), str(b, "illustratedKind"), str(b, "copyCategory")} {
		if among(kind, "book", "manga", "bd") {
			return kind
		}
	}
	// A confirmed deposit carries the user's explicit choice in archiveShelf.
	if shelf := str(b, "archiveShelf"); strings.HasPrefix(str(b, "id"), "deposit:") && among(shelf, "book", "manga", "bd") {
		return shelf
	}
	if kind, _ := printEvidence(b); kind != "" {
		return kind
	}
	for _, kind := range []string{str(b, "relatedCategory"), str(b, "archiveShelf"), str(b, "archiveMatch")} {
		if among(kind, "book", "manga", "bd", "review") {
			return kind
		}
	}
	return "book"
}

// Keep import suggestions local to one edition. A subject such as Adventure
// must not hide a matching catalogue's more specific media type. Similar
// titles, unverified ISBNs and conflicting candidates cannot settle a tie.
func editionProfile(base M, choices []M) string {
	if kind, _ := printEvidence(base); kind != "" {
		return kind
	}
	id := releaseISBN(str(base, "isbn"))
	if id == "" {
		return ""
	}
	var found string
	for _, choice := range choices {
		if number(choice["rank"]) != 3 || releaseISBN(str(choice, "isbn")) != id {
			continue
		}
		if x, y := str(base, "seriesNumber"), str(choice, "seriesNumber"); x != "" && y != "" && volumeNumber(x) != volumeNumber(y) {
			continue
		}
		if x, y := canonical(str(base, "seriesName")), canonical(str(choice, "seriesName")); x != "" && y != "" && x != y {
			continue
		}
		if x, y := code(base["language"]), code(choice["language"]); x != "" && y != "" && x != y {
			continue
		}
		if x, y := str(base, "author"), str(choice, "author"); x != "" && y != "" && !synopsisAuthors(x, y) {
			continue
		}
		k := genreKind(str(choice, "genre"))
		if k == "" {
			continue
		}
		if found != "" && found != k {
			return "book"
		}
		found = k
	}
	return found
}

// Discard the work's own title before examining a release name. A title
// about manga can occur in full in a filename followed by codec/format tags.
func releaseKind(b M, label string) string {
	if label == "" {
		return ""
	}
	if kind := genreKind(label); kind != "" {
		title := str(b, "title")
		if genreKind(title) == kind && titleKind(title) == "" {
			return genreKind(withoutPhrase(canonical(label), canonical(title)))
		}
		return kind
	}
	return ""
}
