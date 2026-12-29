package core

import (
	"context"
	"html"
)

// Called only after the form itself is authorized. The optional fragment
// travels with the fields, never on a second request or in the reader state.
func (a *App) attachGuide(ctx context.Context, u user, path []string, form M) error {
	if u.Admin != 1 && u.Role != "manager" {
		return nil
	}
	setup := len(path) == 2 && (path[0] == "torrent" || definitionsByID[connector(path[1])] != nil || among(path[1], "smtp", "oidc", "webhook"))
	importing := len(path) == 3 && path[1] == "destination"
	newServer := len(path) == 4 && path[1] == "space" && path[2] == "new"
	if !setup && !importing && !newServer {
		return nil
	}
	lang := a.interfaceLanguage(ctx, u)
	bundle, err := guidesFor(u, lang)
	if err != nil {
		return err
	}
	guides := bundle.guides
	p := panel{lang: lang}
	switch {
	case path[0] == "torrent":
		p.torrentForm(form, guides)
		form["html"] = p.String()
		delete(form, "qbittorrent")
		delete(form, "transmission")
		return nil
	case newServer:
		// Switching providers in the open dialog must work without network I/O.
		hints := M{}
		for id, advice := range guides.Libraries {
			box := panel{lang: lang}
			box.libraryGuide(id, advice, true)
			hints[id] = box.String()
		}
		form["providerGuides"] = hints
		return nil
	case importing:
		p.serviceGuide(guides.Imports[path[2]])
	default:
		id := connector(path[1])
		if advice, ok := guides.Libraries[id]; ok {
			p.libraryGuide(id, advice, namedServer(path[1]))
		} else {
			p.serviceGuide(guides.Services[id])
		}
	}
	if p.Len() > 0 {
		form["guide"] = p.String()
	}
	return nil
}

func (p *panel) guideLink(url, label string) {
	if !guideLink(url) {
		p.WriteString(html.EscapeString(label))
		return
	}
	p.WriteString(`<a href="` + html.EscapeString(url) + `" target="_blank" rel="noopener noreferrer">` + html.EscapeString(label))
	p.glyph("ExternalLink", 13)
	p.WriteString("</a>")
}

func (p *panel) serviceGuide(g serviceAdvice) {
	if g.Title == "" {
		return
	}
	p.WriteString(`<details class="connectionGuide"`)
	if g.Open {
		p.WriteString(" open")
	}
	p.WriteString("><summary>")
	p.glyph("CircleHelp", 17)
	p.WriteString(html.EscapeString(g.Title) + "</summary><ol>")
	for _, step := range g.Steps {
		p.WriteString("<li>")
		for _, part := range step {
			switch {
			case part.URL != "":
				p.guideLink(part.URL, part.Text)
			case part.Tag == "code" || part.Tag == "b":
				p.WriteString("<" + part.Tag + ">" + html.EscapeString(part.Text) + "</" + part.Tag + ">")
			default:
				p.WriteString(html.EscapeString(part.Text))
			}
		}
		p.WriteString("</li>")
	}
	p.WriteString("</ol></details>")
}

func (p *panel) libraryGuide(id string, g libraryAdvice, community bool) {
	row := func(title, body string) {
		p.WriteString("<div><dt>" + p.label(title) + "</dt><dd>" + html.EscapeString(body) + "</dd></div>")
	}
	heading := "Compte dédié conseillé"
	if id == "lectivane" {
		heading = "Clé de partage"
	}
	p.WriteString(`<details class="connectionGuide libraryAccountGuide" data-library-guide="` + html.EscapeString(id) + `"><summary>`)
	p.glyph("ShieldCheck", 18)
	p.WriteString("<span>" + p.label(heading) + " · " + html.EscapeString(g.Name) + "<small>" + html.EscapeString(g.Summary) + "</small></span></summary><dl>")
	row("Catalogue", g.Catalogue)
	row("Accès à saisir", g.Credentials)
	row("Téléchargement", g.Files)
	if g.Directory != "" {
		sharing := "Pour partager avec tous les lecteurs autorisés, cochez « Autoriser les lecteurs à récupérer les fichiers »."
		if community {
			sharing = "Pour partager avec tous les lecteurs autorisés, choisissez « Télécharger directement ». Avec « Télécharger sur demande », chaque accès doit être approuvé."
		}
		row("Dans Lectivane", interfaceText(p.lang, sharing))
	}
	if g.Receive != "" {
		row("Recevoir des livres", g.Receive)
	}
	if g.Directory != "" {
		row("Importer les lecteurs", g.Directory+" "+interfaceText(p.lang, "Cochez uniquement les personnes à ajouter. Un compte réservé à la synchronisation des livres n’a pas besoin de profil lecteur."))
	} else {
		row("Limites", interfaceText(p.lang, "Ce connecteur ne propose ni copie vers le serveur, ni import de lecteurs."))
	}
	p.WriteString("</dl>")
	p.guideLink(g.Docs, interfaceText(p.lang, "Documentation")+" · "+g.Name)
	p.WriteString("</details>")
}

// The inactive controls stay in a template so that no password belonging
// to the other client can be submitted. The browser swaps the two drafts.
func (p *panel) torrentForm(profiles M, g connectionGuides) {
	current, other := "qbittorrent", "transmission"
	if profiles["client"] == "transmission" {
		current, other = other, current
	}
	fields := func(client string) {
		key := "torrent"
		if client == "transmission" {
			key = client
		}
		p.serviceGuide(g.Services[key])
		p.WriteString(str(profiles, client))
	}
	p.WriteString(`<form data-form="torrent">`)
	p.check("enabled", "Activer les téléchargements par torrent", yes(profiles["enabled"]))
	p.choose("client", "Client pour les nouveaux torrents", current, formOption{"qbittorrent", "qBittorrent"}, formOption{"transmission", "Transmission"})
	p.note("Chaque client garde ses réglages. Les transferts en cours restent suivis dans leur client d’origine.")
	p.WriteString(`<div class="torrentFields" data-client-fields>`)
	fields(current)
	p.WriteString("</div><template>")
	fields(other)
	p.WriteString(`</template><div id="testResult" role="status"></div><div class="actions">`)
	p.button("testConnection", "Tester la connexion", "Radio", "")
	p.save()
	p.WriteString("</div></form>")
}
