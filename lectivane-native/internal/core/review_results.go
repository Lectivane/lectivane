package core

import (
	"html"
	"slices"
	"strings"
)

// Render one authorised page. The confirmation dialog reuses the already
// displayed comparisons. There is no second copy of the metadata in JSON.
func reviewResults(lang string, rows []M, approved bool, count, index, pages int) string {
	p := panel{lang: lang}
	if count == 0 {
		return `<p class="reviewEmpty">` + p.label("Aucune proposition à afficher.") + "</p>"
	}
	selectable := slices.ContainsFunc(rows, func(row M) bool { return yes(row["selectable"]) })
	p.WriteString(`<div class="reviewTools"><label class="check"><input type="checkbox" name="reviewPage"`)
	if !selectable {
		p.WriteString(" disabled")
	}
	p.WriteString(">" + p.label("Sélectionner cette page") + `</label><div class="actions">`)
	if approved {
		p.reviewAction("undo", "Annuler les corrections", "", 0, true)
	} else {
		p.reviewAction("reject", "Refuser", "", 0, false)
		if selectable {
			p.reviewAction("accept", "Valider la sélection", "", 0, true)
		}
	}
	p.WriteString(`</div></div><div class="reviewStatus" aria-live="polite">` + text(count) + " " + p.label("propositions") + "</div>")
	for _, row := range rows {
		p.reviewSuggestion(row)
	}
	if pages > 1 {
		p.WriteString(`<div class="reviewPages">`)
		page := func(dir, label, glyph string, disabled bool) {
			p.WriteString(`<button type="button" class="btn compact" data-action="mcp-` + dir + `"`)
			if disabled {
				p.WriteString(" disabled")
			}
			p.WriteString(">")
			p.glyph(glyph, 17)
			p.WriteString(p.label(label) + "</button>")
		}
		page("prev", "Précédent", "ChevronLeft", index == 0)
		p.WriteString("<span>" + text(index+1) + " / " + text(pages) + "</span>")
		page("next", "Suivant", "ChevronRight", index+1 >= pages)
		p.WriteString("</div>")
	}
	return p.String()
}

func (p *panel) reviewAction(decision, label, glyph string, id int64, primary bool) {
	p.WriteString(`<button type="button" class="btn compact`)
	if primary {
		p.WriteString(" primary")
	}
	if id > 0 {
		p.WriteString(`" data-action="mcp-review" data-id="` + text(id) + `"`)
	} else {
		p.WriteString(`" data-action="mcp-batch" disabled`)
	}
	p.WriteString(` data-decision="` + decision + `">`)
	if glyph != "" {
		p.glyph(glyph, 17)
	}
	p.WriteString(p.label(label) + "</button>")
}

func (p *panel) reviewSuggestion(r M) {
	old := obj(r["current"])
	id := number(r["id"])
	p.WriteString(`<article class="mcpRow"><div class="reviewLead"><label class="reviewTitle"><input type="checkbox" name="reviewId" value="` + text(id) + `"`)
	if !yes(r["selectable"]) {
		p.WriteString(" disabled")
	}
	p.WriteString("><span><strong>" + html.EscapeString(first(str(old, "title"), interfaceText(p.lang, "Fiche indisponible"))) + "</strong><small>")
	if author := str(old, "author"); author != "" {
		p.WriteString(html.EscapeString(author) + " · ")
	}
	// The browser has the current server labels including any recent rename.
	p.WriteString(`<span data-review-origin="` + html.EscapeString(str(r, "origin")) + `"></span>`)
	if isbn := str(old, "isbn"); isbn != "" {
		p.WriteString(" · " + html.EscapeString(isbn))
	}
	p.WriteString("</small></span></label>")
	tier, score := "", p.label("Sans indice")
	if r["confidence"] != nil {
		n := number(r["confidence"])
		score = text(n) + " / 100"
		if n >= 90 {
			tier = "strong"
		} else if n >= 80 {
			tier = "medium"
		}
	}
	p.WriteString(`<span class="confidence" data-tier="` + tier + `" title="` + p.label("Indice de confiance") + `">` + score + "</span></div>")
	if yes(r["stale"]) {
		p.WriteString(`<small class="invalidReview">` + p.label("La fiche a changé. Demandez une nouvelle proposition.") + "</small>")
	}
	if yes(r["replaces"]) {
		p.WriteString(`<small class="invalidReview">` + p.label("La validation remplacera la correction précédente pour cet exemplaire.") + "</small>")
	}
	if edition, ok := r["edition"].(string); ok {
		p.WriteString(`<small class="invalidReview"><strong>` + p.label("Illustration à vérifier · édition sans ISBN") + "</strong> · " + html.EscapeString(edition) + "<br>" + p.label("Vérifiez l’image avant de la valider individuellement. Seule la jaquette changera dans Lectivane.") + "</small>")
	}
	changes, _ := r["fields"].([]reviewChange)
	p.reviewComparison(changes, yes(r["approved"]))
	engine := "MCP"
	if r["engine"] == "local" {
		engine = p.label("Analyse locale")
	}
	p.WriteString(`<div class="reviewFoot"><small>` + engine + " · " + html.EscapeString(str(r, "explanation")) + `</small><div class="actions">`)
	if yes(r["approved"]) {
		p.reviewAction("undo", "Annuler la correction", "RotateCcw", id, false)
	} else {
		p.reviewAction("reject", "Refuser", "X", id, false)
		if yes(r["valid"]) {
			p.reviewAction("accept", "Valider", "Check", id, true)
		}
	}
	p.WriteString("</div></div></article>")
}

func (p *panel) reviewComparison(fields []reviewChange, approved bool) {
	heading := "Après validation"
	if approved {
		heading = "Après"
	}
	p.WriteString(`<div class="compareRows"><div class="compareHeading"><b>` + p.label("Avant") + "</b><b>" + p.label(heading) + "</b></div>")
	for _, f := range fields {
		marked := func(value string) string {
			if value != "" {
				value = "<mark>" + html.EscapeString(value) + "</mark>"
			}
			return html.EscapeString(f.Prefix) + value + html.EscapeString(f.Suffix)
		}
		var before, after string
		if strings.HasPrefix(f.Cover, "https://") {
			before = html.EscapeString(f.Before)
			after = `<a href="` + html.EscapeString(f.Cover) + `" target="_blank" rel="noopener noreferrer">` + html.EscapeString(f.After) + "</a>"
		} else {
			before, after = marked(f.Before), marked(f.After)
		}
		p.WriteString(`<div class="compareField"><small>` + html.EscapeString(f.Label) + `</small><div class="compareOld">` + before + `</div><div class="compareNew">` + after + "</div></div>")
	}
	p.WriteString("</div>")
}
