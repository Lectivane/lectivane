package core

import (
	"html"
	"slices"
)

func (v communityView) navigation(pages M) {
	p := panel{lang: v.lang}
	title, resource, team := "Mon espace administrateur", "Mes téléchargements", "Mes lecteurs"
	if v.owner {
		title, resource, team = "Communauté", "Téléchargements", "Administrateurs"
		p.primary("newUser", "Ajouter un compte", "UserRoundPlus", "")
		pages["newUser"] = p.String()
		p.Reset()
	}
	pages["title"] = p.label(title)
	me := v.admins[v.uid]
	label := "Proposer un serveur"
	if v.owner || yes(me["directLibraryAdd"]) {
		label = "Ajouter un serveur"
	}
	attrs := ""
	if !v.owner && number(me["used"]) >= number(me["quota"]) {
		attrs = "disabled"
	}
	p.primary("cm-new", label, "Plus", attrs)
	pages["newServer"] = p.String()
	p.Reset()
	offers := pendingImports(v.c)
	for _, r := range viewRows(v.c, "fileReviews") {
		if r["state"] == "pending" {
			offers++
		}
	}
	accounts := len(viewRows(v.c, "plexRequests"))
	if v.owner {
		for _, s := range viewRows(v.c, "identities") {
			if !yes(s["approved"]) {
				accounts++
			}
		}
	}
	p.WriteString(`<nav class="cmTabs" aria-label="` + p.label("Communauté") + `">`)
	for _, tab := range []struct {
		id, title string
		count     int
	}{
		{"all", "Bibliothèques", 0}, {"identities", "Connexions des lecteurs", accounts},
		{"resources", resource, 0}, {"team", team, len(viewRows(v.c, "reviews"))},
		{"deliveries", "Imports et accès", offers}, {"events", "Journal", 0},
	} {
		p.WriteString(`<button type="button" aria-current="false" data-action="cm-tab" ` + cmData(tab.id) + ">" + p.label(tab.title))
		if tab.count > 0 {
			p.WriteString(` <span class="count">` + text(tab.count) + "</span>")
		}
		p.WriteString("</button>")
	}
	p.WriteString("</nav>")
	pages["nav"] = p.String()
}

func (v communityView) team() string {
	p := panel{lang: v.lang}
	if v.owner {
		p.cmHeading("Responsables des bibliothèques", "Chaque administrateur gère ses serveurs, ses lecteurs importés et les lecteurs locaux qu’il accepte.")
		if yes(v.root["canPromote"]) || slices.ContainsFunc(viewRows(v.root, "users"), func(u M) bool { return u["roleAction"] == "promote" }) {
			p.cmAction("promote", "", "Nommer un administrateur", "UserRoundPlus", false)
		} else {
			p.button("nav", "Gérer les utilisateurs", "Users", cmData("users"))
		}
		p.WriteString(`</section><div class="cmRows">`)
		for _, admin := range viewRows(v.c, "admins") {
			p.teamAdmin(admin, number(admin["id"]) == v.uid)
		}
	} else {
		readers := viewRows(v.c, "readers")
		p.WriteString(`<section class="cmIntro"><div><h2>` + p.label("Mes lecteurs") + " · " + text(len(readers)) + "</h2>")
		p.paragraph("Vous gérez ici les lecteurs importés de vos bibliothèques et les lecteurs locaux que vous avez acceptés.")
		p.WriteString("</div>")
		p.readerFilter(readers)
		if len(readers) > 0 {
			p.button("readerGroup", "Gestion groupée", "Users", "")
		}
		p.WriteString("</section>")
		if reviews := viewRows(v.c, "reviews"); len(reviews) != 0 {
			p.teamReviews(reviews, viewRows(v.root, "requests"))
		}
		p.WriteString(`<div class="cmRows">`)
		for _, reader := range readers {
			p.teamReader(reader)
		}
	}
	p.WriteString("</div>")
	return p.String()
}

