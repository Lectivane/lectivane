package core

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

type volumeDisplay struct {
	format                                      string
	page                                        int
	missing, admin, blocked, canMerge, provider bool
}

type volumePanel struct {
	panel
	volumeDisplay
	covers, linked []M
}

func (s *shelfSeries) volumeDisplay(lang string, opts volumeDisplay) M {
	p := volumePanel{lang: lang, volumeDisplay: opts, covers: []M{}, linked: []M{}}
	info := s.describe()
	summary := obj(info["counts"])[opts.format].(seriesSummary)
	p.WriteString(`<section class="seriesView">`)
	p.seriesHeading(s)
	p.seriesProgress(s, summary)
	if opts.provider {
		p.seriesProvider(s)
	}
	if s.total == 0 && number(s.metadata["through"]) == 0 {
		p.WriteString(`<p class="seriesNote">` + p.label("Le total est inconnu. Seuls les numéros absents jusqu’au dernier tome repéré sont proposés.") + "</p>")
	}
	p.WriteString(`<div class="seriesTools"><div class="segments">`)
	p.volumeSegment("seriesMissing", "all", "Tous les tomes", "", !opts.missing, summary.All)
	p.volumeSegment("seriesMissing", "missing", "Manquants", "", opts.missing, summary.Missing)
	p.WriteString("</div></div>")
	total := summary.All
	if opts.missing {
		total = summary.Missing
	}
	pages := max(1, (total+seriesVolumePageSize-1)/seriesVolumePageSize)
	index := min(opts.page, pages-1)
	p.WriteString(`<div class="volumeList">`)
	if total == 0 {
		p.WriteString(`<p class="seriesNote">` + p.label("Aucun tome à afficher.") + "</p>")
	}
	for _, v := range volumeWindow(info["volumes"].([]M), s.through, opts.format, opts.missing, index*seriesVolumePageSize) {
		p.volumeLine(s.id, str(info, "genre"), v)
	}
	p.WriteString("</div>")
	if pages > 1 {
		p.pageNavigation("seriesVolumePage", "Tous les tomes", index, pages)
	}
	if loose := info["unplaced"].([]M); len(loose) > 0 {
		p.WriteString("<h3>" + p.label("Tomes sans numéro") + `</h3><p class="seriesNote">` + p.label("Ces livres sont exclus des demandes groupées.") + "</p>")
		for _, v := range loose {
			p.WriteString(`<button type="button" class="btn link" data-series-book data-action="detail" data-id="` + html.EscapeString(str(v, "id")) + `">`)
			p.glyph("BookOpen", 16)
			p.WriteString(html.EscapeString(str(v, "title")) + "</button>")
		}
	}
	p.WriteString("</section>")
	return M{"id": s.id, "page": index, "html": p.String(), "linked": p.linked, "covers": p.covers, "format": opts.format}
}

func (p *volumePanel) seriesHeading(s *shelfSeries) {
	attr := `data-id="` + html.EscapeString(s.id) + `"`
	p.button("seriesBack", "Toutes les séries", "ArrowLeft", "")
	p.WriteString(`<div class="pageHead"><h1>` + html.EscapeString(s.name) + "</h1>")
	if p.admin {
		p.WriteString(`<div class="actions">`)
		if p.canMerge {
			p.button("seriesMerge", "Fusionner", "Link2", attr)
		}
		p.button("seriesEdit", "Modifier la série", "Pencil", attr)
		p.WriteString("</div>")
	}
	p.WriteString("</div>")
	if p.admin && s.separate {
		p.button("seriesResume", "Réactiver le rapprochement automatique", "Link2", attr)
	}
	if len(s.aliases) == 0 {
		return
	}
	heading := p.label("1 autre appellation")
	if len(s.aliases) > 1 {
		heading = text(len(s.aliases)) + p.label(" autres appellations")
	}
	p.WriteString(`<details class="seriesAliases"><summary>` + heading + "</summary>")
	for _, a := range s.aliases {
		label := "Rapprochement automatique"
		if yes(a["manual"]) {
			label = "Fusion manuelle"
		} else if yes(a["partial"]) {
			label = "Tome identifié par son titre"
		}
		p.WriteString("<div><span>" + html.EscapeString(str(a, "name")) + "<small>" + p.label(label))
		if n := number(a["shift"]); n != 0 {
			p.WriteString(p.label(" · décalage de ") + text(n))
		}
		p.WriteString("</small></span>")
		if p.admin {
			p.button("seriesUndo", "Dissocier", "Link2", `data-id="`+html.EscapeString(str(a, "id"))+`"`)
		}
		p.WriteString("</div>")
	}
	p.WriteString("</details>")
}

