package core

import "html"

var simulationExamples = []struct{ kind, title, glyph, file, genre string }{
	{"book", "Livre", "BookOpen", "Roman.epub", "Roman"},
	{"manga", "Manga", "BookCopy", "Volume 01.cbz", "Manga"},
	{"bd", "Bande dessinée", "LayoutGrid", "Album.cbr", "Bande dessinée"},
	{"audio", "Livre audio", "Headphones", "Lecture.m4b", ""},
	{"review", "À classer", "Folder", "Archive.cbz", ""},
}

func (p *panel) simulation(editing, automatic bool, accounts []M) {
	if editing {
		p.WriteString(`<details class="simulation"><summary>` + p.label("Simuler avant d’enregistrer") + "</summary>")
		p.note("Choisissez un exemple ou saisissez un nom de fichier. La simulation utilise vos modifications et les droits du compte, sans transfert.")
	} else {
		p.WriteString(`<form data-form="simulate" class="simulation"><p>` + p.label("Vérifiez les règles enregistrées pour une nouvelle demande. Aucun fichier ne sera téléchargé ou envoyé.") + "</p>")
	}
	p.WriteString(`<div class="fieldGrid"><label class="field">` + p.label("Compte") + `<select name="user" required>`)
	for _, row := range accounts {
		name := html.EscapeString(str(row, "name"))
		if !yes(row["enabled"]) {
			name += p.label(" · désactivé")
		}
		p.WriteString(`<option value="` + text(number(row["id"])) + `">` + name + "</option>")
	}
	p.WriteString("</select></label>")
	p.choose("source", "Source", "torrent", formOption{"web", "Web"}, formOption{"irc", "IRC / XDCC"}, formOption{"torrent", "Torrent"}, formOption{"usenet", "Usenet"}, formOption{"webshare", "Webshare.cz"}, formOption{"soulseek", "Soulseek"})
	p.WriteString(`</div><div class="simExamples" role="group" aria-label="` + p.label("Exemples") + `">`)
	for _, e := range simulationExamples {
		name := e.title
		if e.kind == "review" {
			name = "CBZ sans genre"
		}
		p.button("simulateExample", name, e.glyph, `data-id="`+e.kind+`" data-filename="`+html.EscapeString(e.file)+`" data-genre="`+html.EscapeString(e.genre)+`"`)
	}
	p.WriteString(`</div><div class="fieldGrid">`)
	required := ""
	if !editing {
		required = "required "
	}
	p.field("filename", "Nom du fichier", "text", simulationExamples[0].file, required+`maxlength="300"`)
	p.field("genre", "Genre de la fiche", "text", simulationExamples[0].genre, `maxlength="100"`)
	p.WriteString("</div><div data-manual-category")
	if automatic {
		p.WriteString(" hidden")
	}
	p.WriteString(">")
	p.choose("category", "Type choisi par le lecteur", "", formOption{"", "Par défaut"}, formOption{"book", "Livre numérique"}, formOption{"bd", "Bande dessinée"}, formOption{"manga", "Manga"})
	p.WriteString("</div>")
	action, end := "", "</form>"
	if editing {
		action, end = "simulateDraft", "</details>"
	}
	p.button(action, "Simuler sans envoi", "ArrowRight", "")
	p.WriteString(`<div role="status" id="routePreview"></div>` + end)
}

var routingReasons = map[string]string{
	"audio": "format audio", "genre": "genre de la fiche", "label": "nom du fichier", "cbz": "règle CBZ", "cbr": "règle CBR", "default": "règle par défaut", "archive": "archive sans genre", "conflict": "indices contradictoires", "manual": "choix manuel ou par défaut",
}

func (p *panel) simulationResult(result M, user int64, editing bool) {
	p.WriteString(`<section class="simResult"><h3>`)
	for _, e := range simulationExamples {
		if result["kind"] == e.kind {
			p.WriteString(`<svg class="icon" width="18" height="18" aria-hidden="true"><use href="/assets/icons.svg#` + e.glyph + `"/></svg> ` + p.label(e.title))
			break
		}
	}
	p.WriteString(" · " + p.label(routingReasons[str(result, "reason")]) + "</h3><p>")
	status := "Validation par un administrateur"
	switch {
	case result["mode"] == "deny":
		status = "Format bloqué"
	case result["kind"] == "review":
		status = "Type à confirmer par un administrateur"
	case result["mode"] == "auto":
		status = "Automatique si le fichier est fiable"
	}
	p.WriteString(p.label(status))
	if daily := number(result["daily"]); daily > 0 {
		p.WriteString(" · " + text(number(result["used"])) + " / " + text(daily) + " " + p.label("demandes en 24 h"))
	}
	p.WriteString("</p>")
	issues := stringsOf(result["issues"])
	for _, msg := range issues {
		p.WriteString(`<p class="danger">` + p.label(msg) + "</p>")
	}
	if result["mode"] != "deny" && result["kind"] != "review" {
		p.simulatedDeliveries(result, len(issues) > 0)
	}
	p.note("Simulation locale. La présence du titre, la langue, les droits sur le serveur distant, la taille et la compatibilité du fichier restent à vérifier.")
	if !editing {
		p.WriteString(`<div class="simExamples">`)
		p.button("policy", "Autorisations", "ShieldCheck", `data-id="`+text(user)+`"`)
		p.button("adminTab", "Imports", "Folder", `data-id="imports"`)
		p.WriteString("</div>")
	}
	p.WriteString("</section>")
}

func (p *panel) simulatedDeliveries(result M, blocked bool) {
	title := "Après téléchargement"
	if blocked {
		title = "Destinations prévues si le blocage est levé"
	}
	p.WriteString("<h4>" + p.label(title) + "</h4>")
	routes := asList(result["targets"])
	for _, raw := range routes {
		d := obj(raw)
		p.WriteString("<p><b>" + html.EscapeString(str(d, "label")) + "</b> → " + html.EscapeString(str(d, "path")))
		if yes(d["approval"]) {
			p.WriteString(" " + p.label("· sur accord"))
		} else if !yes(d["sync"]) {
			p.WriteString(" " + p.label("· inventaire désactivé"))
		}
		p.WriteString("</p>")
	}
	if len(routes) == 0 {
		p.WriteString("<p>" + p.label("Aucun import automatique.") + "</p>")
	}
	for _, msg := range stringsOf(result["skipped"]) {
		p.WriteString("<small>" + html.EscapeString(msg) + "</small>")
	}
	mail := "E-mail indisponible"
	if yes(result["mail"]) {
		mail = "E-mail précoché"
	} else if yes(result["personal"]) {
		mail = "E-mail sur demande"
	}
	p.WriteString("<p>" + p.label(mail))
	if yes(result["device"]) {
		p.WriteString(" " + p.label("· Liseuse configurée"))
	}
	p.WriteString("</p>")
}
