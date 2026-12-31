package core

import (
	"regexp"
	"strings"
)

// Only remove a bitrate attached to a codec and an explicit unit. Bare
// numbers, including a possible second volume, must still be examined.
var audioBitrate = regexp.MustCompile(`\b(mp3|m4a|m4b|ogg|opus|aac|flac) (?:24|32|40|48|56|64|80|96|112|128|160|192|224|256|320) *(?:kbps|kbits?|kb s|kbit s|k)\b`)
var seriesPrefix = regexp.MustCompile(`^(.+?) (?:tome )?0*([1-9]\d{0,2})$`)
var unreliableSeries = regexp.MustCompile(`\b(?:[0-9]+|tomes?|livres?|volumes?|acte|part|partie|integrale|chapitre|coffret|saison|episode|disque|cd|piste)\b`)

func seriesKey(s string) string {
	name := seriesQualifier.ReplaceAllString(canonical(s), "")
	firstWord, tail, ok := strings.Cut(name, " ")
	if ok && among(firstWord, "the", "le", "la", "les", "l") {
		return tail
	}
	return name
}

// A series label must immediately precede the complete title. In particular
// "Title 2" is not evidence that the file contains the requested "Title".
func releaseSeriesPrefix(prefix, author, title string, book M, format string) (string, string, bool) {
	prefix, _ = withoutAuthor(prefix, author)
	m := seriesPrefix.FindStringSubmatch(strings.TrimSpace(prefix))
	if m == nil {
		return "", "", false
	}
	series, pos := m[1], m[2]
	if len(strings.Fields(series)) > 8 || len(titleWords(series)) == 0 || unreliableSeries.MatchString(series) || mediaBook.MatchString(series) || mediaAudio.MatchString(series) || notAnEdition.MatchString(series) {
		return "", "", false
	}
	for word := range strings.FieldsSeq(series) {
		// Do not swallow a language flag as part of the series name.
		if word != "de" && code(word) != "" {
			return "", "", false
		}
	}
	ed := obj(book[format+"Edition"])
	name := first(str(ed, "seriesName"), str(book, "seriesName"))
	num := first(str(ed, "seriesNumber"), str(book, "seriesNumber"))
	if name != "" && seriesKey(name) != seriesKey(series) || num != "" && volumeNumber(num) != pos {
		return "", "", false
	}
	if name == "" {
		// With only one significant title word and no known series, require
		// both an explicit volume designator and a multi-word byline.
		words := len(titleWords(title))
		if words == 0 || words == 1 && (!hasWords(prefix, "tome "+pos) || len(strings.Fields(author)) < 2) {
			return "", "", false
		}
	}
	return prefix, pos, num != ""
}

// Some catalogues include the series in the title, while the indexer inserts
// a volume between the series and the rest of that same title. Only join the
// two parts when the complete wording survives and both sides are meaningful.
func inlineReleaseVolume(label, title, author string, book M, format string) (string, string, bool) {
	marks := partMarker.FindAllStringIndex(label, 2)
	if len(marks) != 1 || partMarker.MatchString(title) {
		return "", "", false
	}
	start, end := marks[0][0], marks[0][1]
	marker := label[start:end]
	// releaseKey normalizes T01, tome 1 and vol. I, but not a bare number,
	// a part, a chapter or an omnibus.
	if !strings.HasPrefix(marker, "tome ") {
		return "", "", false
	}
	prefix, pos, confirmed := releaseSeriesPrefix(label[:end], author, title, book, format)
	if prefix == "" {
		return "", "", false
	}
	joined := withoutPhrase(label, marker)
	series := strings.TrimSuffix(prefix, " "+marker)
	subtitle, ok := strings.CutPrefix(titleInLabel(joined, title, book, format), series+" ")
	if !ok || len(titleWords(subtitle)) == 0 || !hasWords(label, prefix+" "+subtitle) {
		return "", "", false
	}
	return joined, pos, confirmed
}

// Recover a manual suggestion from structured metadata only. Reuse assess
// with the same book and a temporary label, never a refined query, a vote
// from other indexers or a change to the original ticket or auto-selection.
func structuredTorrent(book, r M, format, lang string) (candidate, bool) {
	if r["source"] != "torrent" || r["provider"] != "prowlarr" {
		return candidate{}, false
	}
	title, author, id := identifiedTitle(book, format)
	original := releaseKey(releaseLabel(r))
	title = releaseKey(titleInLabel(original, title, book, format))
	if title == "" || author == "" {
		return candidate{}, false
	}
	label := original
	var pos string
	var confirmed bool
	if !hasWords(label, title) {
		label, pos, confirmed = inlineReleaseVolume(original, title, author, book, format)
		if label == "" {
			return candidate{}, false
		}
		title = titleInLabel(label, title, book, format)
	}
	if _, conflict := isbnSignals(original, id); conflict {
		return candidate{}, false
	}
	if _, ok := withoutAuthor(withoutPhrase(label, title), author); !ok {
		return candidate{}, false
	}
	if format == "audio" {
		label = audioBitrate.ReplaceAllString(label, "$1")
	}
	label = publicationSuffix.ReplaceAllString(label, "$1$2")
	label, variant := publicationEdition(label, title)
	prefix, _, _ := strings.Cut(" "+label+" ", " "+title+" ")
	if pos == "" && !partMarker.MatchString(title) && (sequence.MatchString(prefix) || partMarker.MatchString(prefix)) {
		var series string
		series, pos, confirmed = releaseSeriesPrefix(strings.TrimSpace(prefix), author, title, book, format)
		if series == "" {
			return candidate{}, false
		}
		label = withoutPhrase(label, series)
	}
	if label == original {
		return candidate{}, false
	}
	info, ok := assessText(book, combine(r, M{"title": label}), format, "", lang)
	if !ok || !compatible(format, str(info.row, "ext")) || !hasWords(label, title) {
		return candidate{}, false
	}
	if part := partMarker.FindStringSubmatch(title); len(part) > 1 && hasWords(label, title) {
		pos, confirmed = part[1], true
	}
	if variant != "" {
		info.row["editionHint"] = variant
	}
	info.strict = false
	info.row["review"] = true
	info.score = 90 + quality[str(info.row, "ext")]
	if pos != "" {
		info.row["detectedVolume"] = pos
		info.row["volumeConfirmed"] = confirmed
		if !confirmed {
			info.row["match"] = "Tome à vérifier"
			info.score -= 20
		}
	}
	return info, true
}
