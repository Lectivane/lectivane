package core

import (
	"context"
	"html"
)

var followStates = map[string]string{
	"pending": "À valider", "waiting": "Source à choisir", "queued": "En attente", "running": "En cours", "failed": "En échec", "done": "Téléchargement terminé", "rejected": "Refusée", "cancelled": "Annulée", "canceled": "Annulée",
}

func (a *App) followingPage(ctx context.Context, u user, p *panel, page M) error {
	m := M{}
	if err := a.fileInbox(ctx, u, m); err != nil {
		return err
	}
	if err := a.following(ctx, u, m); err != nil {
		return err
	}
	if rows := viewRows(m, "fileRequests"); len(rows) > 0 {
		p.WriteString(`<section class="cmPage cmFollowing"><h2>` + p.label("Mes demandes d’accès") + `</h2><div class="cmRows">`)
		for _, r := range rows {
			status := p.label("Accès refusé")
			switch str(r, "state") {
			case "allowed":
				status = p.label("Accès jusqu’au") + " " + taskDate(r["expires"])
			case "pending":
				status = p.label("En attente")
			}
			p.cmLine(str(r, "title"), cmLabels(html.EscapeString(str(r, "label")), status), "", "")
			p.followDetail(str(r, "book"), str(r, "format"))
			p.WriteString("</div></article>")
		}
		p.WriteString("</div></section>")
	}
	if rows := viewRows(m, "following"); len(rows) > 0 {
		books := make([]M, 0, len(rows))
		p.WriteString(`<section class="cmPage cmFollowing">`)
		p.cmIntro("Demandes suivies", "Suivre une demande évite un second téléchargement. L’accès au fichier dépend du partage de la bibliothèque.")
		p.WriteString(`<div class="cmRows">`)
		for _, r := range rows {
			book := obj(r["book"])
			p.followRow(r, book)
			books = append(books, book)
		}
		p.WriteString("</div></section>")
		page["followed"] = books
	}
	return nil
}

func (p *panel) followDetail(id, format string) {
	p.button("detail", "Voir la fiche", "BookOpen", cmData(id)+` data-format="`+html.EscapeString(format)+`"`)
}

func (p *panel) followRow(r, book M) {
	categories := map[string]string{"book": "Livres numériques", "audio": "Livres audio", "manga": "Mangas", "bd": "Bandes dessinées"}
	format := str(r, "format")
	label := first(categories[str(r, "category")], categories[format])
	p.WriteString(`<article class="cmEntry"><div class="cmBody"><b>` + html.EscapeString(str(book, "title")) + " ")
	status := str(r, "status")
	p.cmTag(first(followStates[status], status), "")
	author := first(str(book, "author"), interfaceText(p.lang, "Auteur inconnu"))
	p.WriteString("</b><small>" + html.EscapeString(cmLabels(author, interfaceText(p.lang, label))) + `</small></div><div class="cmActions">`)
	p.followDetail(str(book, "id"), format)
	p.cmAction("follow", str(r, "id"), "Ne plus suivre", "X", false)
	p.WriteString("</div></article>")
}
