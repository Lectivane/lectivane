package core

import (
	"slices"
	"strings"
)

type shelfSlot struct{ id, pos string }
type slotIndex map[string]shelfSlot

func (idx slotIndex) put(key string, slot shelfSlot) {
	if key == "" {
		return
	}
	if prev, ok := idx[key]; ok && prev != slot {
		idx[key] = shelfSlot{}
		return
	}
	idx[key] = slot
}
func volumeKey(title, author string) string {
	t := canonical(shortTitle(title))
	if t == "" || author == "" || author == "Auteur inconnu" {
		return ""
	}
	return authorSignature(author) + "|" + t
}
func editionEvidence(b M) string {
	n := isbn(str(b, "isbn"))
	if n == "" {
		return ""
	}
	return n + "|" + synopsisTitle(b) + "|" + authorSignature(str(b, "author"))
}
func (s *shelfSeries) named(name string) bool {
	if canonical(s.name) == canonical(name) {
		return true
	}
	return slices.ContainsFunc(s.aliases, func(v M) bool { return canonical(str(v, "name")) == canonical(name) })
}

// Use global unique keys for inference. Multiple plausible positions never
// resolve by map iteration order. A manual assignment always takes priority.
func assignVolumes(list map[string]*shelfSeries, records []*shelfRecord) {
	byTitle, byISBN := slotIndex{}, slotIndex{}
	for _, s := range list {
		for pos, v := range s.numbered {
			slot := shelfSlot{s.id, pos}
			for _, value := range v.editions {
				b := obj(value)
				byTitle.put(volumeKey(str(b, "title"), str(b, "author")), slot)
				byISBN.put(editionEvidence(b), slot)
			}
		}
	}
	for _, r := range records {
		if r.kind == "probe" || r.id == "" || r.pos == "" || yes(r.book["provisional"]) {
			continue
		}
		slot := shelfSlot{r.id, r.pos}
		// A numbered parent cycle can contain a separately numbered subcycle.
		// Never let its global ordinal override the local position in Hardcover.
		k := volumeKey(str(r.book, "title"), str(r.book, "author"))
		if hit := byTitle[k]; hit.id != "" && hit.id != r.id && nestedSeries(list[r.id], list[hit.id]) && !r.fixed {
			continue
		}
		byTitle.put(k, slot)
		byISBN.put(editionEvidence(r.book), slot)
	}
	type ref struct{ key, format string }
	owned, pending := map[ref]M{}, map[ref]bool{}
	index := func(r *shelfRecord, key string) {
		if key == "" {
			return
		}
		k := ref{key, r.format}
		if r.kind == "owned" {
			owned[k] = r.book
		}
		if r.kind == "pending" {
			pending[k] = true
		}
	}
	for _, r := range records {
		b := r.book
		index(r, r.work)
		edition := editionEvidence(b)
		index(r, edition)
		if !r.fixed && !yes(b["provisional"]) {
			hit := byTitle[volumeKey(str(b, "title"), str(b, "author"))]
			if match, ok := byISBN[edition]; ok && match.id != "" && (r.pos == "" || r.pos == match.pos) && sameWriter(list[match.id].author, str(b, "author")) {
				if hit.id != "" && match != hit {
					hit = shelfSlot{}
				} else {
					hit = match
				}
			}
			if m := byline.FindStringSubmatch(str(b, "title")); m != nil && r.id == "" {
				hit = shelfSlot{}
				if candidate := byTitle[volumeKey(m[4], m[2])]; candidate.id != "" {
					s := list[candidate.id]
					if candidate.pos == volumeNumber(m[1]) && sameWriter(s.author, m[2]) && s.named(m[3]) {
						ed := obj(s.slot(candidate.pos).editions["book"])
						if sameWriter(s.author, str(b, "author")) || str(ed, "confirmedBy") != "" {
							hit = candidate
						}
					}
				}
			}
			// A localized edition must not fill a slot with an explicitly
			// different translation merely because its title is unchanged.
			if hit.id != "" && list[hit.id].lang != "" && code(b["language"]) != "" && code(b["language"]) != list[hit.id].lang && byISBN[edition] != hit {
				hit = shelfSlot{}
			}
			if hit.id != "" && (r.id == "" || r.id == hit.id && r.pos == "" || nestedSeries(list[r.id], list[hit.id]) && len(list[hit.id].slot(hit.pos).editions) > 0) {
				if r.id != "" && r.id != hit.id {
					list[hit.id].aliases = append(list[hit.id].aliases, M{"name": list[r.id].name, "id": r.id, "partial": true})
				}
				r.id, r.pos = hit.id, hit.pos
			}
		}
		s := list[r.id]
		if s == nil {
			continue
		}
		if r.pos == "" {
			if r.kind != "probe" {
				s.unnumbered[str(b, "id")] = M{"id": b["id"], "title": b["title"]}
			}
			continue
		}
		v := s.slot(r.pos)
		if r.kind == "probe" {
			if !r.fixed && !yes(b["provisional"]) && !compatibleWriters(str(b, "author"), s.author) {
				continue
			}
			v.probe = true
			continue
		}
		whole, _, _ := strings.Cut(r.pos, ".")
		s.through = max(s.through, int(number(whole)))
		if v.book == nil || !yes(b["provisional"]) && (yes(v.book["provisional"]) || r.kind == "owned" || r.kind == "linked" && len(v.owned) == 0) {
			v.book = b
			v.linked = r.fixed
		}
		if r.kind == "owned" {
			v.markCopy(r.format, b)
		}
		if r.kind == "pending" {
			v.pending[r.format] = true
		}
	}
	for id, s := range list {
		hasRecord := len(s.unnumbered) > 0
		for pos, v := range s.numbered {
			if v.book != nil || v.probe {
				hasRecord = true
			}
			for _, f := range []string{"book", "audio"} {
				for _, b := range []M{v.book, obj(v.editions[f])} {
					if len(b) == 0 || yes(b["provisional"]) {
						continue
					}
					slot := shelfSlot{id, pos}
					keys := []string{}
					if byTitle[volumeKey(str(b, "title"), str(b, "author"))] == slot {
						keys = append(keys, workKey(b))
					}
					edition := editionEvidence(b)
					if byISBN[edition] == slot {
						keys = append(keys, edition)
					}
					for _, k := range keys {
						idx := ref{k, f}
						if copy := owned[idx]; copy != nil && !v.owned[f] {
							if k == edition || s.lang == "" || code(copy["language"]) == "" || code(copy["language"]) == s.lang {
								v.markCopy(f, copy)
							}
						}
						if pending[idx] {
							v.pending[f] = true
						}
					}
				}
			}
		}
		if !hasRecord && !s.managed {
			delete(list, id)
			continue
		}
		if s.through > s.total {
			s.total = 0
		}
		s.through = max(s.total, s.through)
		slices.SortFunc(s.aliases, func(a, b M) int { return strings.Compare(str(a, "name"), str(b, "name")) })
		s.aliases = slices.CompactFunc(s.aliases, func(a, b M) bool { return str(a, "id") == str(b, "id") })
	}
	// Send only published title/author pairs to a second catalogue and only
	// for a byline that conflicts with the local author field.
	for _, r := range records {
		if r.kind != "owned" || r.fixed {
			continue
		}
		m := byline.FindStringSubmatch(str(r.book, "title"))
		if m == nil || sameWriter(m[2], str(r.book, "author")) {
			continue
		}
		for _, s := range list {
			if sameWriter(m[2], s.author) && s.named(m[3]) {
				if s.disputed == nil {
					s.disputed = map[string]bool{}
				}
				s.disputed[volumeNumber(m[1])+"|"+canonical(m[4])] = true
			}
		}
	}
}

