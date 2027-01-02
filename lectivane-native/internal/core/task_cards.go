package core

import (
	"html"
	"slices"
)

var taskLanguages = map[string]string{"fr": "Français", "en": "Anglais", "es": "Espagnol", "de": "Allemand", "it": "Italien", "pt": "Portugais", "nl": "Néerlandais"}
var taskKinds = map[string]formOption{"book": {"BookOpen", "Livre"}, "audio": {"Headphones", "Livre audio"}, "manga": {"BookCopy", "Manga"}, "bd": {"LayoutGrid", "Bande dessinée"}, "review": {"Folder", "À classer"}}
var taskClients = map[string]string{"transmission": "Transmission", "qbittorrent": "qBittorrent"}
var taskSources = map[string]string{"web": "Web", "irc": "IRC / XDCC", "torrent": "Torrent", "usenet": "Usenet", "webshare": "Webshare.cz", "soulseek": "Soulseek"}
var taskStatuses = map[string]string{"pending": "À valider", "waiting": "Source à choisir", "queued": "En file", "running": "En cours", "failed": "Échec", "done": "Terminé", "cancelled": "Annulée", "rejected": "Refusée"}

func taskStatus(r M, paused bool) (string, string) {
	phase, status := str(r, "phase"), str(r, "status")
	tone, label := status, taskPhases[phase]
	switch {
	case phase == "searching":
		label = "Recherche automatique"
		if paused {
			label = "Recherche en pause"
		}
	case phase == "deliveryFailed":
		tone = "failed"
	case label != "" && status == "done":
		tone = "waiting"
	case label == "":
		label = taskStatuses[status]
	}
	return tone, label
}

func taskMatch(r M, queue bool, tab string) bool {
	status := str(r, "status")
	if queue && among(status, "pending", "rejected") {
		return false
	}
	if tab == "all" {
		return true
	}
	tabs, _ := r["tabs"].([]string)
	if queue && status == "done" {
		if tab == "done" {
			return true
		}
		if tab == "active" {
			return slices.Contains(tabs, "transferring")
		}
	}
	if tabs == nil {
		return status == tab
	}
	return slices.Contains(tabs, tab)
}

func (p *panel) taskCard(v taskContext, r M) {
	b := obj(r["book"])
	format, status := str(r, "format"), str(r, "status")
	edition := taskEdition(b, format)
	var copy M
	if among(status, "pending", "waiting", "failed") {
		copy, _ = v.copies[format+":"+str(b, "id")].(M)
	}
	badges, notices := v.deliveries(p.lang, r)
	detail := `data-action="detail" data-id="` + html.EscapeString(str(b, "id")) + `" data-format="` + html.EscapeString(format) + `"`
	title := html.EscapeString(str(edition, "title"))
	tone, label := taskStatus(r, v.paused)
	ownChoice := v.ownerID != 0 && v.ownerID == number(r["user_id"]) && status == "waiting" && str(r, "phase") == "" && r["category"] != "review"
	if ownChoice {
		label = "Fichier à choisir"
	}
	kind := taskKinds[first(str(r, "category"), format)]
	p.WriteString(`<article class="row task" data-task="` + text(number(r["id"])) + `" tabindex="-1"><div class="taskMain"><button class="thumb" ` + detail + ` aria-label="` + p.label("Fiche de") + " " + title + `"></button><div class="taskInfo"><div class="line"><span class="status ` + html.EscapeString(tone) + `">` + p.label(label) + "</span><small>")
	p.glyph(kind.value, 14)
	p.WriteString(" " + p.label(kind.label))
	if src := str(r, "source"); src != "" {
		source := first(taskClients[str(r, "torrentClient")], taskSources[src])
		if source != "" {
			p.WriteString(" · " + p.label(source))
		}
	}
	p.WriteString(`</small></div><button class="booklink" ` + detail + ">" + title + "</button><p>" + taskInfo(r, edition, p.lang, v.admin) + "</p>")
	if !v.queue && among(status, "pending", "waiting") {
		if ref := taskDescription(edition); ref != "" {
			p.WriteString("<small>" + html.EscapeString(ref) + "</small>")
		}
	}
	if copy == nil {
		if !v.admin {
			p.taskSteps(r)
		}
		step := taskHint(r, v.paused)
		if ownChoice {
			step = "Choisissez un fichier pour lancer le téléchargement."
		}
		if step != "" && r["category"] != "review" {
			p.WriteString(`<p class="stepInfo">` + p.label(step) + "</p>")
		}
	}
	if r["category"] == "review" && !among(status, "cancelled", "rejected") {
		p.paragraph("Un administrateur doit confirmer le type de livre avant de poursuivre.")
	}
	if note := str(r, "note"); note != "" {
		p.WriteString("<p>« " + html.EscapeString(note) + " »</p>")
	}
	if yes(r["mailRequested"]) {
		p.WriteString("<p>")
		p.glyph("Mail", 14)
		p.WriteString(" " + p.label("Envoi par mail demandé") + "</p>")
	}
	for _, pair := range []formOption{{"proposal", "Fichier proposé"}, {"chosenLabel", "Fichier choisi"}} {
		if value := str(r, pair.value); value != "" {
			p.WriteString("<p>" + p.label(pair.label) + " · " + html.EscapeString(value) + "</p>")
		}
	}
	if copy != nil {
		p.WriteString(`<p><span class="status done">`)
		p.glyph("CircleCheck", 15)
		p.WriteString(" " + p.label("Déjà en bibliothèque") + " · " + html.EscapeString(str(copy, "title")) + "</span></p>")
	} else if selection := str(r, "selectionLabel"); selection != "" && !yes(r["packReview"]) {
		p.WriteString("<p>")
		if r["selection"] == "selected" {
			p.WriteString(p.label("Sélection automatique · "))
		}
		p.WriteString(html.EscapeString(selection) + "</p>")
	}
	if status == "running" {
		p.WriteString(`<div class="line"><progress aria-label="` + p.label("Progression") + `" max="100"`)
		progress := ""
		if n := number(r["progress"]); n > 0 {
			p.WriteString(` value="` + text(n) + `"`)
			progress = text(n) + " % "
		}
		p.WriteString("></progress><small>" + progress + taskSize(r["bytes"]) + "</small></div>")
	}
	p.WriteString("</div>" + badges)
	p.taskControls(r, v.queue, copy)
	p.WriteString("</div>" + notices + "</article>")
}

