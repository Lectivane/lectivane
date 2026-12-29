package core

import "html"

const koboPageSize = 12

func (p *panel) koboShelf(device M, owner bool, items []M, total, index, pages int) {
	p.WriteString(`<div class="koboBar"><div><strong>` + p.label("Ma Kobo") + " · " + text(total) + " / " + text(koboCapacity) + "</strong>")
	if synced := number(device["synced"]); synced > 0 {
		p.WriteString("<small>" + p.label("Dernière synchronisation") + " · " + taskDate(synced) + "</small>")
	} else {
		p.note("En attente de la première synchronisation Wi-Fi")
	}
	if yes(device["configured"]) && yes(device["canProgress"]) {
		if yes(device["progress"]) {
			p.note("Synchronisation de la progression activée")
		} else {
			p.note("Synchronisation de la progression désactivée")
		}
	}
	p.WriteString(`</div><div class="actions">`)
	p.button("kobo-refresh", "Actualiser", "RefreshCw", "")
	p.button("kobo-settings", "Configurer", "Settings2", "")
	p.WriteString("</div></div>")
	if yes(device["configured"]) {
		p.WriteString("<p>" + p.label("Lancez la synchronisation sur votre Kobo. Retirer un titre ici ne supprime aucune copie sur la liseuse.") + "</p>")
	} else {
		p.koboUnavailable(owner)
	}
	if total == 0 {
		p.WriteString(`<div class="koboEmpty">`)
		p.glyph("BookOpen", 30)
		p.WriteString("<h2>" + p.label("Choisissez votre premier EPUB") + "</h2><p>" + p.label("Ouvrez une fiche dans la bibliothèque et choisissez « Ajouter à ma Kobo » à côté du téléchargement.") + "</p>")
		p.primary("nav", "Bibliothèque", "Library", cmData("library"))
		p.WriteString("</div>")
		return
	}
	for _, item := range items {
		p.koboRow(item)
	}
	if pages > 1 {
		p.pageNavigation("kobo-page", "Ma Kobo", index, pages)
	}
}

func (p *panel) koboRow(item M) {
	title, author := "EPUB", ""
	sent, available := number(item["sent"]), yes(item["available"])
	class, symbol, label := "ready", "RefreshCw", "Prêt à synchroniser"
	p.WriteString(`<article class="koboRow">`)
	if available {
		title = html.EscapeString(first(str(item, "title"), "EPUB"))
		author = html.EscapeString(str(item, "author"))
		p.WriteString(`<button type="button" class="koboBook" data-action="detail" data-format="book" ` + cmData(str(item, "book")) + `><span class="rqCover">`)
		if sent > 0 {
			class, symbol, label = "sent", "Check", "Transmis"
		}
	} else {
		class, symbol, label = "blocked", "Lock", "Accès indisponible"
		p.WriteString(`<div class="koboBook"><span class="rqCover">`)
	}
	p.glyph("BookOpen", 26)
	p.WriteString(`</span><span class="koboInfo"><strong>` + title + "</strong><small>" + author + "</small><small>EPUB · " + taskSize(item["bytes"]) + "</small>")
	if available {
		if yes(item["reselect"]) {
			p.note("Pour synchroniser la progression, retirez cet ancien envoi et ajoutez à nouveau l’EPUB.")
		} else if item["progress"] != nil {
			percent := text(max(0, min(100, number(item["progress"]))))
			source := "Lectivane"
			if yes(item["fromKobo"]) {
				source = "Kobo"
			}
			p.WriteString(`<span class="koboPlace"><progress aria-label="` + p.label("Progression de lecture") + `" max="100" value="` + percent + `"></progress><small><b>` + percent + " %</b> · " + source + " · " + taskDate(item["changed"]) + "</small></span>")
		}
		p.WriteString("</span></button>")
	} else {
		p.WriteString("</span></div>")
	}
	p.WriteString(`<div class="koboState"><span class="` + class + `">`)
	p.glyph(symbol, 15)
	p.WriteString(p.label(label) + "</span>")
	if sent > 0 {
		p.WriteString("<small>" + taskDate(sent) + "</small>")
	}
	p.WriteString("</div>")
	p.button("kobo-remove", "Retirer", "X", cmData(str(item, "id"))+` aria-label="`+p.label("Retirer")+" · "+title+`"`)
	p.WriteString("</article>")
}
