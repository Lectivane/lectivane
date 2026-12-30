package core

import (
	"html"
	"slices"
	"strings"
)

// Never expose a section or offer a scenario independently of the fields
// authorized by accountForm. Older clients still consume those fragments.
type accountPane struct{ id, label, glyph, body string }

func accountCenter(lang string, id int64, owner bool, fields M) M {
	p := panel{lang: lang}
	sections := []accountPane{
		{"home", "Vue d’ensemble", "LayoutGrid", ""},
		{"profile", "Compte et rôle", "UserRound", str(fields, "profile")},
	}
	if fields["sharing"] != nil {
		sections = append(sections, accountPane{"access", "Accès aux livres", "LibraryBig", str(fields, "sharing")})
	}
	sections = append(sections, accountPane{"requests", "Demandes", "BookOpen", str(fields, "torrent") + str(fields, "html")})
	grant := owner && fields["deposit"] != nil
	admin := owner && fields["administration"] != nil
	if grant {
		sections = append(sections, accountPane{"deposit", "Dépôt dans Lectivane", "BookPlus", str(fields, "deposit")})
	}
	if admin {
		sections = append(sections, accountPane{"libraries", "Bibliothèques", "Library", str(fields, "libraries")}, accountPane{"admin", "Administration", "ShieldCheck", str(fields, "administration")})
	}
	p.WriteString(`<div class="acBody"><nav class="acNav" aria-label="` + p.label("Gestion du compte") + `">`)
	for _, tab := range sections {
		p.WriteString(`<button type="button" data-open="` + tab.id + `" aria-controls="ac-` + tab.id + `">`)
		p.glyph(tab.glyph, 18)
		p.WriteString(p.label(tab.label) + "</button>")
	}
	p.WriteString(`</nav><div class="acMain">`)
	for _, tab := range sections {
		p.WriteString(`<section id="ac-` + tab.id + `" data-pane="` + tab.id + `" hidden><h3 tabindex="-1">` + p.label(tab.label) + "</h3>")
		if tab.id == "home" {
			p.accountShortcuts(sections[1:])
		} else {
			p.WriteString(tab.body)
		}
		p.WriteString("</section>")
	}
	out := M{"requestOnly": fields["requestOnly"], "deposit": grant, "administration": admin}
	if owner {
		out["account"] = fields["account"]
	}
	if grant {
		out["depositKinds"] = fields["depositKinds"]
	}
	var rows []M
	if admin {
		rows, _ = fields["libraryRows"].([]M)
		out["libraryRows"] = rows
	}
	p.accountScenarios(id, owner, grant, rows, fields)
	p.WriteString(`<section data-pane="review" hidden><h3 tabindex="-1">` + p.label("Vérifier les modifications") + `</h3><div class="acDiff"></div></section><section data-pane="discard" hidden><h3 tabindex="-1">` + p.label("Abandonner les modifications ?") + "</h3>")
	p.paragraph("Les modifications de toutes les rubriques seront perdues.")
	p.WriteString(`</section></div></div><footer class="acBar"><span role="status"></span><button type="button" class="btn" data-cancel></button><button type="button" class="btn primary" data-next></button></footer>`)
	out["html"] = p.String()
	return out
}

func (p *panel) accountShortcuts(sections []accountPane) {
	p.WriteString(`<div class="acRows">`)
	for _, tab := range sections {
		p.WriteString(`<button type="button" class="acRow" data-open="` + tab.id + `"><span class="acMark">`)
		p.glyph(tab.glyph, 19)
		p.WriteString(`</span><span>` + p.label(tab.label) + `<small></small></span>`)
		p.glyph("ChevronRight", 17)
		p.WriteString("</button>")
	}
	p.WriteString("</div>")
}

func (p *panel) accountScenarios(id int64, owner, grant bool, rows []M, fields M) {
	p.WriteString(`<section data-pane="test" hidden><h3 tabindex="-1">` + p.label("Tester les droits") + "</h3>")
	p.note("Aperçu des réglages en cours. Les quotas et la disponibilité des sources restent à vérifier. Aucun transfert ne sera lancé.")
	p.WriteString(`<label class="field">` + p.label("Action à tester") + `<select name="scenario">`)
	option := func(key, label string) {
		p.WriteString(`<option value="` + html.EscapeString(key) + `">` + label + "</option>")
	}
	for _, kind := range []formOption{{"book", "Livre"}, {"audio", "Livre audio"}, {"manga", "Manga"}, {"bd", "BD"}} {
		option(kind.value, p.label("Demande")+" · "+p.label(kind.label))
	}
	libraries, _ := fields["sharedLibraries"].([]M)
	if len(libraries) > 0 {
		for _, k := range sharedKinds {
			option("shared-"+k.value, p.label("Accès aux livres")+" · "+p.label(k.label))
		}
	}
	if fields["torrent"] != nil {
		for _, k := range sharedKinds {
			option("torrent-"+k.value, p.label("Téléchargement par torrent")+" · "+p.label(k.label))
		}
	}
	option("shelf", p.label("Étagère personnelle"))
	for _, lib := range rows {
		if yes(lib["approved"]) && slices.Contains(defs.Targets, str(lib, "provider")) {
			option("lib-"+str(lib, "id"), strings.ReplaceAll(p.label("Copier les livres dans {nom}"), "{nom}", html.EscapeString(str(lib, "label"))))
		}
	}
	if grant {
		for _, ext := range depositExtensions {
			option("ext-"+ext, p.label("Dépôt de livres")+" · "+strings.ToUpper(ext))
		}
	}
	p.WriteString(`</select></label><div class="acResult" role="status"></div>`)
	if len(libraries) > 0 {
		p.sharingPreview(libraries)
	}
	if owner {
		p.WriteString(`<div class="acSeparate">`)
		p.button("simulate", "Simuler un parcours", "ArrowRight", `data-id="`+text(id)+`"`)
		p.WriteString("<small hidden>" + p.label("Enregistrez ou annulez vos modifications avant de continuer.") + "</small></div>")
	}
	p.WriteString("</section>")
}
