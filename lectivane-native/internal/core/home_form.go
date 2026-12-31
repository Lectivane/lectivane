package core

import (
	"context"
	"html"
	"strconv"
	"strings"
)

// Build only the owner's controls. The current gallery, ranking and local
// catalogue are already in the browser and need no second lookup or transfer.
func (a *App) homeForm(ctx context.Context, u user) (M, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	required, err := a.loginRequired(ctx)
	if err != nil {
		return nil, err
	}
	var h homeSettings
	var ids string
	err = a.db.QueryRowContext(ctx, `SELECT enabled,source,provider,renewal,max_titles,local_ids,auto_art,url,problem,refreshed,openverse_retry,shuffle_local,
 (SELECT count(*) FROM highlight_art WHERE origin='feed') FROM highlight_feed WHERE id=1`).
		Scan(&h.enabled, &h.source, &h.provider, &h.mode, &h.limit, &ids, &h.auto, &h.url, &h.problem, &h.refreshed, &h.retry, &h.shuffle, &h.covers)
	if err != nil {
		return nil, err
	}
	h.ids = readLocalIDs(ids)
	h.key = str(a.config("highlightSearch"), "key") != ""
	h.loading = a.busy("highlight-feed")
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	p.homeAccess(required)
	p.featureControls(h)
	p.WriteString(`<div class="languageField">`)
	p.choose("summaryLanguage", "Langue des résumés", a.summaryLanguage(ctx), formOption{"fr", "Français en priorité"}, formOption{"edition", "Langue de l’édition"})
	p.note("Sur les fiches, Lectivane cherche une présentation en français dans les sources actives. Si elle manque, le texte d’origine reste disponible. La langue des livres et les téléchargements ne changent pas.")
	p.WriteString("</div>")
	return M{"html": p.String()}, nil
}

type homeSettings struct {
	enabled, auto, key, loading, shuffle bool
	source, provider, mode, url, problem string
	ids                                  []string
	limit, covers                        int
	refreshed, retry                     int64
}

func (p *panel) homeAccess(required bool) {
	p.WriteString(`<div class="accessSetting"><div class="accessHeading">`)
	p.glyph("Lock", 18)
	p.WriteString("<strong>" + p.label("Accès au site") + `</strong><a href="/connexion?apercu=1" target="_blank" rel="noopener">` + p.label("Aperçu") + " ")
	p.glyph("ExternalLink", 14)
	label := p.label("Exiger une connexion")
	p.WriteString(`</a></div><label><span>` + label + `<small id="accessHelp">` + p.label("Seuls les lecteurs connectés pourront voir l’accueil et effectuer des recherches.") + `</small></span><input type="checkbox" role="switch" name="requireLogin" aria-label="` + label + `" aria-describedby="accessHelp"`)
	if required {
		p.WriteString(" checked")
	}
	p.WriteString("></label></div>")
}

func (h homeSettings) selection() []string {
	ids := h.ids
	if len(ids) > 0 && h.source != "local" {
		// An unrelated chart can have a smaller limit than the saved selection.
		return ids
	}
	if len(ids) == 0 {
		for _, b := range defs.Catalogue {
			if str(b, "illustration") != "" {
				ids = append(ids, str(b, "id"))
			}
		}
	}
	return ids[:min(h.limit, len(ids))]
}

func (p *panel) featureControls(h homeSettings) {
	provider := h.provider
	if provider == "" {
		provider = h.source
		if !among(provider, "local", "gallery", "feed") {
			provider = "home"
		}
	}
	p.WriteString(`<section class="featureSettings" data-source="` + html.EscapeString(h.source) + `"><div class="accessSetting"><label for="showHighlights"><span><span class="accessHeading">`)
	p.glyph("Sparkles", 18)
	p.WriteString("<strong>" + p.label("À la une") + `</strong></span><small id="highlightHelp"></small></span><input type="checkbox" role="switch" id="showHighlights" name="showHighlights" aria-label="` + p.label("Afficher À la une") + `" aria-describedby="highlightHelp" aria-controls="highlightOptions"`)
	if h.enabled {
		p.WriteString(" checked")
	}
	p.WriteString(`></label></div><fieldset id="highlightOptions"`)
	if !h.enabled {
		p.WriteString(" disabled hidden")
	}
	p.WriteString(`><details class="featureDisclosure" open><summary>` + p.label("Source et fonds") + ` <span id="currentSource"></span></summary><div class="featureBody"><div class="featureFields">`)
	p.choose("highlightProvider", "Source des titres", provider, formOption{"local", "Illustrations Lectivane"}, formOption{"applebooks", "Apple Books France"}, formOption{"hardcover", "Hardcover"}, formOption{"openlibrary", "Open Library"}, formOption{"home", "Rubriques de l’accueil"}, formOption{"gallery", "Mes fonds personnalisés"}, formOption{"feed", "Liste externe"})
	p.WriteString(`<div id="localOrder" hidden>`)
	p.check("shuffleLocal", "Ordre aléatoire", h.shuffle)
	p.WriteString(`</div><label class="field" hidden>` + p.label("Maximum à afficher") + `<select name="highlightCount">`)
	for n := 1; n <= highlightLimit; n++ {
		s := strconv.Itoa(n)
		p.WriteString(`<option value="` + s + `"`)
		if n == h.limit {
			p.WriteString(" selected")
		}
		if n == 1 {
			p.WriteString(">" + s + p.label(" titre") + "</option>")
		} else {
			p.WriteString(">" + s + p.label(" titres") + "</option>")
		}
	}
	p.WriteString(`</select></label><div id="chartFields"></div>`)
	for _, key := range []string{"applebooks", "hardcover", "openlibrary", "home"} {
		p.chartTemplate(key)
	}
	p.WriteString(`<div id="renewal" hidden>`)
	p.choose("highlightMode", "Actualisation", h.mode, formOption{"daily", "Chaque jour"}, formOption{"manual", "À ma demande"})
	p.WriteString(`</div></div><input type="hidden" name="localSelection" value="` + html.EscapeString(encoded(h.selection())) + `"><input type="hidden" name="updateChart" value=""><div class="featureStatus"><span id="rankStatus" role="status"></span>`)
	p.button("refreshRanking", "Actualiser", "RefreshCw", "hidden")
	p.WriteString(`</div><small id="sourceHint"></small><div id="artChoices"></div><div id="autoArtwork" hidden>`)
	p.check("autoArt", "Rechercher un fond sur Openverse pour chaque titre", h.auto)
	p.note("Vos fonds personnalisés restent prioritaires. Sans panorama, les classements externes reprennent les couleurs de la jaquette. Si elle manque, un paysage prend le relais.")
	if h.retry > 0 {
		p.WriteString(`<small role="status" hidden data-retry="` + strconv.FormatInt(h.retry, 10) + `">` + p.label("Quota Openverse atteint. Prochain essai à partir du ") + "</small>")
	}
	p.WriteString(`</div><div id="artGallery" hidden></div>`)
	p.feedControls(h)
	p.WriteString("</div></details></fieldset></section>")
}

