package core

import (
	"context"
	"html"
	"net/url"
)

// Authorisation and revision are verified when opening the confirmation
// and again at submission. The client never supplies the target book.
func (a *App) issueDialog(ctx context.Context, u user, id int64, q url.Values, archive bool) (M, error) {
	rows, err := a.issueDetails(ctx, u, " AND i.id=?4", []any{id})
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, missing
	}
	row := rows[0]
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	if archive {
		op := str(row, "archiveAction")
		if op == "" {
			return nil, forbidden
		}
		if op != q.Get("op") || number(row["updated"]) != number(q.Get("updated")) {
			return nil, conflict("Le suivi a changé. Consultez le dernier message avant de modifier le statut.")
		}
		p.issueArchive(row, op)
	} else {
		p.issueConversation(row)
	}
	return M{"account": u.ID, "html": p.String(), "book": row["book"], "format": row["format"], "origin": row["origin"], "category": row["category"], "delegated": row["delegated"]}, nil
}

func (p *panel) issueBook(row M, details bool) {
	book := obj(row["book"])
	p.WriteString(`<div class="issueBook"><span class="issueCover"></span><div><strong>` + html.EscapeString(str(book, "title")) + "</strong><small>")
	if author := str(book, "author"); details && author != "" {
		p.WriteString(html.EscapeString(author) + " · ")
	}
	p.issueEdition(row)
	p.WriteString("</small>")
	if details {
		p.WriteString("<span>" + p.label(issueReasons[str(row, "category")]) + `</span><span data-issue-tools></span>`)
	}
	p.WriteString("</div></div>")
}
func (p *panel) issueArchive(row M, op string) {
	p.WriteString(`<form data-form="issueArchive" data-id="` + text(number(row["id"])) + `" data-updated="` + text(number(row["updated"])) + `" data-op="` + op + `">`)
	p.issueBook(row, false)
	label, glyph := "Archiver", "Archive"
	if op == "restore" {
		label, glyph = "Restaurer", "RotateCcw"
		p.paragraph("Ce signalement retrouvera sa place dans « Résolus ». Sa suppression sera annulée.")
	} else {
		p.paragraph("Le signalement quittera la liste pour tous les participants. Vous pourrez le restaurer dans « Archivés » pendant 30 jours.")
		p.WriteString(`<p class="notice">` + p.label("Après ce délai, le signalement et ses messages seront supprimés définitivement. Le livre sera conservé.") + "</p>")
	}
	p.WriteString(`<div class="issueCommands">`)
	p.button("close", "Annuler", "", "")
	p.button("", label, glyph, "")
	p.WriteString("</div></form>")
}

func (p *panel) issueConversation(row M) {
	p.WriteString(`<form data-form="issue" data-id="` + text(number(row["id"])) + `">`)
	p.issueBook(row, true)
	p.WriteString(`<div id="issueHistory" aria-live="polite"></div><label class="field">` + p.label("Message") + `<textarea name="message" rows="3" maxlength="2000" placeholder="` + p.label("Ajoutez une précision ou une réponse…") + `"></textarea></label><div class="issueCommands"></div></form>`)
}
