package core

import (
	"html"
	"slices"
	"strings"
)

// Never cache per-instance errors or counts in the shared guide bundle. Let
// this client reuse exactly the view it has already received for this owner.
func addOwnerOverview(root M, u user, lang, known string) {
	if u.ID == 0 || u.Admin != 1 || root["dashboard"] == nil {
		return
	}
	p := panel{lang: lang}
	p.ownerOverview(root)
	version := digest(text(u.ID) + "|" + lang + "|" + p.String())
	root["overviewVersion"] = version
	if version != known {
		root["overviewHTML"] = p.String()
	}
}

func (p *panel) adminStep(title, detail, glyph, action, id string, alert bool) {
	p.WriteString(`<button type="button" class="adminStep`)
	if alert {
		p.WriteString(" attention")
	}
	p.WriteString(`" data-action="` + action + `" data-id="` + html.EscapeString(id) + `"><span>`)
	p.glyph(glyph, 20)
	p.WriteString("</span><span><b>" + html.EscapeString(title) + "</b><small>" + html.EscapeString(detail) + "</small></span>")
	p.glyph("ChevronRight", 16)
	p.WriteString("</button>")
}

func (p *panel) ownerOverview(root M) {
	dash := obj(root["dashboard"])
	active, _ := dash["active"].(map[string][]string)
	p.WriteString(`<div class="pageHead"><h1>` + p.label("Administration") + "</h1>")
	p.primary("simulate", "Simuler un parcours", "ArrowRight", "")
	p.WriteString(`</div><div class="adminHome"><section class="adminSection"><h2>` + p.label("À traiter") + "</h2>")
	p.ownerAlerts(root, dash, len(active["libraries"]) != 0)
	p.WriteString(`</section><section class="adminSection"><h2>` + p.label("Serveur") + "</h2>")
	if db := str(dash, "database"); among(db, "SQLite", "PostgreSQL") {
		p.WriteString("<small>" + p.label("Base de données") + " · " + db + "</small>")
	}
	tr := func(s string) string { return interfaceText(p.lang, s) }
	p.adminStep(tr("Utilisateurs et droits"), str(dash, "accounts")+tr(" comptes actifs"), "Users", "nav", "users", false)
	p.adminStep(tr("Connexions"), str(dash, "enabled")+tr(" services activés"), "Link2", "nav", "services", false)
	if yes(root["canSetInterfaceDefault"]) {
		p.adminStep(tr("Langue par défaut du serveur"), interfaceName(str(root, "defaultInterfaceLanguage")), "Languages", "interfaceDefault", "", false)
	}
	if root["discovery"] != nil {
		p.adminStep(tr("Accueil par défaut du serveur"), tr("À la une, rubriques et sources"), "LayoutGrid", "defaultDiscovery", "", false)
	}
	p.WriteString(`</section></div><section class="adminSection adminPath"><h2>` + p.label("Du catalogue au lecteur") + "</h2><p>" + p.label("Ouvrez une étape pour régler les services utilisés. La simulation vérifie vos choix sans transfert.") + `</p><div class="adminSteps">`)
	for _, link := range []struct{ id, title, glyph, fallback string }{
		{"libraries", "Inventaire", "LibraryBig", "À configurer"},
		{"metadata", "Fiches et jaquettes", "BookOpen", "À configurer"},
		{"sources", "Recherche de fichiers", "Search", "À configurer"},
		{"clients", "Téléchargement", "Download", "Client externe facultatif"},
		{"imports", "Classement et destinations", "Folder", "Aucun import automatique"},
	} {
		names := active[link.id]
		if link.id == "imports" {
			names = slices.Clone(names)
			for i, id := range names {
				names[i] = libraryName(id, nil)
			}
		}
		p.adminStep(tr(link.title), first(strings.Join(names, " · "), tr(link.fallback)), link.glyph, "adminTab", link.id, false)
	}
	status := "Envoi facultatif"
	if yes(obj(root["mail"])["enabled"]) {
		status = "Envoi activé"
	}
	p.adminStep(tr("E-mail et liseuse"), tr(status), "Mail", "adminTab", "access", false)
	p.WriteString("</div></section>")
}

func (p *panel) ownerAlerts(root, dash M, hasLibrary bool) {
	tr := func(s string) string { return interfaceText(p.lang, s) }
	start := p.Len()
	var next M
	services, _ := root["services"].([]M)
	problems, _ := dash["problems"].([]string)
	for _, s := range services {
		id := str(s, "id")
		if slices.Contains(problems, id) {
			p.adminStep(str(s, "name"), tr(str(s, "problem")), "CircleAlert", "service", id, true)
		}
		if id == dash["next"] {
			next = s
		}
	}
	if yes(root["paused"]) {
		p.adminStep(tr("Téléchargements en pause"), tr("Vérifier la file"), "Pause", "scheduler", "", true)
	}
	totals := obj(root["requestTotals"])
	for _, link := range []struct {
		count                            any
		title, suffix, glyph, action, id string
	}{
		{totals["failed"], "Échecs de transfert ou de livraison", " à vérifier", "CircleAlert", "failedDeliveries", ""},
		{totals["pending"], "Demandes à valider", " en attente", "ClipboardList", "adminQueue", "pending"},
		{totals["review"], "Fichiers à choisir", " en attente", "Search", "adminQueue", "waiting"},
		{obj(root["navigationTotals"])["issues"], "Signalements ouverts", " à traiter", "CircleAlert", "nav", "issues"},
	} {
		if number(link.count) > 0 {
			p.adminStep(tr(link.title), text(link.count)+tr(link.suffix), link.glyph, link.action, link.id, link.action == "failedDeliveries")
		}
	}
	if p.Len() == start {
		p.WriteString(`<div class="adminClear">`)
		p.glyph("CircleCheck", 20)
		p.WriteString(" " + p.label("Aucune intervention en attente") + "</div>")
	}
	switch {
	case next != nil:
		p.WriteString("<small>" + p.label("Prochain inventaire · ") + html.EscapeString(str(next, "name")) + ` · <time data-next="` + text(number(next["nextSync"])) + `"></time></small>`)
	case hasLibrary:
		p.note("Aucun inventaire planifié pour le moment.")
	default:
		p.note("Aucune bibliothèque connectée.")
	}
}
