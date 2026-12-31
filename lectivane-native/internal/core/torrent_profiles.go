package core

import (
	"regexp"
	"slices"
	"strings"
)

// These preferences only narrow torrent selection. Access checks still use
// classify/transferKind and the current policy of the user and administrator.
type torrentTier uint8

const (
	torrentExcluded torrentTier = iota
	torrentManual
	torrentSecondary
	torrentPreferred
)

func torrentProfile(book, row M, format string) string {
	if format == "audio" {
		return "audio"
	}
	if kind := str(book, "illustratedKind"); among(kind, "manga", "bd") {
		return kind
	}
	if yes(book["mangaSeries"]) || genreKind(str(book, "genre")) == "manga" || genreKind(str(book, "title")) == "manga" ||
		first(str(book, "archiveLabel"), str(book, "archiveShelf"), str(book, "archiveMatch")) == "manga" {
		return "manga"
	}
	if yes(book["illustratedRequest"]) || illustratedBook(book) {
		return "bd"
	}
	if str(book, "title") == "" && illustratedRelease(row) {
		if genreKind(str(row, "categoryHint")) == "manga" || genreKind(str(row, "title")) == "manga" {
			return "manga"
		}
		return "bd"
	}
	return "book"
}

func torrentFormatTier(profile, ext string) torrentTier {
	switch ext {
	case "", "zip":
		return torrentManual
	}
	switch profile {
	case "audio":
		switch ext {
		case "m4b", "mp3":
			return torrentPreferred
		case "flac", "m4a", "ogg", "opus", "wav":
			return torrentSecondary
		}
	case "manga", "bd", "review":
		switch ext {
		case "cbz", "cbr":
			return torrentPreferred
		case "pdf":
			return torrentSecondary
		case "epub":
			return torrentManual
		}
	case "book":
		switch ext {
		case "epub", "azw3":
			return torrentPreferred
		case "pdf", "mobi", "fb2":
			return torrentSecondary
		case "txt":
			return torrentManual
		}
	}
	return torrentExcluded
}

// Read the version before canonicalisation. In particular, "T03 EPUB"
// is a volume number, not evidence that the file is EPUB 3.
var epubVersion = regexp.MustCompile(`(?i)\be[ -]?pub[ \t]*v?([23])(?:\.[0-3])?\b`)
var torrentVolumeRange = regexp.MustCompile(`(?i)\b(?:t(?:omes?)?|vol(?:umes?)?)[\s._]*[0-9]{1,3}[\s._]*(?:[-–—/&+]|à|au|to|et)[\s._]*(?:t(?:omes?)?[\s._]*)?[0-9]{1,3}\b`)

func advertisesEPUB3(title, ext string) bool {
	found := false
	for _, input := range []string{title, ext} {
		for _, m := range epubVersion.FindAllStringSubmatch(strings.ReplaceAll(input, "_", " "), -1) {
			if m[1] == "2" {
				return false
			}
			found = true
		}
	}
	return found
}

func normalizeTorrentLabel(raw string) string {
	return epubVersion.ReplaceAllString(strings.ReplaceAll(raw, "_", " "), "epub")
}

func releaseLabel(r M) string {
	raw := first(str(r, "title"), str(r, "filename"), str(r, "name"))
	if r["source"] == "torrent" {
		raw = normalizeTorrentLabel(raw)
	}
	return canonical(releaseGroup.ReplaceAllString(raw, "$1"))
}

// Deduplicate e.g. "EPUB.epub" while preserving every distinct declared
// format. A compatible first word must not hide an incompatible second one.
func advertisedFormats(label, rawExt string) []string {
	var formats []string
	if rawExt != "" {
		ext := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(rawExt)), ".")
		formats = append(formats, epubVersion.ReplaceAllString(ext, "epub"))
	}
	for word := range strings.FieldsSeq(label) {
		if (compatible("book", word) || compatible("audio", word) || among(word, "rar", "7z")) && !slices.Contains(formats, word) {
			formats = append(formats, word)
		}
	}
	return formats
}

