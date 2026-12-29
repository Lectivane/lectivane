package core

import (
	"html"
	"strings"
)

func (v communityView) libraries() string {
	p := panel{lang: v.lang}
	for _, h := range viewRows(v.c, "handoffs") {
		id := str(h, "server")
		p.cmLine(str(h, "label"), p.label("Transfert proposé"), "", "")
		undo := "Annuler"
		if number(h["recipient"]) == v.uid {
			p.cmAction("take", id, "Accepter", "Check", false)
			undo = "Refuser"
		}
		p.cmAction("undo-transfer", id, undo, "X", false)
		p.WriteString("</div></article>")
	}
	if v.owner {
		p.cmHeading("Un catalogue commun", "Les fiches sont communes. Chaque responsable gère ses services et ses bibliothèques.")
		p.button("nav", "Ressources communes", "Link2", cmData("services"))
		p.WriteString("</section>")
		p.primaryLibraries(v.root, yes(v.c["shareLocal"]))
	} else {
		me := v.admins[v.uid]
		hint := "Chaque serveur compte pour une connexion, même avec plusieurs collections. Le propriétaire valide son adresse avant la première synchronisation."
		if yes(me["directLibraryAdd"]) {
			hint = "Vous pouvez ajouter vos serveurs directement. Chaque serveur compte pour une connexion."
		}
		p.WriteString(`<section class="cmIntro"><div><h2>` + p.label("Mes serveurs · ") + text(number(me["used"])) + p.label(" sur ") + text(number(me["quota"])) + "</h2>")
		p.paragraph(hint)
		p.WriteString("</div></section>")
	}
	servers := viewRows(v.c, "servers")
	if len(servers) == 0 {
		p.cmBlank("Aucun serveur supplémentaire", "Ajoutez un autre Grimmory, Kavita ou une autre bibliothèque pour partager son catalogue.")
		return p.String()
	}
	apps := map[string]M{}
	for _, app := range viewRows(v.c, "applications") {
		apps[str(app, "id")] = app
	}
	modes := map[string]string{}
	for _, row := range viewRows(v.c, "reception") {
		modes[str(row, "id")] = str(row, "mode")
	}
	linked := map[string]bool{}
	for _, link := range viewRows(v.c, "links") {
		linked[str(link, "server")] = true
	}
	p.WriteString(`<div class="cmGrid">`)
	for _, s := range servers {
		id := str(s, "id")
		if v.owner || number(s["manager"]) == v.uid {
			v.serverCard(&p, s, apps[str(s, "provider")], modes[id], linked[id])
		}
	}
	p.WriteString("</div>")
	return p.String()
}

func (p *panel) primaryLibraries(root M, shared bool) {
	hint := "Accès réservé au demandeur et au propriétaire"
	if shared {
		hint = "Partagés avec les lecteurs autorisés"
	}
	p.WriteString(`<div class="cmRows">`)
	p.cmLine(interfaceText(p.lang, "Lectivane · Fichiers locaux"), p.label(hint), "local", "")
	p.cmAction("local", "", "Accès de mes lecteurs", "Users", false)
	p.button("peerShares", "Partager mon catalogue avec un autre serveur Lectivane", "Link2", "")
	p.WriteString("</div></article>")
	for _, s := range viewRows(root, "services") {
		c := obj(s["config"])
		if s["group"] != "Bibliothèques" || !yes(c["enabled"]) {
			continue
		}
		id := str(s, "id")
		mode := "Catalogue seul"
		if yes(c["shareFiles"]) {
			mode = "Catalogue et fichiers"
		}
		p.cmLine(str(s, "name"), p.label("Serveur principal · ")+p.inventory(s)+" · "+p.label(mode), id, "")
		p.button("service", "Configurer", "Settings2", cmData(id))
		p.WriteString("</div></article>")
	}
	p.WriteString("</div>")
}

func (p *panel) inventory(s M) string {
	n := number(s["inventory"])
	label := "titre"
	if n > 1 {
		label = "titres"
	}
	return `<b data-cm-number>` + text(n) + "</b> " + p.label(label)
}

func (p *panel) serverTag(s M) {
	c := obj(s["config"])
	switch {
	case !yes(s["approved"]):
		p.cmTag("À valider", "wait")
	case yes(obj(s["sync"])["syncing"]):
		p.cmTag("Synchronisation…", "wait")
	case str(s, "problem") != "":
		p.cmTag("À vérifier", "wait")
	case !yes(c["enabled"]):
		p.cmTag("Ne pas partager", "")
	case yes(c["shareFiles"]):
		p.cmTag("Télécharger directement", "ok")
	case yes(c["askFiles"]):
		p.cmTag("Télécharger sur demande", "ok")
	default:
		p.cmTag("Voir les fiches", "ok")
	}
}

