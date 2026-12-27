package core

import (
	"slices"
	"sort"
	"time"
)

// A source is a real ranking, never a generic search relabelled as a chart.
var feedIDs = []string{"mdTop", "jkTop", "alTop", "illustrated", "trending", "rated", "hcTrending", "hcRated", "hcNew", "hcAudio", "sales", "audio"}
var feeds = map[string]string{
	"mdTop": "mangadex", "jkTop": "jikan", "alTop": "anilist", "illustrated": "applebooks",
	"trending": "openlibrary", "rated": "openlibrary", "sales": "applebooks", "audio": "applebooks",
	"hcTrending": "hardcover", "hcRated": "hardcover", "hcNew": "hardcover", "hcAudio": "hardcover",
}

type discoveryChoice struct {
	Source string   `json:"source"`
	Label  string   `json:"label"`
	Feeds  []string `json:"feeds"`
}

var discoveryChoices = map[string][]discoveryChoice{
	"trending": {
		{"openlibrary", "Open Library · tendances du jour", []string{"trending"}},
		{"hardcover", "Hardcover · tendances sur 7 jours · éditions en français", []string{"hcTrending"}},
		{"applebooks", "Apple Books France · en tête des classements livre et audio", []string{"sales", "audio"}},
	},
	"new": {
		{"applebooks", "Apple Books France · parutions récentes des classements", []string{"sales", "audio"}},
		{"hardcover", "Hardcover · parutions en français · œuvres avec au moins 15 avis", []string{"hcNew"}},
	},
	"rated": {
		{"openlibrary", "Open Library · au moins 100 avis", []string{"rated"}},
		{"hardcover", "Hardcover · au moins 100 avis · éditions en français", []string{"hcRated"}},
	},
	"audio": {
		{"applebooks", "Apple Books France · classement audio", []string{"audio"}},
		{"hardcover", "Hardcover · œuvres populaires disponibles en audio français", []string{"hcAudio"}},
	},
	"sales": {{"applebooks", "Apple Books France · livres numériques payants", []string{"sales"}}},
	"personal": {
		{"hardcover", "Hardcover · selon vos favoris", []string{"hcTrending", "hcRated", "hcNew", "hcAudio"}},
		{"applebooks", "Apple Books France · selon vos favoris", []string{"sales", "audio"}},
		{"openlibrary", "Open Library · selon vos favoris", []string{"trending", "rated"}},
		{"lectivane", "Catalogue intégré · selon vos favoris", []string{"local"}},
	},
}

func sourcePreference(layout []M, id string) string {
	for _, r := range layout {
		if str(r, "id") == id {
			return str(r, "source")
		}
	}
	return ""
}
func validSource(id, source string) bool {
	if source == "" || source == "auto" {
		return true
	}
	return slices.ContainsFunc(discoveryChoices[id], func(c discoveryChoice) bool { return c.Source == source })
}

func sectionBooks(id string, c discoveryChoice, raw map[string][]M) []M {
	result := []M{}
	// Interleave combined charts rather than filling the first 24 from just one.
	for i := 0; ; i++ {
		more := false
		for _, key := range c.Feeds {
			if i >= len(raw[key]) {
				continue
			}
			more = true
			b := raw[key][i]
			if id == "new" {
				if _, err := time.Parse(time.DateOnly, str(b, "published")); err != nil {
					continue
				}
			}
			if id == "rated" && float(b["rating"]) <= 0 {
				continue
			}
			result = append(result, b)
		}
		if !more {
			break
		}
	}
	if id == "new" {
		sort.SliceStable(result, func(i, j int) bool { return str(result[i], "published") > str(result[j], "published") })
	}
	return result
}

func chooseSections(layout, defaults, favorites []M, raw map[string][]M, status M) (map[string][]M, M) {
	sections := map[string][]M{}
	selected := M{}
	for id, choices := range discoveryChoices {
		pref := first(sourcePreference(layout, id), sourcePreference(defaults, id), "auto")
		order := slices.Clone(choices)
		sort.SliceStable(order, func(i, j int) bool { return order[i].Source == pref && order[j].Source != pref })
		if id == "personal" {
			all := append([]string{"local"}, feedIDs...)
			combined := discoveryChoice{"auto", "Auteurs et genres de vos favoris · toutes les sources actives", all}
			if pref == "auto" {
				order = []discoveryChoice{combined}
			} else {
				order = []discoveryChoice{order[0], combined}
			}
		}
		info := M{"choices": choices, "preferred": pref, "used": "", "label": "", "feeds": []string{}}
		selected[id] = info
		best := -1
		for _, choice := range order {
			active, fresh := false, false
			for _, k := range choice.Feeds {
				s := obj(status[k])
				if k == "local" || yes(s["active"]) {
					active = true
					if k == "local" || !yes(s["failed"]) && len(raw[k]) > 0 {
						fresh = true
					}
				}
			}
			if !active {
				continue
			}
			books := sectionBooks(id, choice, raw)
			if id == "personal" {
				books = recommend(favorites, books)
			}
			score := 0
			if len(books) > 0 {
				score = 1
				if fresh {
					score = 2
				}
			}
			if score > best {
				best = score
				sections[id] = books
				info["used"], info["label"], info["feeds"] = choice.Source, choice.Label, choice.Feeds
			}
			if score == 2 {
				break
			}
		}
		info["fallback"] = pref != "auto" && info["used"] != "" && info["used"] != pref
		if info["used"] == "" {
			info["label"] = "Aucune source compatible activée"
		}
	}
	return sections, selected
}
