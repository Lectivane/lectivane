package core

import (
	"context"
	"encoding/xml"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Only dedicated collections qualify. Mixed shelves, folders named after a
// series, and partial paginations must not decide a category.
func shelfKind(title string) string {
	switch canonical(title) {
	case "manga", "mangas", "manhwa", "manhwas", "manhua", "manhuas":
		return "manga"
	case "bd", "bds", "bande dessinee", "bandes dessinees", "comics", "comic", "romans graphiques", "graphic novels":
		return "bd"
	}
	return ""
}
func hasArchive(b M) bool {
	for _, f := range asList(b["opdsFiles"]) {
		if among(str(obj(f), "ext"), "cbz", "cbr") {
			return true
		}
	}
	return false
}

// Each rule refers to a collection on one configured server, not a local
// path and never an arbitrary URL supplied by a browser.
func configureShelves(id string, c, old, input M) error {
	if !among(id, "grimmory", "bookorbit", "komga", "kavita", "jellyfin") {
		return nil
	}
	if unchanged(c, old, "url", "username") && old["shelfTypes"] != nil {
		c["shelfTypes"] = old["shelfTypes"]
	}
	v, provided := input["shelfTypes"]
	if !provided {
		return nil
	}
	values, ok := v.(M)
	if !ok || len(values) > 150 {
		return invalid
	}
	rules := M{}
	for key, value := range values {
		name := limit(obj(value)["name"], 150)
		kind := str(obj(value), "kind")
		if name == "" || (id == "komga" && !komgaKey.MatchString(key)) || (id == "jellyfin" && jellyKey(key) == "") || (!among(id, "komga", "jellyfin") && !numeric.MatchString(key)) || !among(kind, "auto", "book", "manga", "bd", "none") {
			return invalid
		}
		rules[key] = M{"name": name, "kind": kind}
	}
	c["shelfTypes"] = rules
	return nil
}
func libraryKind(c M, id, name string) string {
	choice := obj(obj(c["shelfTypes"])[id])
	if str(choice, "name") == name {
		switch str(choice, "kind") {
		case "manga", "bd", "book":
			return str(choice, "kind")
		case "none":
			return ""
		}
	}
	if c["detectShelves"] == false {
		return ""
	}
	return shelfKind(name)
}
func (a *App) opdsShelves(ctx context.Context, c M) ([]M, error) {
	root := str(c, "url") + "/api/v1/opds"
	data, _, e := request(ctx, a.client, root+"/libraries", credentials(c), nil)
	var nav atomFeed
	if e != nil || xml.Unmarshal(data, &nav) != nil {
		return nil, bad("Liste des bibliothèques OPDS indisponible.")
	}
	var choices []M
	for _, entry := range nav.Entries {
		for _, l := range entry.Links {
			if l.Rel != "subsection" {
				continue
			}
			u, e := url.Parse(sameOrigin(root, l.Href))
			if e != nil || !numeric.MatchString(u.Query().Get("libraryId")) {
				continue
			}
			if strings.TrimSuffix(strings.Split(u.String(), "?")[0], "/") != root+"/catalog" {
				continue
			}
			choices = append(choices, M{"id": u.Query().Get("libraryId"), "name": limit(entry.Title, 150), "hint": shelfKind(entry.Title)})
			break
		}
	}
	return choices, nil
}

func (a *App) detectArchiveShelves(parent context.Context, origin string, c M, books []M) {
	if !among(origin, "grimmory", "bookorbit") {
		return
	}
	explicit := false
	for _, rule := range obj(c["shelfTypes"]) {
		if among(str(obj(rule), "kind"), "book", "manga", "bd") {
			explicit = true
		}
	}
	if !explicit && c["detectShelves"] == false {
		return
	}
	candidates := map[string]M{}
	for _, b := range books {
		if (explicit || hasArchive(b)) && genreKind(str(b, "genre")) == "" && genreKind(str(b, "title")) == "" && numeric.MatchString(str(b, "readerId")) {
			candidates[str(b, "id")] = b
		}
	}
	if len(candidates) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	root := str(c, "url") + "/api/v1/opds"
	nav, e := a.opdsShelves(ctx, c)
	if e != nil {
		return
	}
	labels := map[string]string{}
	seen := map[string]bool{}
	for _, entry := range nav {
		lid, name := str(entry, "id"), str(entry, "name")
		kind := libraryKind(c, lid, name)
		if kind == "" {
			continue
		}
		current := root + "/catalog?libraryId=" + lid
		for current != "" {
			if seen[current] || len(seen) >= 500 {
				return
			}
			seen[current] = true
			data, _, e := request(ctx, a.client, current, credentials(c), nil)
			var page atomFeed
			if e != nil || xml.Unmarshal(data, &page) != nil {
				return
			}
			// An older server may ignore the libraryId query. Check the returned
			// collection itself, not just the URL that we requested.
			if !among(page.ID, "urn:booklore:library:"+lid, "urn:grimmory:library:"+lid, "urn:bookorbit:library:"+lid) || limit(page.Title, 150) != name {
				return
			}
			for _, item := range page.Entries {
				id := origin + ":" + digest(item.ID)
				if b := candidates[id]; b != nil && canonical(item.Title) == canonical(str(b, "title")) {
					if prev := labels[id]; prev != "" && prev != kind {
						labels[id] = "review"
					} else {
						labels[id] = kind
					}
				}
			}
			next := ""
			for _, n := range page.Links {
				if n.Rel != "next" {
					continue
				}
				next = sameOrigin(current, n.Href)
				v, err := url.Parse(next)
				if err != nil || v.Query().Get("libraryId") != lid || strings.Split(next, "?")[0] != root+"/catalog" {
					return
				}
			}
			current = next
		}
	}
	for id, kind := range labels {
		candidates[id]["archiveShelf"] = kind
	}
	if c["detectShelves"] != false {
		matchArchiveCopies(books)
	}
}

var unmarkedVolume = regexp.MustCompile(`^(.+?)\s+([0-9]{1,3})\s+[-–—]\s+([\pL .’'-]+)$`)
var writerInParens = regexp.MustCompile(`\(([\pL .’'-]+)\)`)

func writerKey(name string) string {
	parts := strings.Fields(canonical(name))
	if len(parts) < 2 || canonical(name) == "auteur inconnu" {
		return ""
	}
	slices.Sort(parts)
	return strings.Join(parts, " ")
}

// Match other copies within the same catalogue only. A single explicit label
// cannot classify the rest of a series. A different writer or volume vetoes it.
// This evidence is for browsing only and never grants file access.
func matchArchiveCopies(books []M) {
	exact := map[string][]M{}
	volumes := map[string]map[string][]M{}
	conflicts := map[string]bool{}
	kinds := map[string]string{}
	name := func(b M) string {
		title, _, _ := strings.Cut(str(b, "title"), "[")
		return canonical(title)
	}
	for _, b := range books {
		if !hasArchive(b) {
			continue
		}
		kind := first(str(b, "archiveShelf"), genreKind(str(b, "genre")), genreKind(str(b, "title")))
		if kind == "" {
			continue
		}
		id, pos := str(b, "seriesId"), str(b, "seriesNumber")
		if n := name(b); len(n) >= 10 {
			exact[n] = append(exact[n], b)
		}
		if id == "" || pos == "" {
			continue
		}
		if prev := kinds[id]; prev != "" && prev != kind {
			conflicts[id] = true
		}
		kinds[id] = kind
		if volumes[id] == nil {
			volumes[id] = map[string][]M{}
		}
		volumes[id][pos] = append(volumes[id][pos], b)
	}
	for _, b := range books {
		if !hasArchive(b) || str(b, "archiveShelf") != "" || genreKind(str(b, "genre")) != "" || genreKind(str(b, "title")) != "" {
			continue
		}
		id, pos := str(b, "seriesId"), str(b, "seriesNumber")
		byline := ""
		if id == "" && pos == "" {
			if match := unmarkedVolume.FindStringSubmatch(str(b, "title")); match != nil {
				byline = writerKey(match[3])
				if byline == "" {
					continue
				}
				id, pos = collectionID(match[1]), volumeNumber(match[2])
			}
		}
		if conflicts[id] {
			continue
		}
		refs := exact[name(b)]
		if len(volumes[id]) >= 2 && pos != "" {
			refs = volumes[id][pos]
		}
		found := ""
		for _, other := range refs {
			writer, ref := str(b, "author"), str(other, "author")
			if byline != "" {
				expected := writerKey(ref)
				if group := writerInParens.FindStringSubmatch(str(other, "title")); expected == "" && group != nil {
					expected = writerKey(group[1])
				}
				if expected != byline || writer != "Auteur inconnu" && writerKey(writer) != byline {
					found = ""
					break
				}
			}
			kind := first(str(other, "archiveShelf"), genreKind(str(other, "genre")), genreKind(str(other, "title")))
			if str(other, "seriesNumber") != pos || str(other, "seriesId") != id ||
				(writer != "Auteur inconnu" && ref != "Auteur inconnu" && !sameWriter(writer, ref)) ||
				(found != "" && kind != found) || !among(kind, "bd", "manga") {
				found = ""
				break
			}
			found = kind
		}
		if found != "" {
			b["archiveMatch"] = found
		}
	}
}