func (p *volumePanel) volumeSegment(action, id, label, icon string, active bool, total int) {
	p.WriteString(`<button type="button" data-action="` + action + `" data-id="` + id + `" aria-pressed="` + strconv.FormatBool(active) + `">`)
	if icon != "" {
		p.glyph(icon, 16)
	}
	p.WriteString(p.label(label))
	if total > 0 {
		p.WriteString(`<span class="tabCount">` + text(total) + "</span>")
	}
	p.WriteString("</button>")
}

func (p *volumePanel) tomeCount(n int) string {
	word := "tomes"
	if n == 1 {
		word = "tome"
	}
	return text(n) + " " + p.label(word)
}
func (p *volumePanel) seriesProgress(s *shelfSeries, c seriesSummary) {
	by := html.EscapeString(s.author)
	if by == "" {
		by = p.label("Série")
	}
	p.WriteString(`<div class="seriesInfo"><div><h3>` + by + `</h3><span class="seriesProgress"><span>` + text(c.Owned) + " " + p.label("sur") + " " + text(c.All) + " " + p.label("en bibliothèque"))
	if c.Pending > 0 {
		p.WriteString(" · " + text(c.Pending) + p.label(" en attente"))
	}
	p.WriteString(`</span><progress max="` + text(max(1, c.All)) + `" value="` + text(c.Owned) + `" aria-label="` + p.label("Tomes en bibliothèque") + `"></progress><small>`)
	switch {
	case s.total > 0:
		p.WriteString(p.label("Total indiqué · ") + p.tomeCount(s.total))
	case s.through > 0:
		p.WriteString(p.label("Jusqu’au tome ") + text(s.through) + p.label(" · total inconnu"))
	default:
		p.WriteString(p.label("Total inconnu"))
	}
	p.WriteString(`</small></span></div><div class="seriesCommands"><div class="segments">`)
	label := "Livres"
	switch s.requestKind("book") {
	case "manga":
		label = "Mangas"
	case "bd":
		label = "BD"
	}
	p.volumeSegment("seriesMedium", "book", label, "BookOpen", p.format == "book", 0)
	p.volumeSegment("seriesMedium", "audio", "Livres audio", "Headphones", p.format == "audio", 0)
	p.WriteString("</div>")
	switch {
	case p.blocked:
		p.WriteString("<small>")
		p.glyph("Lock", 15)
		p.WriteString(" " + p.label("Demandes bloquées pour ce format") + "</small>")
	case c.Missing > 0:
		p.WriteString(`<button type="button" data-action="seriesRequest" class="btn primary" data-id="` + html.EscapeString(s.id) + `">`)
		p.glyph("ListChecks", 17)
		p.WriteString(p.label("Demander les manquants (") + text(c.Missing) + ")</button>")
	default:
		p.volumeStatus("done", "Check", "Aucun manque connu")
	}
	p.WriteString("</div></div>")
}

var seriesProviderSlug = regexp.MustCompile(`^[-_a-zA-Z0-9]+$`)

func (p *volumePanel) seriesProvider(s *shelfSeries) {
	m := s.metadata
	p.WriteString(`<div class="seriesSource"><div role="status">`)
	if slug := str(m, "slug"); seriesProviderSlug.MatchString(slug) {
		p.WriteString(`<a href="https://hardcover.app/series/` + slug + `" target="_blank" rel="noopener noreferrer">Hardcover `)
		p.glyph("ExternalLink", 14)
		p.WriteString("</a>")
	} else {
		p.WriteString("<b>Hardcover</b>")
	}
	p.WriteString(` · <span data-enrichment>`)
	switch {
	case m["status"] == "error":
		p.WriteString(p.label("Service indisponible. Les données précédentes restent visibles."))
	case m["status"] == "unmatched":
		p.WriteString(p.label("Aucune correspondance fiable."))
		if p.admin {
			p.WriteString(" " + p.label("Vous pouvez indiquer le lien dans « Modifier la série »."))
		}
	case number(m["through"]) > 0:
		status := "total final inconnu"
		if yes(m["complete"]) {
			status = "série terminée"
		}
		p.WriteString(p.tomeCount(int(number(m["through"]))) + " · " + p.label(status) + p.label(" · éditions ") + html.EscapeString(strings.ToUpper(s.lang)))
	default:
		p.WriteString(p.label("Compléter les tomes et les couvertures"))
	}
	p.WriteString("</span></div>")
	if p.admin {
		p.button("seriesRefresh", "Actualiser", "RefreshCw", `data-id="`+html.EscapeString(s.id)+`"`)
	}
	p.WriteString("</div>")
}