func taskTabs(admin, queue bool) []formOption {
	if !admin {
		return []formOption{{"all", "Toutes"}, {"pending", "À valider"}, {"active", "En cours"}, {"failed", "Échecs"}, {"done", "Terminées"}, {"rejected", "Refusées"}, {"cancelled", "Annulées"}}
	}
	if queue {
		return []formOption{{"all", "Tous"}, {"active", "En cours"}, {"failed", "Échecs"}, {"done", "Terminés"}, {"cancelled", "Annulés"}}
	}
	return []formOption{{"all", "Toutes"}, {"pending", "À valider"}, {"waiting", "Fichier à choisir"}, {"accepted", "Approuvées"}, {"rejected", "Refusées"}, {"cancelled", "Annulées"}}
}

func (p *panel) taskHeading(v taskContext, tab string, pending int64) {
	title := "Mes demandes"
	if v.queue {
		title = "Téléchargements"
	} else if v.admin {
		title = "Demandes"
	}
	p.WriteString(`<div class="pageHead"><h1>` + p.label(title) + "</h1>")
	if v.queue {
		p.WriteString(`<div class="actions"><span class="live"><i></i> ` + p.label("En direct") + "</span>")
		if v.admin {
			p.button("scheduler", "Réglages de la file", "SlidersHorizontal", "")
		}
		p.WriteString("</div>")
	} else {
		p.primary("manual", "Nouvelle demande", "Plus", "")
	}
	p.WriteString("</div>")
	if v.queue && v.paused {
		p.WriteString(`<p class="notice">`)
		p.glyph("Pause", 14)
		p.WriteString(" " + p.label("Les nouveaux transferts sont en pause. Le suivi et les imports continuent.") + "</p>")
	}
	p.WriteString(`<div class="segments">`)
	for _, opt := range taskTabs(v.admin, v.queue) {
		pressed := "false"
		if opt.value == tab {
			pressed = "true"
		}
		p.WriteString(`<button type="button" aria-pressed="` + pressed + `" data-action="tab" data-id="` + opt.value + `">` + p.label(opt.label))
		if opt.value == "pending" && pending > 0 {
			p.WriteString(`<span class="tabCount">` + text(pending) + "</span>")
		}
		p.WriteString("</button>")
	}
	p.WriteString("</div>")
}

func (p *panel) emptyTasks(queue bool, tab string) {
	glyph, title, info := "ClipboardList", "Aucune demande", "Recherchez un titre puis ouvrez sa fiche pour le demander."
	if queue {
		glyph, title, info = "Download", "La file est vide", "Les demandes approuvées apparaîtront ici."
	}
	if tab != "all" {
		info = "Aucun élément pour ce filtre."
	}
	p.WriteString(`<div class="empty"><span>`)
	p.glyph(glyph, 28)
	p.WriteString("</span><h2>" + p.label(title) + "</h2><p>" + p.label(info) + "</p>")
	p.button("nav", "Découvrir", "Compass", `data-id="home"`)
	p.WriteString("</div>")
}
