package core

import (
	"context"
	"html"
	"strings"
)

// Preview never fetches a remote file. releaseSpace checks the reference,
// reads the other copy and repeats the safety checks before removal.
func (a *App) storageForm(ctx context.Context, u user) (M, error) {
	items, err := a.spaceItems(ctx, u, 0)
	if err != nil {
		return nil, err
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	p.storagePreview(items)
	return M{"html": p.String()}, nil
}

func (p *panel) storagePreview(items []spaceItem) {
	if len(items) == 0 {
		p.paragraph("Aucune copie locale ne peut être retirée pour le moment.")
		p.note("Il faut une autre copie téléchargeable. Les imports en cours et les liens de téléchargement actifs sont protégés.")
		return
	}
	var total int64
	for _, item := range items {
		total += item.Bytes
	}
	p.WriteString(`<form data-form="storage">`)
	p.paragraph("Choisissez les fichiers à retirer de Lectivane. Avant chaque suppression, Lectivane relira la copie distante et comparera les deux fichiers. En cas de doute, la copie locale sera conservée.")
	p.WriteString(`<strong>` + text(len(items)) + ` · <span data-file-bytes="` + text(total) + `"></span></strong><div class="spaceList">`)
	for _, item := range items {
		size := text(item.Bytes)
		p.WriteString(`<label class="check"><input type="checkbox" name="copy" value="` + text(item.ID) + `" data-size="` + size + `" data-ref="` + html.EscapeString(item.Ref) + `">`)
		p.WriteString(`<span><span data-title>` + html.EscapeString(item.Title) + "</span><small>" + html.EscapeString(item.Author) + " · " + html.EscapeString(strings.ToUpper(item.Ext)))
		p.WriteString(` · <span data-file-bytes="` + size + `"></span></small><small data-origin="` + html.EscapeString(item.Origin) + `"></small></span></label>`)
	}
	p.WriteString(`</div><output aria-live="polite"></output><label class="check"><input type="checkbox" name="confirm" required>`)
	p.WriteString(p.label("Je confirme la suppression définitive des copies locales sélectionnées. Les bibliothèques connectées restent intactes.") + `</label><div class="actions">`)
	p.button("close", "Annuler", "", "")
	p.button("", "Supprimer les copies locales", "Trash2", "disabled")
	p.WriteString("</div></form>")
}
