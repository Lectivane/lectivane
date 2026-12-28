package core

import (
	"context"
	"database/sql"
	"errors"
	"html"
	"net/url"
	"slices"
	"strings"
)

type seriesEditor struct {
	series                       *shelfSeries
	book                         M
	source, position, linkedName string
	linked                       bool
	choices                      []*shelfSeries
}

// Read the same personal shelf as the series screen. Attaching a book used
// to require sending every volume and edition for the series name picker.
func (a *App) seriesForm(ctx context.Context, u user, q url.Values) (M, error) {
	if u.Admin != 1 {
		return nil, forbidden
	}
	action := q.Get("action")
	if !among(action, "edit", "title", "merge", "undo", "attach", "reset", "unlink") {
		return nil, invalid
	}
	id, bookID := q.Get("id"), q.Get("book")
	if (action == "attach" || action == "unlink") != (bookID != "") {
		return nil, invalid
	}
	if action == "title" && volumeNumber(q.Get("number")) == "" {
		return nil, invalid
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	edit := seriesEditor{source: q.Get("source")}
	if action == "title" {
		edit.position = volumeNumber(q.Get("number"))
	}
	if bookID != "" {
		var raw, linkedID, linkedPos string
		err = tx.QueryRowContext(ctx, `SELECT b.data,coalesce(l.series_id,''),coalesce(l.position,''),coalesce(c.name,'') FROM books b LEFT JOIN series_links l ON l.book_id=b.id LEFT JOIN series_catalog c ON c.id=l.series_id WHERE b.id=?`, bookID).Scan(&raw, &linkedID, &linkedPos, &edit.linkedName)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, missing
		}
		if err != nil {
			return nil, err
		}
		edit.book = decode(raw)
		edit.linked = linkedID != ""
		id = first(linkedID, str(edit.book, "seriesId"))
		edit.position = first(linkedPos, str(edit.book, "seriesNumber"))
		if action == "unlink" && !edit.linked {
			return nil, missing
		}
	}
	list, err := readSeries(ctx, tx, u.ID, "")
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	edit.series = list[id]
	if edit.series == nil && id != "" {
		for _, s := range list {
			if s.hasAlias(id) {
				edit.series = s
				break
			}
		}
	}
	if edit.series == nil && action != "attach" && (action != "edit" || id != "") {
		return nil, missing
	}
	if action == "edit" && id == "" || action == "attach" || action == "merge" {
		for _, s := range list {
			edit.choices = append(edit.choices, s)
		}
		slices.SortFunc(edit.choices, func(a, b *shelfSeries) int {
			if a.name == b.name {
				return strings.Compare(a.id, b.id)
			}
			return strings.Compare(a.name, b.name)
		})
	}
	var title string
	switch action {
	case "merge":
		title = "Fusionner deux séries"
		p.seriesMerge(edit)
	case "undo":
		if !edit.series.hasAlias(edit.source) {
			return nil, missing
		}
		title = "Dissocier cette série ?"
		p.WriteString(`<form data-form="seriesUndo" data-id="` + html.EscapeString(edit.series.id) + `"><input type="hidden" name="source" value="` + html.EscapeString(edit.source) + `">`)
		p.paragraph("Les deux séries retrouveront leur numérotation d’origine. Les demandes sont conservées.")
		p.button("", "Dissocier", "Link2", "")
		p.WriteString("</form>")
	case "reset", "unlink":
		title = "Réinitialiser la série ?"
		if edit.linked {
			title = "Retirer ce rattachement ?"
		}
		p.seriesReset(edit)
	default:
		switch {
		case action == "attach":
			title = "Rattacher à une série"
		case action == "title":
			title = "Préciser le titre"
		case edit.series != nil:
			title = "Modifier la série"
		default:
			title = "Ajouter une série"
		}
		p.seriesSave(edit)
	}
	return M{"title": interfaceText(p.lang, title), "html": p.String()}, nil
}

func (s *shelfSeries) hasAlias(id string) bool {
	return id != "" && slices.ContainsFunc(s.aliases, func(v M) bool { return str(v, "id") == id })
}

