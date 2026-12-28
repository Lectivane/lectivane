package core

import (
	"regexp"
	"slices"
	"strings"
)

// A series and position are hints. Do not equate box sets with a single
// volume, even when a provider assigns the set its first volume number.
var collectedVolumes = regexp.MustCompile(integralMarker.String() + "|" + setMarker.String() + `|\b(?:compilation|anthology|box(?:ed)? set|hors serie|[2-9] (?:in|en) 1|tomes|volumes)\b`)
var fileVolume = regexp.MustCompile(`\b(?:tome|t) *0*(\d+)\b`)

func unknownHoldingWriter(name string) bool {
	return among(canonical(name), "", "auteur inconnu", "unknown", "anonymous", "anonyme")
}

func writerKeys(name string) []string {
	if unknownHoldingWriter(name) {
		return nil
	}
	keys := []string{authorSignature(name)}
	if strings.Contains(name, ", ") || strings.Contains(name, " & ") {
		for person := range strings.SplitSeq(strings.ReplaceAll(name, " & ", ", "), ", ") {
			if key := authorSignature(person); strings.Contains(key, " ") {
				keys = append(keys, key)
			}
		}
	}
	return keys
}

func sharesWriter(authors []string, name string) bool {
	return slices.ContainsFunc(writerKeys(name), func(key string) bool { return slices.Contains(authors, key) })
}

type holdingIdentity struct {
	name, number, part string
	marked             bool
}

func identifyHolding(b, link M) (holdingIdentity, bool) {
	title := strings.TrimSpace(str(b, "title"))
	key := canonical(title)
	if key == "" || collectedVolumes.MatchString(key) || volumeRange.MatchString(title) {
		return holdingIdentity{}, false
	}
	h := holdingIdentity{name: canonical(str(b, "seriesName")), number: volumeNumber(str(b, "seriesNumber")), part: key}
	if link != nil {
		h.name, h.number = canonical(str(link, "name")), volumeNumber(str(link, "number"))
	} else if str(b, "seriesNumber") != "" && h.number == "" {
		return h, false
	}
	if m := volumeTitle.FindStringSubmatchIndex(title); m != nil {
		name, n := canonical(title[m[2]:m[3]]), volumeNumber(title[m[4]:m[5]])
		if link == nil {
			if h.name != "" && h.name != name || h.number != "" && h.number != n || n == "" {
				return h, false
			}
			h.name, h.number = name, n
		}
		h.part = canonical(title[m[5]:])
		h.marked = true
	}
	if h.part == h.name {
		h.part = ""
	}
	return h, true
}

func (s *shelfSeries) containsPosition(name, num, pos string) bool {
	if name == "" {
		return num == ""
	}
	if canonical(s.name) == name {
		return num == "" || num == pos
	}
	for _, a := range s.aliases {
		if !yes(a["partial"]) && name == canonical(str(a, "name")) && (num == "" || positionShift(num, int(number(a["shift"]))) == pos) {
			return true
		}
	}
	return false
}

// Only a signed OPDS title or a missing credit needs additional
// evidence in the browser. Defer ordinary comparisons until a search.
func (s *shelfSeries) creditFor(b, ed M, pos string, link M) (*copyCredit, bool) {
	if !strings.HasPrefix(str(b, "title"), "[") && !unknownHoldingWriter(str(b, "author")) {
		return nil, true
	}
	_, credit, valid := s.copyTitle(b, ed, pos, link)
	return credit, valid
}

func (s *shelfSeries) copyTitle(b, ed M, pos string, link M) (string, *copyCredit, bool) {
	local, ok := identifyHolding(b, link)
	if !ok || !s.containsPosition(local.name, local.number, pos) {
		return "", nil, false
	}
	if tag := byline.FindStringSubmatch(str(b, "title")); tag != nil {
		official := canonical(str(ed, "title"))
		if str(ed, "confirmedBy") == "" || len(writerKeys(str(ed, "author"))) == 0 ||
			!s.containsPosition(canonical(tag[3]), volumeNumber(tag[1]), pos) || official != canonical(tag[4]) {
			return "", nil, false
		}
		return official, &copyCredit{Author: tag[2], Signed: true}, true
	}
	if local.marked && unknownHoldingWriter(str(b, "author")) && strings.Contains(local.part, " ") {
		return "", &copyCredit{Author: local.part}, true
	}
	return local.part, nil, true
}

func compatiblePart(probe, part string, ed M) bool {
	if probe == "" || probe == part {
		return true
	}
	official := canonical(str(ed, "title"))
	if part == "" {
		return official == "" || probe == official
	}
	return official == probe && len(writerKeys(str(ed, "author"))) > 0 && strings.HasPrefix(part, official+" ")
}

func differentShelves(a, b M) bool {
	x, y := str(a, "archiveShelf"), str(b, "archiveShelf")
	return x != y && among(x, "book", "manga", "bd") && among(y, "book", "manga", "bd")
}

// Test every visible candidate before showing "already in library". Different
// printings can use different file names, but conflicting titles are ambiguous.
func (s *shelfSeries) matchingCopy(b M, format, pos string, manual map[string]M) M {
	v := s.numbered[pos]
	copies := *v.variants(format)
	if len(copies) == 0 || !among(format, "book", "audio") {
		return nil
	}
	for _, c := range copies {
		if str(b, "id") != "" && c["id"] == b["id"] {
			return c
		}
	}
	ed := obj(v.editions[format])
	probe, ok := identifyHolding(b, manual[str(b, "id")])
	authors := writerKeys(str(b, "author"))
	provisional := yes(b["provisional"])
	if !provisional && (!ok || len(authors) == 0 || len(writerKeys(str(ed, "author"))) > 0 && !sharesWriter(authors, str(ed, "author"))) {
		return nil
	}
	lang := holdingLanguage(b, format)
	var found M
	for _, c := range copies {
		if other := holdingLanguage(c, format); lang != "" && other != "" && lang != other || differentShelves(b, c) {
			continue
		}
		part, credit, valid := s.copyTitle(c, ed, pos, manual[str(c, "id")])
		if !valid {
			continue
		}
		if !provisional {
			writer := str(c, "author")
			if credit != nil {
				writer = credit.Author
			}
			if !sharesWriter(authors, writer) || !compatiblePart(probe.part, part, ed) {
				continue
			}
		}
		if found != nil && !sameHoldingTitle(found, c) {
			return nil
		}
		found = c
	}
	return found
}

func sameHoldingTitle(a, b M) bool {
	normalize := func(b M) string { return fileVolume.ReplaceAllString(canonical(str(b, "title")), "t $1") }
	return normalize(a) == normalize(b)
}
