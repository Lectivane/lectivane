package core

import (
	"context"
	"regexp"
	"strings"
	"sync"
)

// Only the manual Prowlarr comparison gets a temporary volume reference.
// The original record, automatic matching and transfer payload are untouched.
// Resolve at most once per result set.
func (a *App) offerMatcher(ctx context.Context, book M, format string, releases ...M) func(M, string, string, bool) (candidate, string) {
	var once sync.Once
	var hint volumeHint
	var enriched M
	return func(r M, q, lang string, distant bool) (candidate, string) {
		if r["source"] != "torrent" || r["provider"] != "prowlarr" || !offeredNumber.MatchString(releaseKey(releaseLabel(r))) {
			return manualCandidate(book, r, format, q, lang, distant)
		}
		once.Do(func() {
			if len(releases) == 0 {
				releases = []M{r}
			}
			hint = a.catalogueVolume(ctx, book, format, releases...)
			enriched = book
			if hint.number != "" {
				key := format + "Edition"
				ed := combine(obj(book[key]), M{"seriesName": hint.series, "seriesNumber": hint.number})
				if hint.title != "" {
					ed["title"] = hint.title
				}
				enriched = combine(book, M{key: ed})
			}
		})
		c, reason := manualCandidate(enriched, r, format, q, lang, distant)
		if hint.source != "" && yes(c.row["volumeConfirmed"]) && !c.strict && !yes(c.row["distant"]) &&
			str(c.row, "detectedVolume") == hint.number && str(c.row, "language") == hint.language {
			c.row["volumeSource"] = hint.source
		} else if hint.title != "" || yes(c.row["volumeConfirmed"]) && hint.number != "" && str(c.row, "language") != hint.language {
			// A temporary title must never survive without matching evidence.
			return manualCandidate(book, r, format, q, lang, distant)
		}
		return c, reason
	}
}

// A review can become a reader's request without starting a transfer.
// For launch or approval the server enforces the checkbox on the card.
func needsReviewAck(match candidate, launching bool) bool {
	return yes(match.row["otherFormat"]) || launching && yes(match.row["review"])
}

func (a *App) matchTicket(ctx context.Context, b M, t ticket, lang string) (candidate, string) {
	match, reason := a.offerMatcher(ctx, b, t.format)(t.data, t.query, lang, t.distant)
	// A correction, revocation or new disagreement since display invalidates
	// a choice that relied on a corroborated volume.
	if t.volume != "" && (str(match.row, "volumeSource") == "" || str(match.row, "detectedVolume") != t.volume) {
		return candidate{}, "edition"
	}
	return match, reason
}

type volumeHint struct{ series, number, source, language, title string }

var offeredNumber = regexp.MustCompile(`\b0*[1-9]\d{0,2}\b`)
var separateEdition = regexp.MustCompile(`\b(?:adaptation|abregee?s?|abridged|partie|part|coffret|omnibus|integrale|anthologie|compilation|extrait|resume|dramatisee?s?|dramati[sz]ed)\b`)

// A label can suggest where to look in the work index, never the number
// to trust. Contradictory prefixes disable the extra lookup for the batch.
func volumePrefix(b M, format string, releases []M) string {
	title, author, _ := identifiedTitle(b, format)
	var found string
	for _, r := range releases {
		if r["source"] != "torrent" || r["provider"] != "prowlarr" {
			continue
		}
		label := releaseKey(releaseLabel(r))
		before, _, ok := strings.Cut(" "+label+" ", " "+title+" ")
		if !ok || strings.TrimSpace(before) == "" {
			continue
		}
		if _, ok := withoutAuthor(withoutPhrase(label, title), author); !ok {
			continue
		}
		prefix, _, _ := releaseSeriesPrefix(strings.TrimSpace(before), author, title, b, format)
		if m := seriesPrefix.FindStringSubmatch(prefix); m != nil {
			if found != "" && found != m[1] {
				return ""
			}
			found = m[1]
		}
	}
	return found
}

