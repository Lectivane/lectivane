package core

import (
	"context"
	"html"
	"strings"
)

var manualSources = []formOption{
	{"web", "Web"}, {"irc", "IRC / XDCC"}, {"torrent", "Torrent"},
	{"usenet", "Usenet"}, {"webshare", "Webshare.cz"}, {"soulseek", "Soulseek"},
}

func (a *App) requestSource(ctx context.Context, u user, r M, p *panel, title string) (M, error) {
	id := `data-id="` + text(number(r["id"])) + `"`
	proposal := str(r, "proposal")
	if proposal != "" {
		p.proposedFile(r, id, proposal)
		v := offerView{lang: p.lang, request: number(r["id"]), approving: u.Admin == 1 || yes(r["managerReview"]), pending: r["status"] == "pending"}
		form := v.confirmation("proposal")
		p.WriteString(`<template data-offer-proposal data-heading="` + html.EscapeString(str(form, "heading")) + `">` + str(form, "html") + "</template>")
	}
	book := obj(r["book"])
	edition := obj(book[str(r, "format")+"Edition"])
	q := first(str(edition, "title"), str(book, "title"))
	p.WriteString(`<form data-form="releases" class="line" ` + id + `><input type="search" name="q" value="` + html.EscapeString(q) + `" aria-label="` + p.label("Recherche de fichiers") + `" maxlength="160" required>`)
	p.button("", "Rechercher", "Search", "")
	p.WriteString(`</form><div id="results"></div>`)
	// Only the instance administrator may enter an arbitrary URL. Managers
	// and readers get results bound to a short-lived search ticket.
	if u.Admin == 1 {
		rows, err := a.query(ctx, `SELECT id,json_extract(config,'$.enabled') AS enabled FROM services WHERE id IN ('web','irc','torrent','usenet','webshare','soulseek')`)
		if err != nil {
			return nil, err
		}
		configured := map[string]bool{}
		for _, row := range rows {
			if row["enabled"] != nil {
				configured[str(row, "id")] = yes(row["enabled"])
			}
		}
		p.manualDownload(r, id, configured)
	}
	return M{"title": interfaceText(p.lang, title), "html": p.String(), "pack": yes(r["canPickTorrent"]), "proposed": proposal != ""}, nil
}

func (p *panel) proposedFile(r M, id, proposal string) {
	p.WriteString(`<div class="service"><strong>` + p.label("Fichier proposé ·"))
	for _, source := range manualSources {
		if source.value == r["source"] {
			p.WriteString(" " + p.label(source.label))
			break
		}
	}
	p.WriteString("</strong>")
	if yes(r["distantProposal"]) {
		p.WriteString(`<small class="authorCaution">` + p.label("Correspondance éloignée · Vérifiez le titre, l’auteur et le tome.") + "</small>")
	}
	p.WriteString("<small>" + html.EscapeString(proposal) + "</small>")
	p.primary("acceptOffer", "Examiner ce fichier", "ChevronRight", id)
	p.WriteString("</div>")
}

func (p *panel) manualDownload(r M, id string, configured map[string]bool) {
	p.WriteString("<details><summary>" + p.label("Indiquer une source manuellement") + "</summary>")
	p.requestStart("start", r)
	p.choose("source", "Source", "web", manualSources...)
	p.WriteString(`<div id="manualSource"></div>`)
	submit := "Lancer le transfert"
	if r["status"] == "pending" {
		submit = "Approuver et lancer"
	}
	for _, source := range manualSources {
		key := source.value
		p.WriteString(`<template data-manual="` + key + `">`)
		on, known := configured[key]
		if !known {
			on = enabled(nil, key)
		}
		if def := definitionsByID[key]; def != nil && !on {
			p.button("service", interfaceText(p.lang, "Configurer")+" "+str(def, "name"), "Settings", `data-id="`+key+`"`)
		} else {
			p.sourceFields(key, str(r, "format"))
			p.button("", submit, "Download", "")
		}
		p.WriteString("</template>")
	}
	p.WriteString(`</form></details><div class="actions">`)
	if r["status"] == "pending" {
		p.button("approve", "Approuver sans lancer", "Check", id)
	}
	p.button("complete", "Déjà obtenu", "BookMarked", id)
	p.WriteString("</div>")
}

func (p *panel) sourceFields(source, format string) {
	switch source {
	case "web":
		p.field("url", "Adresse directe du fichier", "url", "", `required placeholder="https://…"`)
	case "webshare":
		p.field("ident", "Identifiant du fichier Webshare", "text", "", "required")
	case "torrent":
		p.field("url", "Lien magnet ou URL du torrent", "text", "", "required")
	case "usenet":
		p.field("url", "URL du fichier NZB", "url", "", "required")
	case "irc":
		p.field("pack", "Numéro de pack XDCC", "number", "", `required min="1"`)
	case "soulseek":
		p.field("username", "Utilisateur Soulseek", "text", "", "required")
		p.field("filename", "Chemin partagé exact", "text", "", "required")
		p.field("size", "Taille en octets", "number", "", `required min="1"`)
	}
	if source == "web" || source == "webshare" {
		choices := []formOption{{"", "Détection automatique"}}
		for _, ext := range transferExtensions[format] {
			choices = append(choices, formOption{ext, strings.ToUpper(ext)})
		}
		p.choose("ext", "Type de fichier", "", choices...)
	}
}
