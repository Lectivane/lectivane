package core

import (
	"regexp"
	"unicode/utf8"
)

// Keep only matching keys alongside the serialized inventory. No book payload,
// URL or private shelf is retained in the shared index.
type archiveHint struct {
	group, legacy, origin, series, prefix, identity, kind string
}

var numberedArchive = regexp.MustCompile(`^(.+?) (?:(?:(?:tome|vol|t) ?)?[0-9]{1,3}|artbook)\b`)

func archiveKeys(origin string, b M) archiveHint {
	h := archiveHint{group: str(b, "archiveGroup"), legacy: str(b, "archiveLegacyGroup"), origin: origin,
		series: canonical(str(b, "seriesName")), kind: first(str(b, "copyCategory"), str(b, "archiveShelf"))}
	title, author := canonical(str(b, "title")), canonical(str(b, "author"))
	if title != "" && author != "" && !among(author, "auteur inconnu", "unknown", "anonyme") {
		h.identity = title + "|" + author + "|" + str(b, "seriesNumber")
	}
	if h.series == "" && among(h.kind, "", "book") {
		if matched := numberedArchive.FindStringSubmatch(title); matched != nil {
			h.prefix = matched[1]
		}
	}
	return h
}

// Only infer a missing classification from that server's own copies. A
// conflicting classification requires review. Explicit choices always win.
func archiveRelations(entries []archiveHint, labels, out M) {
	type sourceKey struct{ origin, name string }
	type hints map[sourceKey]string
	series, editions := hints{}, hints{}
	remember := func(dst hints, key sourceKey, kind string) {
		if old, ok := dst[key]; ok && old != kind {
			kind = "review"
		}
		dst[key] = kind
	}
	label := func(h archiveHint) string { return first(str(labels, h.group), str(labels, h.legacy)) }
	for _, h := range entries {
		chosen := label(h)
		if chosen != "" && utf8.RuneCountInString(h.series) >= 6 {
			remember(series, sourceKey{h.origin, h.series}, chosen)
		}
		if kind := first(chosen, h.kind); h.identity != "" && among(kind, "manga", "bd") {
			remember(editions, sourceKey{h.origin, h.identity}, kind)
		}
	}
	for _, h := range entries {
		if h.series != "" || !among(h.kind, "", "book") || label(h) != "" {
			continue
		}
		kind := first(editions[sourceKey{h.origin, h.identity}], series[sourceKey{h.origin, h.prefix}])
		if among(kind, "manga", "bd", "review") {
			out[h.group] = kind
		}
	}
}

// Reclassifying one group must not invalidate the entire library or expose
// one reader's personal matches to another. Omit unchanged results.
type archiveView struct {
	known string
	root  M
}

func (v archiveView) changed(libraryVersion string) bool {
	if v.root == nil {
		return false
	}
	version := digest(libraryVersion + "|" + encoded(v.root["archiveLabels"]))
	v.root["archiveVersion"] = version
	if version == v.known {
		return false
	}
	v.root["archiveRelations"] = M{}
	return true
}

func (v archiveView) project(items []archiveHint) {
	if len(items) > 0 && v.root["archiveRelations"] != nil {
		archiveRelations(items, obj(v.root["archiveLabels"]), obj(v.root["archiveRelations"]))
	}
}
