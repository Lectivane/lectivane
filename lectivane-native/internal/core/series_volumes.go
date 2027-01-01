package core

import (
	"html"
	"strconv"
	"strings"
)

// Merge the ordered real positions with the implied integers. A gap does not
// need a row or a cover unless it is on the requested page.
func volumeWindow(volumes []M, through int, format string, missing bool, offset int) []M {
	rows := make([]M, 0, seriesVolumePageSize)
	next := 1
	appendRow := func(v M, number int) bool {
		if missing && str(v, format) != "" {
			return false
		}
		if offset > 0 {
			offset--
			return false
		}
		if v == nil {
			v = M{"number": strconv.Itoa(number), "provisional": true}
		}
		rows = append(rows, v)
		return len(rows) == seriesVolumePageSize
	}
	through = min(through, maxVolumes)
	for _, v := range volumes {
		n, _ := strconv.ParseFloat(str(v, "number"), 64)
		for next <= through && float64(next) < n {
			if appendRow(nil, next) {
				return rows
			}
			next++
		}
		if float64(next) == n {
			next++
		}
		if appendRow(v, 0) {
			return rows
		}
	}
	for next <= through {
		if appendRow(nil, next) {
			break
		}
		next++
	}
	return rows
}

// A copy can have a different identifier in each medium. Never mutate the
// canonical entry, which can be shared by other readers.
func volumeEdition(v M, format string) M {
	ed := obj(obj(v["editions"])[format])
	if copy := obj(obj(v["copies"])[format]); len(copy) > 0 {
		return combine(v, copy, M{"provisional": false, "title": first(str(ed, "title"), str(copy, "title")), "cover": first(str(copy, "cover"), str(ed, "cover"), str(v, "cover"))})
	}
	if v["linkedBook"] != nil || len(ed) == 0 || v[format] == "owned" || strings.HasPrefix(str(v, "id"), "series:") {
		return v
	}
	return combine(v, M{"title": ed["title"], "cover": first(str(ed, "cover"), str(v, "cover"))})
}

func (p *volumePanel) volumeStatus(css, glyph, label string) {
	p.WriteString(`<span class="status ` + css + `">`)
	p.glyph(glyph, 15)
	p.WriteString(" " + p.label(label) + "</span>")
}

func volumeCover(v M, format, genre string) M {
	// Use a known series genre only as the last hint on this thumbnail.
	if k := genreKind(genre); k != "" && format == "book" && str(v, "archiveMatch") == "" {
		v = combine(v, M{"archiveMatch": k})
	}
	return activityCover(v, format)
}

func (p *volumePanel) volumeLine(series, genre string, source M) {
	f := p.format
	v := volumeEdition(source, f)
	pos, id := str(v, "number"), str(v, "id")
	if b := obj(v["linkedBook"]); len(b) > 0 {
		p.linked = append(p.linked, b)
	}
	attrs := `data-id="` + html.EscapeString(series) + `" data-number="` + html.EscapeString(pos) + `"`
	p.WriteString(`<div class="volumeLine">`)
	end := "</div>"
	if id != "" {
		p.WriteString(`<button type="button" class="volumeTitle" data-series-book data-action="detail" data-id="` + html.EscapeString(id) + `" data-format="` + f + `">`)
		end = "</button>"
	} else {
		p.WriteString(`<div class="volumeTitle">`)
	}
	p.WriteString(`<span class="volumeArt">`)
	title := html.EscapeString(str(v, "title"))
	if yes(v["provisional"]) || title == "" {
		p.glyph("BookCopy", 23)
		title = p.label("Titre à confirmer")
	} else {
		p.WriteString(`<span data-volume-cover="` + text(len(p.covers)) + `"></span>`)
		p.covers = append(p.covers, volumeCover(v, f, genre))
	}
	p.WriteString("</span><span><small>" + p.label("Tome ") + html.EscapeString(strings.ReplaceAll(pos, ".", ",")))
	if v["audio"] == "owned" && f == "book" {
		p.WriteString(" · " + p.label("Livre audio disponible"))
	}
	if v["book"] == "owned" && f == "audio" {
		p.WriteString(" · " + p.label("Livre disponible"))
	}
	ed := obj(obj(v["editions"])[f])
	if yes(v["hardcover"]) && str(v, f) == "" {
		if len(ed) > 0 {
			p.WriteString(" · Hardcover")
		} else {
			p.WriteString(p.label(" · Édition à vérifier"))
		}
	}
	p.WriteString("</small><strong>" + title + "</strong>")
	if obj(v["copies"])[f] != nil {
		source := html.EscapeString(str(v, "provider"))
		if name := str(ed, "confirmedBy"); name != "" {
			if source != "" {
				source += " · "
			}
			source += p.label("Vérifié avec Hardcover et ") + html.EscapeString(name)
		}
		p.WriteString("<small>" + source + "</small>")
	}
	p.WriteString("</span>" + end + `<div class="actions">`)
	switch {
	case v[f] == "owned":
		p.volumeStatus("done", "CircleCheck", "En bibliothèque")
	case v[f] == "pending":
		p.volumeStatus("pending", "Clock", "Déjà demandé")
	case p.blocked:
		p.volumeStatus("rejected", "Lock", "Bloqué")
	default:
		p.button("seriesRequest", "Demander", "Plus", attrs)
	}
	provisional := yes(v["provisional"]) || strings.HasPrefix(id, "series:")
	if !p.blocked && (provisional || str(v, "title") == "") {
		p.button("findVolume", "Rechercher la fiche", "Search", attrs+` data-format="`+f+`"`)
	}
	if p.admin && (provisional || yes(v["hardcover"]) && str(v, f) == "") {
		p.WriteString(`<button type="button" class="iconBtn" data-action="seriesTitle" aria-label="` + p.label("Préciser le titre du tome ") + html.EscapeString(pos) + `" ` + attrs + `>`)
		p.glyph("Pencil", 17)
		p.WriteString("</button>")
	}
	p.WriteString("</div></div>")
}
