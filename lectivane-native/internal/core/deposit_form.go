package core

import (
	"context"
	"strings"
)

// A single request loads the drafts and their editor. Render the fields once
// per dialog, independent of the number of books in the batch.
func (a *App) depositForm(ctx context.Context, u user) (M, error) {
	rights, e := a.depositRights(ctx, a.db, u)
	if e != nil {
		return nil, e
	}
	drafts, e := a.draftsFor(ctx, u, rights)
	if e != nil {
		return nil, e
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	p.depositWorkspace(rights, a.cfg.Offline)
	p.depositEditor()
	p.WriteString("</section>")
	return M{"html": p.String(), "rights": rights, "drafts": drafts, "maxBytes": maxBytes()}, nil
}

func (p *panel) depositButton(action, label, glyph, class string) {
	p.WriteString(`<button type="button" class="btn ` + class + `" data-deposit="` + action + `">`)
	p.glyph(glyph, 16)
	p.WriteString(p.label(label) + "</button>")
}

func (p *panel) depositWorkspace(rights map[string][]string, offline bool) {
	var extensions, accept []string
	for _, ext := range depositExtensions {
		if len(rights[ext]) != 0 {
			extensions = append(extensions, strings.ToUpper(ext))
			accept = append(accept, "."+ext)
		}
	}
	p.WriteString(`<section class="deposits"><fieldset class="depWork"><div class="depDrop">`)
	p.glyph("BookPlus", 30)
	p.WriteString("<div><b>" + p.label("Glissez vos livres ici") + "</b><small>" + strings.Join(extensions, " · ") + ` · <span data-dep-limit></span> ` + p.label("par fichier") + "</small></div>")
	p.depositButton("browse", "Choisir des fichiers", "Plus", "primary")
	p.WriteString(`<input type="file" accept="` + strings.Join(accept, ",") + `" hidden multiple></div><small>`)
	hint := "Les sources actives peuvent recevoir le titre, l’auteur ou l’ISBN pour retrouver la fiche."
	if offline {
		hint = "Mode hors ligne. Seules les métadonnées intégrées et les fiches en cache sont utilisées."
	}
	p.WriteString(p.label(hint) + " " + p.label("Sans confirmation, les fichiers sont supprimés après 24 h. Une fois confirmés, ils rejoignent Lectivane et peuvent être transmis aux bibliothèques selon leurs réglages."))
	p.WriteString(`</small><div class="depResult" role="status"></div><div class="depErrors" role="alert"></div><div class="depList"></div>
 <div class="depBar" hidden><label class="check"><input type="checkbox" data-dep-all> ` + p.label("Tout sélectionner") + "</label>")
	p.depositButton("batch", "Importer la sélection", "Check", "primary")
	p.WriteString(`</div></fieldset><div class="depProgress" role="status"></div>`)
}

func (p *panel) depositEditor() {
	p.WriteString(`<template data-editor><div class="depEdit"><div class="depFull">`)
	p.choose("edition", "Fiche proposée", "-1", formOption{"-1", "Informations du fichier"})
	p.WriteString("</div>")
	line := func(key, label string) {
		p.field(key, label, "text", "", `maxlength="`+text(depositLimits[key])+`"`)
	}
	line("title", "Titre")
	line("author", "Auteur")
	p.choose("kind", "Catégorie", "", formOption{"", "Choisir une catégorie"})
	line("isbn", "ISBN")
	p.WriteString(`<div class="depFull">`)
	p.depositButton("lookup", "Rechercher la fiche", "Search", "link")
	p.WriteString("</div>")
	line("seriesName", "Série")
	line("seriesNumber", "Tome")
	line("publisher", "Éditeur")
	line("year", "Parution")
	line("language", "Langue")
	line("genre", "Genre")
	line("pages", "Pages")
	p.choose("picture", "Jaquette", "", formOption{"", "Sans jaquette"})
	p.WriteString(`<label class="field depFull">` + p.label("Résumé") + `<textarea name="description" rows="4" maxlength="` + text(depositLimits["description"]) + `"></textarea></label></div></template>`)
}
