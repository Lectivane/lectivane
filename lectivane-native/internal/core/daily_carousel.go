package core

import "slices"

const highlightLimit = 24

// Only these public discovery rows participate in both the daily rotation
// and background lookup. Never send favourites or request history to an
// artwork provider. References to local classics are added for display only.
var dailySections = [...]string{"trending", "new", "sales", "audio"}

type dailyBook struct {
	id, work, printKind string
	audio               bool
	book                M
}
type dailySelection struct {
	rows     map[string][]dailyBook
	classics []dailyBook
}

func dailyCandidate(book M, lang string) dailyBook {
	b := inLanguage(book, lang)
	if b == nil || str(b, "id") == "" {
		return dailyBook{}
	}
	title := dailyBook{id: str(b, "id"), work: workKey(b) + "|" + str(b, "seriesNumber"), book: b}
	formats := stringsOf(b["formats"])
	title.audio = slices.Contains(formats, "audio")
	if slices.Contains(formats, "book") {
		kind := str(b, "copyCategory")
		if !among(kind, "manga", "bd") {
			kind = first(genreKind(str(b, "genre")), genreKind(str(b, "title")), "book")
		}
		title.printKind = kind
	}
	return title
}

// Filter each section before rotating so a selective filter (e.g. audio)
// still finds eligible titles beyond the first two places.
func dailyCandidates(discovery M, catalogue []M) dailySelection {
	d := dailySelection{rows: make(map[string][]dailyBook)}
	lang := str(discovery, "language")
	books := viewRows(discovery, "books")
	if len(books) == 0 {
		return d
	}
	// Scope before normalising editions. Discovery can also contain a large
	// personal catalogue which has no place in public artwork selection.
	rows := obj(discovery["rows"])
	byID := make(map[string]dailyBook)
	for _, section := range dailySections {
		for _, item := range viewRows(rows, section) {
			if id := str(item, "id"); id != "" {
				byID[id] = dailyBook{}
			}
		}
	}
	if len(byID) == 0 {
		return d
	}
	for _, book := range books {
		id := str(book, "id")
		if _, wanted := byID[id]; wanted {
			if candidate := dailyCandidate(book, lang); candidate.id != "" {
				byID[id] = candidate
			}
		}
	}
	for _, section := range dailySections {
		for _, item := range viewRows(rows, section) {
			if b := byID[str(item, "id")]; b.id != "" {
				d.rows[section] = append(d.rows[section], b)
			}
		}
	}
	if len(d.rows) == 0 {
		return d
	}
	for _, b := range catalogue {
		if str(b, "illustration") != "" {
			if c := dailyCandidate(b, lang); c.id != "" {
				d.classics = append(d.classics, c)
			}
		}
	}
	return d
}

func dailySample(row []dailyBook, filter string, n int, today int64) []dailyBook {
	var eligible []dailyBook
	seen := map[string]bool{}
	for _, b := range row {
		matches := filter == "all" || filter == "audio" && b.audio || b.printKind == filter
		if seen[b.work] || !matches {
			continue
		}
		seen[b.work] = true
		eligible = append(eligible, b)
	}
	if len(eligible) <= n {
		return eligible
	}
	start := int(today % int64(len(eligible)))
	out := make([]dailyBook, n)
	for i := range out {
		out[i] = eligible[(start+i)%len(eligible)]
	}
	return out
}

func (d dailySelection) picks(filter string, today int64) []dailyBook {
	var picked []dailyBook
	for _, section := range dailySections {
		picked = append(picked, dailySample(d.rows[section], filter, 2, today)...)
	}
	if len(picked) > 0 {
		picked = append(picked, dailySample(d.classics, filter, 3, today)...)
	}
	return picked
}

// Only send IDs already present in this viewer's discovery data. The owner
// can preview all formats without saving the draft or making a request.
func dailyCarousel(discovery M, catalogue []M, today int64) M {
	d := dailyCandidates(discovery, catalogue)
	out := M{}
	for _, filter := range []string{"all", "book", "manga", "bd", "audio"} {
		var ids []string
		seen := map[string]bool{}
		for _, b := range d.picks(filter, today) {
			if !seen[b.work] {
				ids = append(ids, b.id)
				seen[b.work] = true
			}
		}
		if len(ids) > 0 {
			out[filter] = ids
		}
	}
	return out
}