// A store may repeat a title as "Title: Title 1". The trailing integer
// is a constraint only. It can never confirm a position by itself.
func repeatedTitle(raw string) (string, string) {
	left, right, ok := strings.Cut(raw, ":")
	title := canonical(left)
	if !ok || len(titleWords(title)) == 0 {
		return "", ""
	}
	n, ok := strings.CutPrefix(canonical(right), title+" ")
	if !ok || len(n) > 3 || !offeredNumber.MatchString(n) || volumeNumber(n) == "" {
		return "", ""
	}
	return strings.TrimSpace(left), volumeNumber(n)
}

// Keep every subtitle. Strip a leading series and explicit volume only
// when the same catalogue record independently supplies BOTH fields.
func volumeIdentity(b M, format, series, pos string) (work, lang, profile, repeated string) {
	ed := obj(b[format+"Edition"])
	title := first(str(ed, "title"), str(b, "title"))
	author := first(str(ed, "author"), str(b, "author"))
	lang = holdingLanguage(b, format)
	if short, n := repeatedTitle(title); n != "" {
		title, repeated = short, n
	}
	key := canonical(title)
	if series != "" && pos != "" {
		if rest, ok := strings.CutPrefix(releaseKey(key), canonical(series)+" tome "+pos+" "); ok && len(titleWords(rest)) > 0 {
			title, key = rest, rest
		}
	}
	if key == "" || lang == "" && first(str(ed, "language"), str(b, "language")) != "" ||
		yes(b["provisional"]) || yes(ed["provisional"]) ||
		partMarker.MatchString(releaseKey(key)) || separateEdition.MatchString(key) || derivativeMarker.MatchString(key) {
		return "", "", "", ""
	}
	if !knownByline(canonical(author)) {
		return "", "", "", ""
	}
	// A comic adaptation can have the novel's exact title and byline.
	profile = torrentProfile(b, nil, "book")
	return workKey(M{"title": title, "author": author}), lang, profile, repeated
}

// A public connector ID or a live catalogue holding is required. Never
// trust a provider name supplied in an imported book or a custom server name.
func volumeProvider(row M) string {
	prefix, _, _ := strings.Cut(str(row, "id"), ":")
	origin := str(row, "origin")
	if origin == "" || origin == "local" {
		return synopsisIDs[prefix]
	}
	if origin != prefix || !libraryID(origin) || namedServer(origin) && !yes(row["approved"]) {
		return ""
	}
	return origin
}

// Read just the activation flags in one batch, never credentials. This also
// handles the default state of metadata providers without a service row.
func (a *App) volumeServices(ctx context.Context, rows []M) (map[string]bool, error) {
	active := map[string]bool{}
	var ids []string
	for _, row := range rows {
		id := volumeProvider(row)
		if _, seen := active[id]; id != "" && !seen {
			ids = append(ids, id)
			active[id] = enabled(nil, id)
		}
	}
	if len(ids) == 0 {
		return active, nil
	}
	flags, err := a.query(ctx, `SELECT id,json_extract(config,'$.enabled') AS enabled
 FROM services WHERE id IN (SELECT value FROM json_each(?))`, encoded(ids))
	if err != nil {
		return nil, err
	}
	for _, row := range flags {
		if row["enabled"] != nil {
			active[str(row, "id")] = yes(row["enabled"])
		}
	}
	return active, nil
}

