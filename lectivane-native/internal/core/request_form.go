package core

import (
	"context"
	"html"
	"slices"
)

var requestDialogTitles = map[string]string{
	"sendFile": "Importer un fichier", "emailBook": "Envoi par mail",
	"classify":      "Classer la demande",
	"choose":        "Choisir une source",
	"deleteRequest": "Supprimer cette demande ?", "reject": "Refuser la demande", "recover": "Reprendre le suivi ?",
	"complete": "Marquer comme obtenu", "cancel": "Annuler la demande", "retry": "Relancer le transfert",
}

// Rebuild the viewer's capabilities when opening a dialog. A stale browser
// list cannot supply the book, the current status or a confirmation token.
func (a *App) requestForm(ctx context.Context, u user, action string, id int64) (M, error) {
	title, known := requestDialogTitles[action]
	if !known || id <= 0 {
		return nil, invalid
	}
	rows, err := a.visibleRequests(ctx, u, id)
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, missing
	}
	r := rows[0]
	if !canOpenRequestForm(u, action, r) {
		return nil, forbidden
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	switch action {
	case "choose":
		return a.requestSource(ctx, u, r, &p, title)
	case "sendFile":
		a.requestImport(&p, r)
	case "emailBook":
		if err := a.requestEmail(ctx, u, &p, r); err != nil {
			return nil, err
		}
	case "classify":
		p.requestClassification(r, obj(a.policy(number(r["user_id"]))["rules"]))
	default:
		p.confirmRequest(action, title, r)
	}
	return M{"title": interfaceText(p.lang, title), "html": p.String()}, nil
}

func canOpenRequestForm(u user, action string, r M) bool {
	switch action {
	case "choose":
		if yes(r["canChoose"]) {
			return true
		}
		return (u.Admin == 1 || yes(r["managerReview"])) && !yes(r["unassigned"]) && among(str(r, "status"), "pending", "waiting", "failed")
	case "sendFile":
		return u.Admin == 1 && len(stringsOf(r["sendTargets"])) != 0
	case "emailBook":
		return yes(r["canMail"])
	case "classify":
		return yes(r["canClassify"])
	case "cancel":
		return yes(r["canCancel"])
	case "deleteRequest":
		return yes(r["canDelete"])
	case "complete":
		// The source chooser also offers completion before approval.
		return u.Admin == 1 && !yes(r["unassigned"]) && !yes(r["managerReview"]) && among(str(r, "status"), "pending", "waiting", "failed")
	default:
		menu, _ := r["menu"].(requestMenu)
		return slices.Contains(menu.Main, action) || slices.Contains(menu.More, action)
	}
}

var printCategories = []formOption{{"book", "Livre numérique"}, {"manga", "Manga"}, {"bd", "Bande dessinée"}}

func (p *panel) requestClassification(r, rules M) {
	p.requestStart("classify", r)
	book := obj(r["book"])
	p.WriteString("<h3>" + html.EscapeString(str(book, "title")) + "</h3><small>" + html.EscapeString(str(book, "author")) + " · " + html.EscapeString(str(r, "name")) + "</small>")
	if offer := first(str(r, "chosenLabel"), str(r, "proposal")); offer != "" {
		p.WriteString("<small>" + html.EscapeString(offer) + "</small>")
	}
	p.requestStamp(r)
	choices := []formOption{{"", "Choisir un type"}}
	current := ""
	for _, choice := range printCategories {
		if permission(rules, choice.value) == "deny" {
			continue
		}
		choices = append(choices, choice)
		if r["category"] == choice.value {
			current = choice.value
		}
	}
	p.selectField("category", "Type de livre", current, true, choices)
	if r["status"] == "done" {
		p.note("Les imports et l’envoi par mail prévus seront lancés dès la confirmation.")
	} else {
		p.note("Ce choix s’applique uniquement à cette demande. Vous pourrez ensuite valider le fichier.")
	}
	p.button("", "Confirmer le classement", "Check", "")
	p.WriteString("</form>")
}

func (p *panel) requestStart(action string, r M) {
	p.WriteString(`<form data-form="` + action + `" data-id="` + text(number(r["id"])) + `">`)
}

func (p *panel) requestStamp(r M) {
	p.WriteString(`<input type="hidden" name="updated" value="` + text(number(r["updated"])) + `">`)
}

func (p *panel) requestFormat(r M) string {
	if r["format"] == "audio" {
		return p.label("Livre audio")
	}
	return p.label("Livre")
}

func (p *panel) confirmRequest(action, title string, r M) {
	name := html.EscapeString(str(obj(r["book"]), "title"))
	switch action {
	case "deleteRequest":
		p.removeRequestSummary(name, r)
	case "reject":
		p.WriteString("<p>" + name + "</p>")
		p.requestStart(action, r)
		p.field("reason", "Motif (facultatif)", "text", "", `maxlength="500"`)
		p.button("", "Confirmer le refus", "Check", "")
	case "recover":
		p.WriteString("<p><b>" + name + "</b> · " + p.requestFormat(r) + "</p>")
		client := "qBittorrent"
		if r["torrentClient"] == "transmission" {
			client = "Transmission"
		}
		p.WriteString("<p>" + p.label("Lectivane cherchera ce transfert dans") + " " + client + " " + p.label("sans envoyer de nouveau torrent. Si le transfert est terminé, les imports et envois automatiques configurés pourront démarrer.") + "</p>")
		p.requestStart(action, r)
		p.requestStamp(r)
		p.button("", "Reprendre le suivi", "Link2", "")
	default:
		p.WriteString("<p>" + name + " · " + p.requestFormat(r) + "</p>")
		if action == "retry" {
			p.paragraph("Vérifiez que le client externe n’a pas déjà récupéré ce titre.")
		}
		p.requestStart(action, r)
		p.button("", title, "Check", "")
	}
	p.WriteString("</form>")
}

func (p *panel) removeRequestSummary(name string, r M) {
	status := str(r, "status")
	labels := map[string]string{"pending": "À valider", "waiting": "Source à choisir", "failed": "Échec", "done": "Terminé", "cancelled": "Annulée", "rejected": "Refusée"}
	p.WriteString(`<div class="removeSummary"><span class="thumb"></span><div><strong>` + name + "</strong><p>" + html.EscapeString(str(obj(r["book"]), "author")) + " · " + p.requestFormat(r) + "</p>")
	p.WriteString("<p>" + html.EscapeString(str(r, "name")) + ` · <time data-created="` + text(number(r["created"])) + `"></time></p>`)
	p.WriteString(`<span class="status ` + html.EscapeString(status) + `">` + p.label(labels[status]) + `</span></div></div>`)
	p.paragraph("Cette demande disparaîtra définitivement des demandes et de l’activité de tous les comptes concernés. Les fichiers et les livres en bibliothèque seront conservés.")
	if str(r, "filename") != "" || yes(r["external"]) {
		p.paragraph("Vous perdrez l’accès aux actions de récupération, d’import et d’envoi depuis cette demande.")
	}
	p.requestStart("delete", r)
	p.WriteString(`<input type="hidden" name="status" value="` + html.EscapeString(status) + `">`)
	p.requestStamp(r)
	p.WriteString(`<div class="actions">`)
	p.button("close", "Conserver", "", "autofocus")
	p.WriteString(`<button type="submit" class="btn confirmRemoval">`)
	p.glyph("Trash2", 18)
	p.WriteString(p.label("Supprimer") + "</button></div>")
}