func (p *panel) seriesMerge(edit seriesEditor) {
	target := edit.series
	p.WriteString(`<form data-form="seriesMerge" data-id="` + html.EscapeString(target.id) + `"><p>` + p.label("Les tomes rejoindront ") + "<strong>" + html.EscapeString(target.name) + "</strong>" + p.label(" pour tous les lecteurs. Les fichiers d’origine resteront intacts.") + "</p>")
	p.WriteString(`<label class="field">` + p.label("Série à rattacher") + `<select name="source" required><option value="">` + p.label("Choisir une série") + "</option>")
	// Stable partition avoids recomputing the author signature on each comparison.
	var preferred, others strings.Builder
	writer := authorSignature(target.author)
	for _, s := range edit.choices {
		if s.id == target.id {
			continue
		}
		out := &others
		if authorSignature(s.author) == writer {
			out = &preferred
		}
		label := s.name
		if s.author != "" {
			label += " · " + s.author
		}
		out.WriteString(`<option value="` + html.EscapeString(s.id) + `">` + html.EscapeString(label) + "</option>")
	}
	p.WriteString(preferred.String())
	p.WriteString(others.String())
	p.WriteString("</select></label>")
	p.field("shift", "Décalage des numéros", "number", "0", `required min="-2000" max="2000" step="1"`)
	p.note("Gardez 0 pour conserver les numéros. Avec −13, le tome 16 devient le tome 3.")
	p.WriteString(`<div id="mergePreview" role="status"></div>`)
	p.button("", "Confirmer la fusion", "Link2", "")
	p.WriteString("</form>")
}

func (p *panel) seriesSave(edit seriesEditor) {
	book, s := edit.book, edit.series
	name, author, total, reference, title := "", "", "", "", ""
	if s != nil {
		name, author, reference = s.name, s.author, s.reference
		n := int64(s.total)
		if local, ok := s.metadata["localTotal"]; ok {
			n = number(local)
		}
		if n > 0 {
			total = text(n)
		}
		if book == nil && edit.position != "" {
			if v := s.numbered[edit.position]; v != nil {
				b, _ := v.displayBooks()
				if !yes(b["provisional"]) {
					title = str(b, "title")
				}
			}
		}
	}
	bookID := html.EscapeString(str(book, "id"))
	p.WriteString(`<form data-form="seriesSave" data-id="` + bookID + `">`)
	if book != nil {
		p.WriteString("<h3>" + html.EscapeString(str(book, "title")) + "</h3>")
	}
	attrs := `required maxlength="180" `
	if s != nil && book == nil {
		attrs += "readonly"
	} else {
		attrs += `list="seriesNames"`
	}
	p.field("name", "Nom de la série", "text", first(name, str(book, "seriesName")), attrs)
	if len(edit.choices) > 0 {
		p.WriteString(`<datalist id="seriesNames">`)
		for _, item := range edit.choices {
			p.WriteString(`<option value="` + html.EscapeString(item.name) + `"></option>`)
		}
		p.WriteString("</datalist>")
	}
	p.field("author", "Auteur ou autrice", "text", first(author, str(book, "author")), `maxlength="250"`)
	p.WriteString(`<div class="fieldGrid">`)
	if book != nil || edit.position != "" {
		attrs = `inputmode="decimal" required placeholder="` + p.label("Ex. 2 ou 1,5") + `"`
		if book == nil {
			attrs += " readonly"
		}
		p.field("number", "Numéro du tome", "text", edit.position, attrs)
	}
	if total == "" && number(book["seriesTotal"]) > 0 {
		total = str(book, "seriesTotal")
	}
	p.field("total", "Nombre total de tomes", "number", total, `min="1" max="2000" placeholder="`+p.label("Automatique")+`"`)
	p.WriteString("</div>")
	if book == nil {
		if edit.position == "" {
			p.field("reference", "Lien ou numéro de série Hardcover (facultatif)", "text", reference, `placeholder="https://hardcover.app/series/dune" maxlength="190"`)
		} else {
			p.field("title", "Titre du tome", "text", title, `required maxlength="300"`)
		}
	}
	p.note("Laissez le total vide pour utiliser les métadonnées. Une valeur saisie ici est prioritaire. Ces réglages sont partagés avec les lecteurs et conservés lors des synchronisations.")
	p.save()
	if s != nil && s.managed && book == nil && edit.position == "" {
		p.button("seriesReset", "Supprimer les réglages manuels", "RotateCcw", `data-id="`+html.EscapeString(s.id)+`"`)
	}
	if edit.linked {
		p.button("seriesUnlink", "Retirer ce rattachement", "X", `data-id="`+bookID+`"`)
	}
	p.WriteString("</form>")
}

func (p *panel) seriesReset(edit seriesEditor) {
	name := html.EscapeString(first(edit.linkedName, edit.series.name))
	p.WriteString(`<form data-form="seriesReset" data-id="` + html.EscapeString(str(edit.book, "id")) + `"><input type="hidden" name="name" value="` + name + `"><input type="hidden" name="number" value="` + html.EscapeString(edit.position) + `">`)
	msg := "Le total et les rattachements manuels seront retirés pour tous les lecteurs."
	if edit.linked {
		msg = "Ce livre retrouvera ses métadonnées d’origine."
	}
	p.WriteString("<p>" + name + " · " + p.label(msg) + " " + p.label("Les livres et les demandes seront conservés.") + "</p>")
	p.button("", "Confirmer", "Check", "")
	p.WriteString("</form>")
}
