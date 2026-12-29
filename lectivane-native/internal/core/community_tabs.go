package core

import (
	"html"
	"strings"
)

func cmData(id string) string { return `data-id="` + html.EscapeString(id) + `"` }
func cmTime(t any) string     { return `<time data-cm-date="` + text(number(t)) + `"></time>` }
func cmLabels(items ...string) string {
	var result []string
	for _, s := range items {
		if s != "" {
			result = append(result, s)
		}
	}
	return strings.Join(result, " · ")
}

func (p *panel) cmLine(title, hint, logo, glyph string) {
	p.WriteString(`<article class="cmEntry">`)
	if logo != "" {
		p.cmLogo(logo)
	}
	if glyph != "" {
		p.glyph(glyph, 18)
	}
	p.WriteString(`<div class="cmBody"><b>` + html.EscapeString(title) + "</b><small>" + hint + `</small></div><div class="cmActions">`)
}
func (p *panel) cmBlank(title, hint string) {
	p.WriteString(`<div class="cmBlank">`)
	p.glyph("BookOpen", 26)
	p.WriteString("<b>" + p.label(title) + "</b>")
	p.paragraph(hint)
	p.WriteString("</div>")
}
func (p *panel) cmHeading(title, hint string) {
	p.WriteString(`<section class="cmIntro"><div><h2>` + p.label(title) + "</h2>")
	p.paragraph(hint)
	p.WriteString("</div>")
}
func (v communityView) journal() string {
	p := panel{lang: v.lang}
	p.cmIntro("Activité récente", "Les 30 derniers changements de la communauté. Les identifiants de connexion et les habitudes de lecture restent privés.")
	p.WriteString(`<div class="cmRows">`)
	for _, event := range viewRows(v.c, "events") {
		hint := cmLabels(html.EscapeString(str(event, "name")), html.EscapeString(str(event, "subject")), cmTime(event["happened"]))
		p.cmLine(str(event, "action"), hint, "", "History")
		p.WriteString("</div></article>")
	}
	p.WriteString("</div>")
	return p.String()
}

func (v communityView) identities() string {
	p := panel{lang: v.lang}
	p.cmIntro("Comptes des lecteurs", "Chaque service vérifie ses propres identifiants. Le partage des livres se règle séparément dans Bibliothèques.")
	p.cmHeading("Plex", "Plex vérifie l’identité des lecteurs. Aucun média n’est partagé avec Lectivane.")
	p.cmAction("plex-start", "", "Associer un serveur Plex", "Plus", true)
	p.WriteString(`</section><div class="cmRows">`)
	requests := map[string][]M{}
	for _, r := range viewRows(v.c, "plexRequests") {
		key := str(r, "source")
		requests[key] = append(requests[key], r)
	}
	for _, s := range viewRows(v.c, "identities") {
		id, label := str(s, "id"), str(s, "label")
		approved := yes(s["approved"])
		p.WriteString(`<article class="cmEntry">`)
		p.cmLogo("plex")
		p.WriteString(`<div class="cmBody"><b>` + html.EscapeString(label) + " ")
		var hint string
		if approved {
			p.cmTag("Actif", "ok")
			hint = "Seul le responsable de ce serveur choisit les lecteurs autorisés."
			if v.uid == number(s["manager"]) {
				hint = "Importez les lecteurs autorisés. Ils se connecteront ensuite avec Plex, sans choisir de serveur."
			}
		} else if v.owner {
			p.cmTag("Votre accord est requis", "wait")
			hint = "Votre accord permettra au responsable de choisir les lecteurs de ce serveur."
		} else {
			p.cmTag("En attente du propriétaire", "wait")
			hint = "Le propriétaire de Lectivane doit autoriser ce serveur dans Communauté → Connexions des lecteurs → Plex."
		}
		p.WriteString("</b><small>" + p.label("Responsable") + " · " + html.EscapeString(str(v.admins[number(s["manager"])], "name")))
		if approved {
			count := number(s["readers"])
			unit := "lecteurs liés"
			if count == 1 {
				unit = "lecteur lié"
			}
			p.WriteString(" · " + text(count) + " " + p.label(unit))
		}
		p.WriteString("</small><small>" + p.label(hint) + `</small></div><div class="cmActions">`)
		if v.owner && !approved {
			p.cmAction("plex-approve", id, "Autoriser ce serveur", "Check", true)
		}
		if approved && v.uid == number(s["manager"]) {
			p.cmAction("plex-readers", id, "Choisir les lecteurs", "Users", false)
		}
		p.cmAction("plex-remove", id, "Retirer", "Trash2", false)
		p.WriteString("</div></article>")
		for _, r := range requests[id] {
			p.cmLine(str(r, "login"), html.EscapeString(label), "", "Users")
			attrs := cmData(id) + ` data-ticket="` + html.EscapeString(str(r, "id")) + `"`
			p.button("cm-plex-reject", "Refuser", "X", attrs)
			p.primary("cm-plex-accept", "Importer ce lecteur", "Check", attrs)
			p.WriteString("</div></article>")
		}
	}
	p.WriteString("</div>")
	p.cmHeading("Autres comptes", "Autorisez la connexion avec le compte existant du lecteur ou importez les profils de votre choix.")
	if v.owner {
		p.button("oidc", "OpenID Connect", "ShieldCheck", "")
	}
	p.WriteString(`</section><div class="cmRows">`)
	for _, s := range viewRows(v.root, "services") {
		if s["group"] == "Bibliothèques" && str(obj(s["config"]), "url") != "" {
			p.loginLine(s, "service")
		}
	}
	for _, s := range viewRows(v.c, "servers") {
		if number(s["manager"]) == v.uid && yes(s["approved"]) {
			p.loginLine(s, "cm-config")
		}
	}
	p.WriteString("</div>")
	return p.String()
}
func (p *panel) loginLine(s M, action string) {
	id := str(s, "id")
	provider := first(str(s, "provider"), id)
	if !supportsLogin(provider) {
		return
	}
	enabled := str(s, "directoryServer") != ""
	hint := "Connexion désactivée"
	if enabled {
		hint = "Connexion autorisée"
	}
	p.cmLine(first(str(s, "label"), str(s, "name")), p.label(hint), provider, "")
	if enabled {
		p.button("loadReaders", "Importer les lecteurs", "Users", cmData(id))
	}
	p.button(action, "Configurer", "Settings2", cmData(id))
	p.WriteString("</div></article>")
}

