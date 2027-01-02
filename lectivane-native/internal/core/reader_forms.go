package core

import (
	"context"
	"html"
)

func (p *panel) recommendationBadge() {
	p.WriteString(` <span class="lvRecommended">` + p.label("Recommandé") + "</span>")
}

func (p *panel) readerOption(name, value, current, label, hint string, recommended bool) {
	p.WriteString(`<label class="raChoice"><input type="radio" name="` + name + `" value="` + value + `"`)
	if current == value {
		p.WriteString(" checked")
	}
	p.WriteString("><span><b>" + p.label(label))
	if recommended {
		p.recommendationBadge()
	}
	p.WriteString("</b><small>" + p.label(hint) + "</small></span></label>")
}

func (p *panel) readerKinds(rules M) {
	p.WriteString(`<fieldset class="raKinds"><legend>` + p.label("Catégories autorisées") + "</legend><div>")
	for i, k := range sharedKinds {
		key := sharedKey(k.value)
		p.WriteString(`<label><input type="checkbox" name="` + key + `" data-kind="` + k.value + `"`)
		if rules[key] != false {
			p.WriteString(" checked")
		}
		p.WriteString(">")
		p.glyph([]string{"BookOpen", "Headphones", "BookCopy", "LayoutGrid"}[i], 17)
		p.WriteString(p.label(k.label) + "</label>")
	}
	p.WriteString("</div></fieldset>")
}

func (p *panel) readerSharing(rules M) {
	mode := first(str(rules, "sharing"), "library")
	p.WriteString(`<fieldset class="raChoices"><legend>` + p.label("Bibliothèques partagées") + "</legend>")
	p.readerOption("sharing", "library", mode, "Selon la bibliothèque", "Téléchargement direct si la bibliothèque le permet, sur demande si elle exige un accord.", true)
	p.readerOption("sharing", "catalog", mode, "Consultation seule", "Le lecteur voit les fiches sans pouvoir récupérer les fichiers partagés.", false)
	p.readerKinds(rules)
	p.WriteString("</fieldset>")
	p.note("Les catégories bloquées dans « Demandes » restent bloquées. Les bibliothèques gardent leurs propres règles.")
}

func (p *panel) profileChoices(profile M, importing bool) {
	mode := "library"
	if profile["sharing"] == "catalog" {
		mode = "catalog"
	} else if sharedException(profile) {
		mode = "custom"
	}
	p.WriteString(`<fieldset class="raChoices raProfiles"><legend>` + p.label("Profil à appliquer") + "</legend>")
	hint := "Accès selon chaque bibliothèque. Les demandes de nouveaux livres restent à valider."
	if !importing {
		hint = "Les droits de demande et de téléchargement par torrent restent inchangés."
	}
	p.readerOption("importProfile", "library", mode, "Lecteur autonome", hint, true)
	p.readerOption("importProfile", "catalog", mode, "Lecteur restreint", "Le lecteur voit les fiches sans pouvoir récupérer les fichiers partagés.", false)
	p.readerOption("importProfile", "custom", mode, "Personnalisé", "Choisissez les catégories accessibles pour ce groupe.", false)
	p.readerKinds(profile)
	p.WriteString("</fieldset>")
	if importing {
		p.check("rememberProfile", "Conserver ce profil pour les prochains imports de ce serveur", len(profile) > 0)
	}
}

func (p *panel) readerGroupForm() {
	p.WriteString(`<div class="raGroup"><div data-pick><div class="fieldGrid">`)
	p.field("findReader", "Rechercher un utilisateur", "search", "", "")
	p.choose("groupOrigin", "Filtrer par origine", "", formOption{"", "Toutes les origines"})
	p.WriteString("</div>")
	p.check("groupAll", "Sélectionner les comptes visibles", false)
	p.WriteString(`<div class="raList" data-members></div>`)
	p.profileChoices(nil, false)
	p.check("preserve", "Conserver les exceptions individuelles", true)
	p.WriteString(`</div><div data-preview hidden><h3 tabindex="-1">` + p.label("Aperçu des changements") + `</h3><div class="raList" data-diff></div></div><div class="raFoot"><small role="status"></small><button type="button" class="btn" data-back hidden>` + p.label("Retour") + `</button><button type="button" class="btn primary" data-apply></button></div></div>`)
}