// A single family name may be all a publisher supplied for a numbered
// volume. Never conflate two different full names with the same surname.
func compatibleWriters(a, b string) bool {
	if a == "" || b == "" || a == "Auteur inconnu" || b == "Auteur inconnu" || synopsisAuthors(a, b) {
		return true
	}
	x, y := strings.Fields(canonical(a)), strings.Fields(canonical(b))
	return len(x) == 1 && slices.Contains(y, x[0]) || len(y) == 1 && slices.Contains(x, y[0])
}
func nestedSeries(src, dst *shelfSeries) bool {
	return src != nil && dst != nil && src != dst && !src.managed && !src.separate && !dst.separate && sameWriter(src.author, dst.author) &&
		strings.HasSuffix(canonical(src.name), " "+canonical(dst.name))
}
func (v *shelfVolume) variants(format string) *[]M {
	if format == "audio" {
		return &v.audioCopies
	}
	return &v.bookCopies
}

func (v *shelfVolume) markCopy(f string, b M) {
	// Keep the visible records for matching without increasing the JSON
	// returned by the series page. Different origins may share a book ID.
	records := v.variants(f)
	*records = append(*records, b)
	b = visible(b)
	v.owned[f] = true
	v.copies[f] = M{"id": b["id"], "title": b["title"], "author": b["author"], "cover": b["cover"], "art": b["art"], "provider": b["provider"]}
	if lang := holdingLanguage(b, f); lang != "" {
		obj(v.copies[f])["language"] = lang
	}
}