// Inert options make changing the provider instantaneous. Use the same
// eligibility rule as selectionOptions, including when a feed is added.
func (p *panel) chartTemplate(key string) {
	sources := map[string]string{"auto": "Automatique · tendances, nouveautés et classiques", "local": "Illustrations Lectivane", "gallery": "Uniquement les livres que je choisis", "trending": "Tendances du moment", "new": "Dernières nouveautés", "rated": "Les mieux notés", "sales": "Meilleures ventes en France", "audio": "Livres audio populaires", "requested": "Les plus demandés", "personal": "Selon les favoris du lecteur", "feed": "Liste fournie par un autre site"}
	order, label := "trending new rated audio sales", "Classement"
	switch key {
	case "applebooks":
		order = "sales new audio trending rated"
	case "home":
		order, label = "auto trending new rated audio sales requested personal", "Rubrique"
	}
	var items []formOption
	for id := range strings.FieldsSeq(order) {
		if _, ok := rankingChoice(key, id); ok || key == "home" {
			items = append(items, formOption{id, sources[id]})
		}
	}
	p.WriteString(`<template data-chart="` + key + `">`)
	p.choose("highlightSource", label, "", items...)
	p.WriteString("</template>")
}

func (p *panel) feedControls(h homeSettings) {
	p.WriteString(`<details id="artAdvanced"`)
	switch h.source {
	case "local":
		p.WriteString(" hidden")
	case "feed":
		p.WriteString(" open")
	}
	p.WriteString("><summary>" + p.label("Options avancées · fonds et flux externes") + "</summary><h4>Google Images</h4>")
	hint := "Coller la clé ici"
	if h.key {
		hint = "Clé enregistrée · vide pour conserver"
	}
	p.field("serpKey", "Clé SerpApi (facultative)", "password", "", `autocomplete="new-password" maxlength="160" placeholder="`+p.label(hint)+`"`)
	p.WriteString("<small>" + p.label("Pour Google Images, copiez votre clé depuis ") + `<a href="https://serpapi.com/manage-api-key" target="_blank" rel="noopener noreferrer">SerpApi</a>` + p.label(". Chaque recherche utilise votre quota. Wikimedia Commons fonctionne sans clé.") + "</small>")
	if h.key {
		p.check("clearKey", "Supprimer la clé enregistrée", false)
	}
	p.WriteString("<h4>" + p.label("Liste de livres d’un autre site") + "</h4>")
	p.note("Laissez cette adresse vide si vous n’avez pas de serveur qui fournit des livres avec leurs illustrations.")
	p.field("highlightURL", "Adresse du flux JSON", "url", h.url, `autocomplete="off" placeholder="https://exemple.fr/selection.json" maxlength="1000"`)
	p.WriteString("<details><summary>" + p.label("Exemple de flux") + `</summary><pre>{
  "items": [{
    "title": "Moby Dick",
    "author": "Herman Melville",
    "language": "fr",
    "format": "book",
    "background": "fonds/ocean.webp",
    "textless": true
  }]
}</pre>`)
	p.note("De 1 à 12 titres avec des panoramas sans texte hébergés sur le même serveur. Actualisation quotidienne.")
	p.WriteString("</details>")
	if h.url != "" && !among(h.source, "local", "gallery") {
		p.WriteString(`<div class="line"><span>` + p.label("À la une · ") + strconv.Itoa(h.covers) + p.label(" fond(s)") + "</span>")
		switch {
		case h.loading:
			p.note("En cours…")
		case h.refreshed > 0:
			p.WriteString(`<small data-refreshed="` + strconv.FormatInt(h.refreshed, 10) + `"></small>`)
		default:
			p.note("En attente")
		}
		p.WriteString("</div>")
		if h.problem != "" {
			p.WriteString(`<small class="danger">` + html.EscapeString(h.problem) + "</small>")
		}
	}
	p.WriteString("</details>")
}
