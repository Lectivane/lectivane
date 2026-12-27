package core

import (
	"slices"
	"strings"
)

// Keep category charts separate from the general selection. Filter the
// complete ranking before taking 24, including when several feeds overlap.
func illustratedSections(raw map[string][]M, status M, register func(M)) M {
	out := M{}
	for _, kind := range []string{"manga", "bd"} {
		sections := M{}
		for _, id := range []string{"trending", "new", "rated", "sales"} {
			ids := []string{"illustrated", "sales", "hcTrending", "trending"}
			switch id {
			case "new":
				ids = []string{"illustrated", "hcNew", "sales"}
			case "rated":
				ids = []string{"hcRated", "rated"}
			case "sales":
				ids = []string{"illustrated", "sales"}
			}
			if kind == "manga" && id == "trending" {
				ids = append([]string{"alTop", "mdTop", "jkTop"}, ids...)
			}
			filtered := map[string][]M{}
			labels := []string{}
			used := []string{}
			for _, k := range ids {
				if !yes(obj(status[k])["active"]) {
					continue
				}
				for _, b := range raw[k] {
					if str(b, "preferred") == "audio" || genreKind(str(b, "genre")) != kind {
						continue
					}
					filtered[k] = append(filtered[k], b)
				}
				if len(filtered[k]) == 0 {
					continue
				}
				used = append(used, k)
				name := str(definitionsByID[feeds[k]], "name")
				if name != "" && !slices.Contains(labels, name) {
					labels = append(labels, name)
				}
			}
			rows := []M{}
			seen := map[string]bool{}
			for _, b := range sectionBooks(id, discoveryChoice{Feeds: used}, filtered) {
				key := workKey(b) + "|" + str(b, "seriesNumber")
				if seen[key] {
					continue
				}
				seen[key] = true
				register(b)
				rows = append(rows, M{"id": b["id"], "format": "book"})
				if len(rows) == 24 {
					break
				}
			}
			if len(rows) > 0 {
				label := strings.Join(labels, " · ")
				if id == "trending" {
					label += " · popularité et classements"
				}
				if id == "new" {
					label += " · parutions des classements"
				}
				sections[id] = M{"rows": rows, "label": label, "feeds": used}
			}
		}
		out[kind] = sections
	}
	return out
}