func (v communityView) serverCard(p *panel, s, app M, mode string, linked bool) {
	id, provider := str(s, "id"), str(s, "provider")
	mid := number(s["manager"])
	me, admin := mid == v.uid, v.admins[mid]
	approved := yes(s["approved"])
	p.WriteString(`<article class="cmCard"><div class="cmTop">`)
	p.cmLogo(provider)
	p.WriteString(`<div class="cmBody"><h3>` + html.EscapeString(str(s, "label")) + "</h3><small>" + html.EscapeString(cmLabels(str(app, "name"), str(admin, "name"))) + "</small></div>")
	p.serverTag(s)
	p.WriteString(`</div><div class="cmServerLine"><p class="cmAddress">` + html.EscapeString(str(s, "url")) + "</p>")
	if approved && v.owner {
		p.cmAction("access", id, "Accès", "Settings2", false)
	}
	p.WriteString("</div>")
	if !approved {
		if v.owner {
			p.note("Vérifiez cette adresse avant toute connexion.")
		} else {
			p.note("En attente de l’accord du propriétaire. Aucun identifiant à fournir pour le moment.")
		}
		p.WriteString(`<div class="cmActions">`)
		if v.owner {
			p.cmAction("access", id, "Vérifier la proposition", "ShieldCheck", true)
		} else {
			p.cmAction("access", id, "Retirer", "Trash2", false)
		}
		p.WriteString("</div></article>")
		return
	}
	n := number(s["readers"])
	label := "lecteur importé"
	if n > 1 {
		label = "lecteurs importés"
	}
	p.WriteString(`<div class="cmStats"><span>` + p.inventory(s) + "</span><span><b>" + text(n) + "</b> " + p.label(label) + "</span></div>")
	p.catalogueTask(s, me)
	if me && yes(app["imports"]) {
		style := ""
		if yes(s["receive"]) {
			style = "cmCopies"
		}
		p.taskStart("Importer depuis Lectivane", p.copySummary(s, mode), style)
		if yes(s["receive"]) {
			p.cmAction("receive", id, "Configurer les imports", "ArrowDownToLine", false)
		}
		p.WriteString("</div></section>")
	}
	if me && str(s, "directoryServer") != "" {
		p.taskStart("Mes lecteurs", p.label("Ajoutez les personnes qui pourront se connecter avec leur compte sur ce serveur."), "")
		p.button("loadReaders", "Importer les lecteurs", "Users", cmData(id))
		account := "Lier mon compte personnel"
		if linked {
			account = "Compte personnel lié"
		}
		p.cmAction("personal", id, account, "Link2", false)
		p.WriteString("</div></section>")
	}
	if v.owner && !me && admin != nil && supportsLogin(provider) {
		p.WriteString(`<small class="cmManaged">`)
		p.glyph("Users", 15)
		p.WriteString(" " + strings.ReplaceAll(p.label("Seul {nom} peut importer les lecteurs de ce serveur."), "{nom}", html.EscapeString(str(admin, "name"))) + "</small>")
	}
	transfer := yes(v.c["hasSuccessors"])
	if me && (!v.owner || transfer) {
		p.WriteString(`<details class="cmMaintenance"><summary>` + p.label("Gestion du serveur") + `</summary><div class="cmActions">`)
		if transfer {
			p.cmAction("handoff", id, "Transférer", "ArrowRight", false)
		}
		if !v.owner {
			p.cmAction("access", id, "Retirer", "Trash2", false)
		}
		p.WriteString("</div></details>")
	}
	p.WriteString("</article>")
}

func (p *panel) taskStart(title, hint, style string) {
	p.WriteString(`<section class="cmTask ` + style + `"><div class="cmBody"><b>` + p.label(title) + "</b><small>" + hint + `</small></div><div class="cmActions">`)
}
func (p *panel) catalogueTask(s M, mine bool) {
	id := str(s, "id")
	enabled := yes(obj(s["config"])["enabled"])
	status := obj(s["sync"])
	busy := yes(status["syncing"])
	hint := p.label("Le catalogue reste masqué tant que le partage est désactivé.")
	if enabled {
		last, next := p.label("Pas encore effectuée"), p.label("Manuelle")
		if number(s["last"]) != 0 {
			last = cmTime(s["last"])
		}
		if number(status["nextSync"]) != 0 {
			next = cmTime(status["nextSync"])
		} else if busy {
			next = p.label("En cours")
		}
		hint = p.label("Dernière synchro") + " · " + last + "  /  " + p.label("Prochaine") + " · " + next
	}
	p.taskStart("Catalogue partagé", hint, "")
	if mine {
		p.cmAction("config", id, "Configurer", "Settings2", false)
	}
	if enabled {
		attrs := cmData(id)
		if busy {
			attrs += " disabled"
		}
		p.button("cm-sync", "Synchroniser", "RefreshCw", attrs)
	}
	p.WriteString("</div></section>")
	if problem := str(s, "problem"); problem != "" {
		p.WriteString(`<small class="danger">` + html.EscapeString(problem) + "</small>")
	}
}

func (p *panel) copySummary(s M, mode string) string {
	if !yes(s["receive"]) {
		return p.label("Le propriétaire doit autoriser les copies vers cette bibliothèque.")
	}
	if !yes(obj(s["config"])["enabled"]) {
		return p.label("Activez le partage du catalogue pour vérifier les doublons avant de copier des livres.")
	}
	decisions := obj(obj(s["destination"])["decisions"])
	var names, rules []string
	for _, kind := range receiveKinds {
		if rule := str(decisions, kind.value); among(rule, "ask", "auto") {
			label := p.label(kind.label)
			names = append(names, label)
			rules = append(rules, label+" · "+p.label(copyRule(rule)))
		}
	}
	if len(names) == 0 {
		return p.label("Aucun import actif. Choisissez les livres à copier dans votre bibliothèque, sur demande ou automatiquement.")
	}
	var override string
	switch mode {
	case "off":
		override = "Les imports de nouveaux livres sont suspendus dans « Imports et accès »."
	case "ask":
		override = "« Imports et accès » demande votre accord pour toutes les catégories activées."
	case "auto":
		override = "« Imports et accès » active la copie automatique pour toutes les catégories activées."
	default:
		return strings.Join(rules, " / ")
	}
	return p.label(override) + " " + strings.Join(names, " · ")
}
