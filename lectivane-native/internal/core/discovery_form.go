package core

import (
	"context"
	"encoding/json"
	"html"
	"slices"
)

var discoveryNames = map[string]string{
	"recent": "Derniers ajouts", "trending": "Tendances du moment", "new": "Dernières nouveautés", "rated": "Les mieux notés", "audio": "Livres audio populaires", "sales": "Meilleures ventes en France", "personal": "Selon vos favoris", "requested": "Les plus demandés", "local": "Sélection Lectivane",
}
var feedProviders = map[string]string{"hardcover": "Hardcover", "applebooks": "Apple Books France", "openlibrary": "Open Library", "lectivane": "Lectivane", "mangadex": "MangaDex", "jikan": "Jikan", "anilist": "AniList"}

func (a *App) discoveryLayout(ctx context.Context, u user) ([]M, []M, error) {
	defaults, layout := defs.Layout, []M{}
	prefs, err := a.query(ctx, "SELECT owner,layout FROM discovery_layouts WHERE owner=0 OR owner=?", u.ID)
	for _, p := range prefs {
		var rows []M
		if json.Unmarshal([]byte(str(p, "layout")), &rows) == nil {
			if number(p["owner"]) == 0 {
				defaults = rows
			} else {
				layout = rows
			}
		}
	}
	defaults = recentLayout(defaults, u.ID != 0)
	if len(layout) == 0 {
		for _, row := range defaults {
			inherited := combine(row)
			delete(inherited, "source")
			delete(inherited, "libraries")
			layout = append(layout, inherited)
		}
	} else {
		layout = recentLayout(layout, u.ID != 0)
	}
	return defaults, layout, err
}

func discoveryOrigins(u user, configs map[string]M) []string {
	origins := []string{}
	if u.ID != 0 {
		origins = append(origins, "local")
		for _, key := range libraryKeys(configs) {
			if enabled(configs[key], key) {
				origins = append(origins, key)
			}
		}
	}
	return origins
}

