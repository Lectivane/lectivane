package core

import (
	"context"
	"html"
)

func (a *App) accountForm(ctx context.Context, u user, id int64) (M, error) {
	owner := a.canManageInstance(u)
	if id <= 0 || !owner && (u.Role != "manager" || a.ownerID.Load() == 0 || id == u.ID) {
		return nil, forbidden
	}
	person, err := a.editableUser(ctx, u, id, owner)
	if err != nil {
		return nil, err
	}
	manual := yes(person["requestOnly"])
	rules := decode(person["rules"])
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	p.policyFields(person, rules, manual)
	if err := a.policyDestinations(ctx, u, &p, first(str(rules, "delivery"), "all")); err != nil {
		return nil, err
	}
	p.WriteString("</form>")
	profile := panel{lang: p.lang}
	profile.accountProfile(person, u.ID == id, !owner)
	out := M{"html": p.String(), "requestOnly": manual, "profile": profile.String()}
	if str(person, "directoryRole") == "" && !yes(person["oidcManaged"]) {
		libraries, e := a.readerLibraries(ctx)
		if e != nil {
			return nil, e
		}
		access := panel{lang: p.lang}
		access.readerSharing(rules)
		out["sharing"], out["sharedLibraries"] = access.String(), libraries
		if !owner {
			route := a.access(ctx, id)
			if route.manager == u.ID && route.privateReader() {
				torrent := panel{lang: p.lang}
				torrent.readerTorrent(route, rules)
				out["torrent"] = torrent.String()
			}
		}
	}
	if owner {
		out["account"] = accountSummary(person)
	}
	if err := a.accountOwnerFields(ctx, u, id, first(str(person, "libraryLogin"), str(person, "name")), p.lang, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (p *panel) glyph(name string, size int) {
	dim := text(size)
	version := ""
	if name == "Passkey" {
		version = "?v=2"
	}
	p.WriteString(`<svg class="icon" width="` + dim + `" height="` + dim + `" aria-hidden="true"><use href="/assets/icons.svg` + version + `#` + name + `"/></svg>`)
}

func (p *panel) approvals(rules M, manual, creating bool) {
	p.WriteString(`<div class="approvalFields">`)
	for _, f := range []struct{ id, name, glyph string }{
		{"book", "Livres numériques", "BookOpen"}, {"audio", "Livres audio", "Headphones"}, {"manga", "Mangas", "BookCopy"}, {"bd", "Bandes dessinées", "LayoutGrid"},
	} {
		key := f.id
		if creating {
			key += "Rule"
		}
		value := displayPermission(rules, f.id, manual)
		p.WriteString("<fieldset><legend>")
		p.glyph(f.glyph, 17)
		p.WriteString(" " + p.label(f.name) + "</legend><div>")
		for _, mode := range []struct{ id, name, glyph string }{
			{"request", "À valider", "Clock"}, {"auto", "Automatique", "CheckCheck"}, {"deny", "Bloqué", "Lock"},
		} {
			if manual && mode.id == "auto" {
				continue
			}
			p.WriteString(`<label class="mode-` + mode.id + `"><input type="radio" name="` + key + `" value="` + mode.id + `"`)
			if value == mode.id {
				p.WriteString(" checked")
			}
			p.WriteString("><span>")
			p.glyph(mode.glyph, 16)
			p.WriteString(p.label(mode.name) + "</span></label>")
		}
		p.WriteString("</div></fieldset>")
	}
	if manual {
		p.note("Le lecteur peut demander les formats autorisés. La sélection du fichier dépend des droits du groupe.")
	} else {
		p.note("Chaque type a sa propre autorisation. En mode automatique, seuls les fichiers fiables sont téléchargés. Un type bloqué reste visible dans le catalogue.")
	}
	p.WriteString("</div>")
}

func (p *panel) policyFields(person, rules M, manual bool) {
	p.WriteString(`<form data-form="policy" data-id="` + text(number(person["id"])) + `">`)
	p.approvals(rules, manual, false)
	p.check("shelf", "Autoriser l’étagère personnelle", rules["shelf"] != false)
	p.note("Le lecteur retrouve ses favoris et peut marquer ses livres « À lire » ou « Lus ». Lui seul voit ces listes. La désactivation conserve ses choix.")
	p.WriteString(`<div class="fieldGrid">`)
	p.choose("language", "Langue à privilégier", str(rules, "language"), formOption{"fr", "Français"}, formOption{"en", "Anglais"}, formOption{"de", "Allemand"}, formOption{"es", "Espagnol"}, formOption{"it", "Italien"}, formOption{"pt", "Portugais"}, formOption{"nl", "Néerlandais"}, formOption{"any", "Sans préférence"})
	p.field("daily", "Demandes sur 24 h, 0 pour illimité", "number", text(number(person["daily"])), `min="0" max="500"`)
	p.WriteString(`</div><details class="fileSources"`)
	if rules["torrent"] == "deny" || rules["distantResults"] == "confirm" {
		p.WriteString(" open")
	}
	p.WriteString("><summary><span><strong>" + p.label("Sources de téléchargement") + `</strong><small data-allowed-sources aria-live="polite"></small></span>`)
	p.glyph("ChevronDown", 17)
	p.WriteString("</summary>")
	if manual {
		p.paragraph("Ces sources limitent le choix du responsable pour les demandes de ce compte.")
	} else {
		p.paragraph("Cochez les sources où ce compte peut chercher et télécharger des fichiers. Les règles par format restent en vigueur.")
	}
	p.WriteString(`<div class="sourceTools"><button type="button" class="btn link" data-action="source-check" data-check="all">` + p.label("Tout cocher") + `</button><button type="button" class="btn link" data-action="source-check" data-check="none">` + p.label("Tout décocher") + `</button></div><div class="sourceChoices">`)
	for _, s := range []struct{ id, name, hint string }{
		{"web", "Web", "Liens de téléchargement direct"}, {"irc", "IRC / XDCC", "Fichiers envoyés par un robot IRC"},
		{"torrent", "Torrent", "Via qBittorrent ou Transmission"}, {"usenet", "Usenet", "Fichiers NZB via SABnzbd"},
		{"webshare", "Webshare.cz", "Fichiers hébergés sur Webshare.cz"}, {"soulseek", "Soulseek", "Partage entre utilisateurs"},
	} {
		value := "request"
		if rules[s.id] == "direct" {
			value = "direct"
		}
		p.WriteString(`<label><input type="checkbox" name="` + s.id + `" value="` + value + `"`)
		if rules[s.id] != "deny" {
			p.WriteString(" checked")
		}
		p.WriteString("><span>" + p.label(s.name))
		p.note(s.hint)
		p.WriteString("</span></label>")
	}
	p.WriteString(`</div><small data-source-effect role="status"></small>`)
	if !manual {
		p.WriteString(`<div class="sourceReview"`)
		if rules["torrent"] == "deny" && rules["usenet"] == "deny" {
			p.WriteString(" hidden")
		}
		p.WriteString(">")
		if yes(person["admin"]) {
			p.note("Les administrateurs peuvent examiner les résultats écartés de Prowlarr.")
		} else {
			p.choose("distantResults", "Si un fichier trouvé par Prowlarr semble différent du livre demandé", first(str(rules, "distantResults"), "inherit"), formOption{"inherit", "Règle commune de Lectivane"}, formOption{"allow", "Validation par un administrateur"}, formOption{"confirm", "Validation par le lecteur"}, formOption{"deny", "Masquer ce fichier"})
			p.note("Un titre, un auteur ou un tome différent peut signaler une autre édition. La confirmation du lecteur suffit uniquement pour un format en mode automatique.")
		}
		p.WriteString("</div>")
	}
	p.WriteString("</details>")
}

// The manager can propose a local target without seeing its configuration.
// Read activation for owned destinations only. Never return credentials.
func (a *App) policyDestinations(ctx context.Context, u user, p *panel, selected string) error {
	owner := a.canManageInstance(u)
	rows, err := a.query(ctx, `SELECT s.id,s.label,u.name,
 CASE WHEN s.manager=? THEN json_extract(d.config,'$.enabled') END AS enabled
 FROM community_servers s JOIN users u ON u.id=s.manager LEFT JOIN services d ON d.id='send'||s.id
 WHERE s.approved AND s.receive AND NOT s.retired AND s.provider<>'plex' AND (s.manager=? OR ?)
 ORDER BY s.label`, u.ID, u.ID, owner && a.ownerID.Load() > 0)
	if err != nil {
		return err
	}
	disabled := map[string]bool{}
	if owner {
		active, err := a.query(ctx, `SELECT id,json_extract(config,'$.enabled') AS enabled FROM services WHERE id LIKE 'send%'`)
		if err != nil {
			return err
		}
		for _, id := range defs.Targets {
			disabled[id] = true
		}
		for _, r := range active {
			if yes(r["enabled"]) {
				delete(disabled, str(r, "id")[4:])
			}
		}
	}
	p.WriteString(`<section class="copyPolicy"><label class="field">` + p.label("Après le téléchargement, qui peut recevoir une copie ?") + `<select name="delivery" aria-describedby="deliveryEffect">`)
	found := false
	option := func(id, label, mode string) {
		p.WriteString(`<option value="` + html.EscapeString(id) + `" data-mode="` + mode + `"`)
		if selected == id {
			p.WriteString(" selected")
			found = true
		}
		p.WriteString(">" + html.EscapeString(label) + "</option>")
	}
	option("all", interfaceText(p.lang, "Toutes les bibliothèques actives"), "all")
	option("none", interfaceText(p.lang, "Aucune bibliothèque"), "none")
	p.WriteString(`<optgroup label="` + p.label("Bibliothèques principales") + `">`)
	for _, id := range defs.Targets {
		mode := "single"
		if disabled[id] {
			mode = "inactive"
		}
		option(id, str(definitionsByID[id], "name"), mode)
	}
	p.WriteString("</optgroup>")
	if len(rows) > 0 {
		p.WriteString(`<optgroup label="` + p.label("Bibliothèques de la communauté") + `">`)
		for _, r := range rows {
			mode := "inactive"
			if yes(r["enabled"]) {
				mode = "single"
			}
			option(str(r, "id"), str(r, "label")+" · "+str(r, "name"), mode)
		}
		p.WriteString("</optgroup>")
	}
	if !found {
		option(selected, interfaceText(p.lang, "Destination précédente indisponible"), "missing")
	}
	p.WriteString(`</select></label><small id="deliveryEffect" role="status"></small></section>`)
	return nil
}