func (p *panel) readerFilter(rows []M) {
	sources := p.directorySources(rows)
	if len(sources) < 2 {
		return
	}
	p.WriteString(`<select class="cmReaderFilter" aria-label="` + p.label("Filtrer par origine") + `"><option value="">` + p.label("Toutes les origines") + "</option>")
	for _, src := range sources {
		p.WriteString(`<option value="` + html.EscapeString(src.key) + `">` + html.EscapeString(src.name) + " · " + text(src.count) + "</option>")
	}
	p.WriteString("</select>")
}

func (p *panel) teamReader(row M) {
	name := first(str(row, "libraryLogin"), str(row, "name"))
	src := p.accountSource(row)
	p.WriteString(`<article class="cmEntry cmReader" data-reader-source="` + html.EscapeString(src.key) + `">`)
	p.avatar(name, str(row, "color"), str(row, "avatar"))
	p.WriteString(`<div class="cmReaderName"><b>` + html.EscapeString(name) + "</b>")
	if yes(row["enabled"]) {
		p.cmTag("Actif", "ok")
	} else {
		p.cmTag("Désactivé", "")
	}
	p.WriteString("</div>")
	p.sourceBadge(src)
	p.WriteString(`<div class="cmActions">`)
	p.button("manage-account", "Gérer", "Settings2", cmData(str(row, "id"))+` data-section="home" aria-haspopup="dialog" aria-label="`+p.label("Gérer")+" · "+html.EscapeString(name)+`"`)
	p.WriteString("</div></article>")
}

func (p *panel) teamAdmin(row M, self bool) {
	name := first(str(row, "libraryLogin"), str(row, "name"))
	p.WriteString(`<article class="cmEntry">`)
	p.avatar(str(row, "name"), str(row, "color"), str(row, "avatar"))
	p.WriteString(`<div class="cmBody"><b>` + html.EscapeString(name) + " ")
	var hint string
	if self {
		p.cmTag("Propriétaire", "ok")
		hint = p.label("Ressources communes et délégation")
	} else {
		p.cmTag("Administrateur", "")
		status := "Désactivé"
		if yes(row["enabled"]) {
			status = "Validation du propriétaire"
			if yes(row["directLibraryAdd"]) {
				status = "Ajout direct"
			}
		}
		hint = text(number(row["used"])) + " / " + text(number(row["quota"])) + " " + p.label("connexions") + " · " + p.label(status)
	}
	p.WriteString("</b><small>" + hint + `</small></div><div class="cmActions">`)
	if !self {
		p.button("manage-account", "Gérer", "Settings2", cmData(str(row, "id"))+` data-section="admin" aria-haspopup="dialog" aria-label="`+p.label("Gérer")+" · "+html.EscapeString(name)+`"`)
	}
	p.WriteString("</div></article>")
}

func (p *panel) teamReviews(rows, tasks []M) {
	pending := map[int64]M{}
	for _, task := range tasks {
		if yes(task["managerReview"]) && task["status"] == "pending" {
			pending[number(task["id"])] = task
		}
	}
	p.WriteString("<h3>" + p.label("Demandes à valider") + `</h3><div class="cmRows">`)
	for _, row := range rows {
		id := str(row, "id")
		task := pending[number(row["id"])]
		book, format := obj(task["book"]), str(task, "format")
		specific := obj(book[format+"Edition"])
		isbn := str(specific, "isbn")
		if isbn == "" && (format == "book" || len(asList(book["formats"])) == 1) {
			isbn = str(book, "isbn")
		}
		if isbn != "" {
			isbn = "ISBN " + isbn
		}
		title := first(str(specific, "title"), str(book, "title"), str(row, "title"))
		hint := cmLabels(str(row, "name"), first(str(specific, "author"), str(book, "author")), first(str(specific, "year"), str(book, "year")), isbn, str(row, "label"))
		p.cmLine(title, html.EscapeString(hint), "", "")
		if task != nil && !yes(task["unassigned"]) && str(row, "label") == "" {
			p.primary("choose", "Rechercher le fichier", "Search", cmData(id))
		}
		p.cmAction("review", id, "Examiner", "BookOpen", false)
		p.WriteString("</div></article>")
	}
	p.WriteString("</div>")
}