// Size is only a warning for extreme values, never evidence of a match.
// Unknown sizes are frequent, especially on the first indexer response.
func unusualTorrentSize(profile, ext string, size int64) bool {
	if size <= 0 {
		return false
	}
	return size > maxBytes() || profile != "book" && size < 64<<10 ||
		profile == "book" && among(ext, "epub", "mobi", "fb2", "azw3", "txt") && size > 512<<20
}

func profileCandidate(book, r M, format string, c candidate) (candidate, string) {
	if r["source"] != "torrent" {
		return c, ""
	}
	profile := torrentProfile(book, r, format)
	label := releaseLabel(r)
	title, _, _ := identifiedTitle(book, format)
	raw := first(str(r, "title"), str(r, "filename"), str(r, "name"))
	if title != "" && (releasePack(title, label) || torrentVolumeRange.MatchString(raw) && !torrentVolumeRange.MatchString(title)) {
		return candidate{}, "pack"
	}
	if nonBook.MatchString(withoutPhrase(label, title)) {
		return candidate{}, "edition"
	}
	formats := advertisedFormats(label, str(r, "ext"))
	for _, ext := range formats {
		if torrentFormatTier(profile, ext) == torrentExcluded {
			return candidate{}, "format"
		}
	}
	ext := ""
	if len(formats) > 0 {
		ext = formats[0]
	}
	c.row["ext"] = ext
	c.row["mediaProfile"] = profile
	tier := torrentFormatTier(profile, ext)
	v3 := ext == "epub" && len(formats) == 1 && advertisesEPUB3(raw, str(r, "ext"))
	if v3 {
		tier = torrentPreferred
		c.row["epub3"] = true
	}
	hint := ""
	switch {
	case integralMarker.MatchString(label):
		hint = "Intégrale à vérifier"
	case len(formats) > 1:
		hint = "Plusieurs formats annoncés"
	case ext == "":
		hint = "Format non précisé"
	case ext == "zip":
		hint = "Archive ZIP à vérifier"
	case tier == torrentManual && ext == "epub":
		hint = "EPUB illustré à vérifier"
	case tier == torrentManual:
		hint = "Fichier texte à vérifier"
	case unusualTorrentSize(profile, ext, number(r["size"])):
		hint = "Taille inhabituelle"
	case tier == torrentPreferred:
		// Above the maximum seed bonus (16) and the difference in quality
		// within each profile. Never changes the underlying edition checks.
		c.score += 32
		if v3 {
			c.score += 28
		}
		c.row["formatHint"] = "Format privilégié"
	default:
		c.row["formatHint"] = "Format compatible"
	}
	if hint != "" {
		c.row["formatHint"] = hint
		c.row["review"] = true
		c.row["otherFormat"] = !yes(c.row["distant"])
		c.strict = false
	}
	return c, ""
}

func assess(book, r M, format, q, preferred string) (candidate, bool) {
	if torrentConflict(book, r, format) != "" {
		return candidate{}, false
	}
	c, ok := assessText(book, r, format, q, preferred)
	if !ok {
		return candidate{}, false
	}
	c, reason := profileCandidate(book, r, format, c)
	return c, reason == ""
}

func manualCandidate(book, r M, format, q, lang string, allowDistant bool) (candidate, string) {
	if conflict := torrentConflict(book, r, format); conflict != "" {
		return candidate{}, conflict
	}
	c, reason := manualTextCandidate(book, r, format, q, lang, allowDistant)
	if reason != "" {
		return c, reason
	}
	// A probable match may have passed the text check without being
	// eligible for automation. Require review on the manual path as well.
	if !c.strict && r["source"] == "torrent" && r["provider"] == "prowlarr" && str(book, "title") != "" {
		c.row["review"] = true
	}
	return profileCandidate(book, r, format, c)
}