func copyRule(mode string) string {
	switch mode {
	case "off":
		return "Ne pas importer"
	case "ask":
		return "Me demander"
	case "auto":
		return "Automatique"
	default:
		return "Selon les réglages de la bibliothèque"
	}
}
func (v communityView) deliveries() string {
	p := panel{lang: v.lang}
	p.cmIntro("Mes règles d’import", "Choisissez comment copier les nouveaux livres de Lectivane dans vos bibliothèques. Seules les catégories autorisées sont proposées.")
	rows := viewRows(v.c, "reception")
	if len(rows) == 0 {
		p.cmBlank("Aucune destination active", "Configurez d’abord une destination d’import pour votre bibliothèque.")
	} else {
		p.WriteString(`<div class="cmRows">`)
		for _, r := range rows {
			id := str(r, "id")
			hint := p.label(copyRule(str(r, "mode")))
			if yes(r["notify"]) {
				hint += " · " + p.label("Notifications activées")
			}
			if yes(r["ownOnly"]) {
				hint += " · " + p.label("Uniquement mes demandes et celles de mes lecteurs importés")
			}
			p.cmLine(str(r, "label"), hint, connector(id), "")
			p.cmAction("reception", id, "Configurer", "Settings2", false)
			p.WriteString("</div></article>")
		}
		p.WriteString("</div>")
	}
	if reviews := viewRows(v.c, "fileReviews"); len(reviews) > 0 {
		p.WriteString("<h2>" + p.label("Accès aux fichiers") + `</h2><div class="cmRows">`)
		for _, r := range reviews {
			status, action := p.label("Accès demandé"), "Décider"
			if r["state"] == "allowed" {
				status, action = p.label("Jusqu’au ")+cmTime(r["expires"]), "Retirer l’accès"
			}
			hint := html.EscapeString(cmLabels(str(r, "author"), str(r, "label"), str(r, "name")))
			p.cmLine(str(r, "title"), cmLabels(hint, status), "", "")
			p.button("cm-grant", action, "ShieldCheck", cmData(str(r, "origin"))+` data-ticket="`+html.EscapeString(str(r, "id"))+`"`)
			p.WriteString("</div></article>")
		}
		p.WriteString("</div>")
	}
	p.cmHeading("Imports dans mes bibliothèques", "Vérifiez les livres proposés dans « À importer ». Pour choisir les catégories de chaque serveur, ouvrez Bibliothèques → Configurer les imports.")
	p.button("nav", "À importer", "Inbox", cmData("imports"))
	p.WriteString("</section>")
	return p.String()
}