func (p *panel) servicePair(client M) {
	id, name := "torrent", "qBittorrent"
	if torrentClient(client) == "transmission" {
		id, name = "transmission", "Transmission"
	}
	p.WriteString(`<div class="raServices"><span data-provider-logo="prowlarr"></span>Prowlarr`)
	p.glyph("ArrowRight", 16)
	p.WriteString(`<span data-provider-logo="` + id + `"></span>` + name + "</div>")
}

func (p *panel) readerTorrent(route downloadScope, rules M) {
	mode := "request"
	if rules["torrent"] == "deny" {
		mode = "deny"
	} else if route.autoReader() {
		mode = "auto"
	}
	p.WriteString(`<fieldset class="raChoices" data-torrent-route="` + text(route.manager) + `" data-revision="` + text(route.revision) + `"><legend>` + p.label("Téléchargement par torrent") + "</legend>")
	p.servicePair(route.clientConfig)
	p.readerOption("readerTorrent", "deny", mode, "Désactivé", "Aucun torrent pour ce lecteur.", false)
	p.readerOption("readerTorrent", "request", mode, "À valider", "Vous choisissez le fichier pour chaque demande.", true)
	if route.mayDelegate {
		p.readerOption("readerTorrent", "auto", mode, "Automatique si le livre correspond", "Une seule édition fiable peut démarrer dans les limites du groupe. En cas de doute, vous validez.", false)
	} else {
		p.note("Le propriétaire peut autoriser le mode automatique dans les plafonds du groupe.")
	}
	p.WriteString("</fieldset>")
}

// Use only the visible catalogues and their file policy, never credentials,
// endpoints, reader grants on individual books or unapproved servers.
func (a *App) readerLibraries(ctx context.Context) ([]M, error) {
	rows, err := a.query(ctx, `SELECT v.id,v.config,coalesce(s.label,'') AS label FROM services v
 LEFT JOIN community_servers s ON s.id=v.id
 WHERE s.id IS NULL OR (s.approved=1 AND s.retired=0) ORDER BY s.label,v.id`)
	if err != nil {
		return nil, err
	}
	list := []M{{"name": "Lectivane", "provider": "local", "direct": a.ownerID.Load() != 0 && yes(a.config("communityLocal")["shareFiles"])}}
	for _, row := range rows {
		id := str(row, "id")
		if !libraryID(id) || namedServer(id) && str(row, "label") == "" {
			continue
		}
		c := decode(row["config"])
		if !enabled(c, id) {
			continue
		}
		list = append(list, M{"name": first(str(row, "label"), libraryName(id, c)), "provider": connector(id), "direct": yes(c["shareFiles"]), "ask": namedServer(id) && yes(c["askFiles"])})
	}
	return list, nil
}

func (p *panel) sharingPreview(libraries []M) {
	p.WriteString(`<div class="raPreview" hidden>`)
	for _, lib := range libraries {
		mode, label, reason := "catalog", "Fiches seules", "La bibliothèque partage uniquement les fiches."
		if yes(lib["direct"]) {
			mode, label, reason = "direct", "Accès direct", "La bibliothèque autorise le téléchargement."
		} else if yes(lib["ask"]) {
			mode, label, reason = "ask", "Sur demande", "Accès pendant 7 jours après accord."
		}
		p.WriteString(`<div data-rule="` + mode + `"><span data-provider-logo="` + html.EscapeString(str(lib, "provider")) + `"></span><b>` + html.EscapeString(str(lib, "name")) + `</b><strong>` + p.label(label) + `</strong><small>` + p.label(reason) + `</small></div>`)
	}
	p.WriteString("</div>")
}