// Only shared catalogue entries and enabled public metadata can corroborate
// a volume. Never use private marks, a request, a pending server or a torrent
// as a second source. An incomplete read cannot establish uniqueness.
func (a *App) catalogueVolume(ctx context.Context, b M, format string, releases ...M) volumeHint {
	id := str(b, "id")
	work, language, profile, requiredNumber := volumeIdentity(b, format, "", "")
	if id == "" || work == "" {
		return volumeHint{}
	}
	ed := obj(b[format+"Edition"])
	name := first(str(ed, "seriesName"), str(b, "seriesName"))
	prefix := volumePrefix(b, format, releases)
	// work is the indexed normalized title followed by "|" and the byline.
	// A space and its immediate successor bound each prefix without LIKE '%…'.
	echo := ""
	if language == "" {
		title, _, _ := strings.Cut(work, "|")
		echo = title + " " + title
	}
	rows, err := a.query(ctx, `SELECT b.id,b.data,l.origin,l.format,d.data AS correction,d.revision,
 x.position,c.name AS series,cs.approved
 FROM books b LEFT JOIN library l ON l.book_id=b.id
 LEFT JOIN library_editions d ON (d.origin,d.book_id,d.format)=(l.origin,l.book_id,l.format)
 LEFT JOIN series_links x ON x.book_id=b.id LEFT JOIN series_catalog c ON c.id=x.series_id
 LEFT JOIN community_servers cs ON cs.id=l.origin AND cs.retired=0 AND EXISTS(
  SELECT 1 FROM community_managers m JOIN users u ON u.id=m.user_id WHERE m.user_id=cs.manager AND u.enabled=1)
 WHERE (b.work=? OR b.id=? OR (b.work>=? AND b.work<?) OR (b.work>=? AND b.work<?))
 AND (l.origin IS NULL OR l.origin NOT LIKE 'personal:%') LIMIT 65`,
		work, id, prefix+" ", prefix+"!", echo+" ", echo+"!")
	if err != nil || len(rows) > 64 {
		return volumeHint{}
	}
	for _, row := range rows {
		if row["id"] == id && row["position"] != nil {
			if language == "" || requiredNumber != "" {
				return volumeHint{}
			}
			return volumeHint{series: str(row, "series"), number: volumeNumber(str(row, "position")), source: "Lectivane", language: language}
		}
	}
	if first(str(ed, "seriesNumber"), str(b, "seriesNumber")) != "" {
		return volumeHint{}
	}
	services, err := a.volumeServices(ctx, rows)
	if err != nil {
		return volumeHint{}
	}
	var found volumeHint
	// When the selected edition is silent, require two distinct active
	// providers. A user preference, a torrent or a duplicate is not a vote.
	witnesses := map[string]bool{}
	consensus := language
	for _, row := range rows {
		service := volumeProvider(row)
		if row["id"] == id || !services[service] {
			continue
		}
		other := decode(row["data"])
		f := first(str(row, "format"), str(other, "preferred"))
		applyEdition(other, decode(row["correction"]), f, str(row, "revision"))
		edition := obj(other[f+"Edition"])
		series := first(str(edition, "seriesName"), str(other, "seriesName"))
		n := first(str(edition, "seriesNumber"), str(other, "seriesNumber"))
		source := libraryName(service, nil)
		if row["position"] != nil {
			series, n, source = str(row, "series"), str(row, "position"), "Lectivane"
		}
		pos := volumeNumber(n)
		key, lang, kind, echoed := volumeIdentity(other, f, series, pos)
		if key != work || lang == "" || language != "" && language != lang || profile != kind {
			continue
		}
		if consensus != "" && consensus != lang {
			return volumeHint{}
		}
		consensus = lang
		witnesses[service] = true
		// Incomplete records can contradict a position even though they
		// cannot establish one. Never let iteration order resolve a conflict.
		if n != "" && (pos == "" || pos == "0" || strings.Contains(pos, ".")) {
			return volumeHint{}
		}
		for _, constraint := range []string{echoed, pos} {
			if constraint == "" {
				continue
			}
			if requiredNumber != "" && requiredNumber != constraint {
				return volumeHint{}
			}
			requiredNumber = constraint
		}
		if series == "" {
			continue
		}
		if seriesKey(series) == "" || name != "" && seriesKey(name) != seriesKey(series) {
			return volumeHint{}
		}
		name = series
		if pos == "" {
			continue
		}
		if seriesKey(series) == seriesKey(str(other, "title")) {
			return volumeHint{}
		}
		if found.source != "" && found.source != source {
			source = "Lectivane"
		}
		found = volumeHint{series: series, number: pos, source: source, language: lang}
	}
	if found.number == "" {
		return volumeHint{}
	}
	if language == "" {
		if len(witnesses) < 2 {
			return volumeHint{}
		}
		found.source = "Lectivane"
	}
	found.title, _ = repeatedTitle(first(str(ed, "title"), str(b, "title")))
	return found
}