// Opening the editor reads only preferences and service availability.
// It never loads ranking data or starts a provider refresh.
func (a *App) discoveryForm(ctx context.Context, u user, defaults bool) (M, error) {
	var controls string
	if defaults {
		h, err := a.homeForm(ctx, u)
		if err != nil {
			return nil, err
		}
		controls = str(h, "html")
	}
	standard, layout, err := a.discoveryLayout(ctx, u)
	if err != nil {
		return nil, err
	}
	rows, err := a.query(ctx, "SELECT id,config FROM services")
	if err != nil {
		return nil, err
	}
	configs := map[string]M{}
	for _, row := range rows {
		configs[str(row, "id")] = decode(row["config"])
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	if defaults {
		layout = standard
		p.WriteString(`<form data-form="discovery" data-scope="defaults">` + controls)
	} else {
		p.WriteString(`<form data-form="discovery" data-scope="preferences"><div class="languageField">`)
		language := "any"
		if u.ID != 0 {
			language = a.language(u.ID)
		}
		p.editionLanguage(language)
		p.note("Choisissez une langue pour ne voir que les éditions et les fichiers identifiés dans cette langue, traductions comprises. Les résultats sans langue connue sont écartés. Le nom du fichier peut servir d’indice.")
		p.WriteString("</div>")
	}
	p.WriteString("<div><h3>" + p.label("Rubriques de l’accueil") + "</h3>")
	if u.ID == 0 {
		p.note("Réglages conservés sur ce navigateur. Choisissez les rubriques, leur ordre et le nombre de titres.")
	} else {
		p.note("Choisissez une source par rubrique ou laissez Lectivane choisir parmi les sources actives. Si une source est indisponible, une autre prend le relais dans la langue choisie. Les rubriques sans source active sont masquées.")
	}
	p.WriteString(`</div><div class="layoutRows">`)
	for _, row := range layout {
		id := str(row, "id")
		if discoveryNames[id] == "" {
			continue
		}
		p.sectionOrder(id, row)
		if id == "recent" && u.ID != 0 {
			p.recentOptions(defaults, standard, row, discoveryOrigins(u, configs))
		} else {
			p.discoverySource(id, defaults, u.ID != 0, standard, row, configs)
		}
		p.WriteString("</div>")
	}
	p.WriteString(`</div><div class="actions discoverySave">`)
	p.button("resetDiscovery", "Réinitialiser", "RotateCcw", "")
	if defaults {
		p.button("", "Enregistrer par défaut", "Check", "")
	} else {
		p.save()
	}
	p.WriteString(`</div><div class="feedStatus" id="feedStatus"></div></form>`)
	return M{"html": p.String()}, nil
}

func (p *panel) sectionOrder(id string, row M) {
	name := p.label(discoveryNames[id])
	p.WriteString(`<div class="layoutRow" data-section="` + html.EscapeString(id) + `"><label class="check"><input type="checkbox"`)
	if yes(row["visible"]) {
		p.WriteString(" checked")
	}
	p.WriteString(`><span>` + name + `</span></label><select aria-label="` + p.label("Titres") + " · " + name + `">`)
	for _, n := range []int64{3, 6, 12, 18, 24} {
		p.layoutOption(text(n), text(n)+" "+p.label("titres"), number(row["count"]) == n, true)
	}
	p.WriteString("</select>")
	for _, v := range []formOption{{"moveUp", "Monter"}, {"moveDown", "Descendre"}} {
		p.WriteString(`<button type="button" class="iconBtn ` + v.value + `" data-action="` + v.value + `" aria-label="` + p.label(v.label) + " · " + name + `">`)
		p.glyph("ChevronDown", 18)
		p.WriteString("</button>")
	}
}

func (p *panel) layoutOption(value, label string, selected, active bool) {
	p.WriteString(`<option value="` + html.EscapeString(value) + `"`)
	if selected {
		p.WriteString(" selected")
	}
	if !active {
		p.WriteString(" disabled")
	}
	p.WriteString(">" + label + "</option>")
}

func (p *panel) discoverySource(id string, defaults, signed bool, standard []M, row M, configs map[string]M) {
	choices := discoveryChoices[id]
	active := func(c discoveryChoice) bool {
		return slices.ContainsFunc(c.Feeds, func(k string) bool { return k == "local" || enabled(configs[feeds[k]], feeds[k]) })
	}
	if !signed || len(choices) < 2 {
		name := ""
		if id == "requested" {
			name = p.label("Demandes des lecteurs")
		} else if len(choices) == 1 {
			name = feedProviders[choices[0].Source]
			if !active(choices[0]) {
				name += " · " + p.label("désactivé")
			}
		}
		if name != "" {
			p.WriteString(`<small class="fixedSource">`)
			p.glyph("Lock", 13)
			p.WriteString(" " + name + "</small>")
		}
		return
	}
	p.WriteString(`<label class="sectionSource"><span>` + p.label("Source") + `</span><select data-source aria-label="` + p.label("Source") + " · " + p.label(discoveryNames[id]) + `">`)
	source := str(row, "source")
	if !defaults {
		title := first(feedProviders[sourcePreference(standard, id)], p.label("Automatique"))
		p.layoutOption("", p.label("Serveur")+" · "+title, source == "", true)
	} else if source == "" {
		source = "auto"
	}
	p.layoutOption("auto", p.label("Automatique"), source == "auto", true)
	for _, choice := range choices {
		on := active(choice)
		title := feedProviders[choice.Source]
		if !on {
			title += " · " + p.label("désactivé")
		}
		p.layoutOption(choice.Source, title, source == choice.Source, on)
	}
	p.WriteString("</select></label>")
}

func (p *panel) recentOptions(defaults bool, standard []M, row M, origins []string) {
	selected, explicit := row["libraries"]
	checked := stringsOf(selected)
	mode := "all"
	if len(checked) > 0 {
		mode = "selection"
	} else if !defaults && !explicit {
		mode = ""
		for _, r := range standard {
			if r["id"] == "recent" {
				checked = stringsOf(r["libraries"])
			}
		}
	}
	p.WriteString(`<label class="sectionSource"><span>` + p.label("Bibliothèques") + `</span><select data-recent aria-label="` + p.label("Bibliothèques des derniers ajouts") + `">`)
	if !defaults {
		p.layoutOption("", p.label("Serveur")+" · ", mode == "", true)
	}
	p.layoutOption("all", p.label("Toutes les bibliothèques"), mode == "all", true)
	p.layoutOption("selection", p.label("Choisir les bibliothèques"), mode == "selection", true)
	p.WriteString(`</select></label><div class="recentChoices">`)
	seen := map[string]bool{}
	for _, origin := range append(origins, stringsOf(selected)...) {
		if seen[origin] {
			continue
		}
		seen[origin] = true
		p.WriteString(`<label class="check"><input type="checkbox" data-origin value="` + html.EscapeString(origin) + `"`)
		if slices.Contains(checked, origin) {
			p.WriteString(" checked")
		}
		p.WriteString(`><span></span></label>`)
	}
	p.WriteString(`</div><small class="fixedSource">` + p.label("Les titres les plus récemment ajoutés à Lectivane apparaissent en premier.") + "</small>")
}
