package core

import (
	"cmp"
	"html"
	"slices"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// Preserve the French numeric ordering of the chooser. A rank only
// influences placement, never the selection submitted by the user.
func (p *panel) torrentSelection(job, book M, files []M) {
	if len(files) == 0 {
		p.paragraph("Aucun fichier terminé ne correspond au numéro demandé. Vous pouvez rechercher une autre source.")
		p.button("choose", "Choisir la source", "Search", `data-id="`+text(number(job["id"]))+`"`)
		return
	}
	order := collate.New(language.French, collate.Numeric)
	slices.SortStableFunc(files, func(x, y M) int {
		if rank := cmp.Compare(number(y["rank"]), number(x["rank"])); rank != 0 {
			return rank
		}
		return order.CompareString(str(x, "name"), str(y, "name"))
	})
	p.requestStart("keepTorrent", job)
	p.WriteString("<div><strong>" + html.EscapeString(str(book, "title")) + "</strong><small>" + html.EscapeString(str(book, "author")) + "</small></div>")
	hint := "Vérifiez le titre et le numéro avant de valider la demande. Les imports et l’envoi par mail suivront les réglages habituels."
	submit := "Valider et récupérer ce tome"
	if job["status"] == "done" {
		hint = "Seul le fichier choisi sera conservé dans Lectivane. Vous pourrez ensuite relancer l’import."
		submit = "Conserver dans Lectivane"
	}
	p.WriteString("<p>" + p.label(hint) + " " + p.label("Le torrent restera intact.") + "</p>")
	if len(files) > 5 {
		p.WriteString("<label>" + p.label("Filtrer les fichiers") + `<input type="search" data-file-filter autocomplete="off" placeholder="` + p.label("Titre ou numéro du tome") + `" autofocus></label>`)
	}
	unit := "fichier"
	if len(files) > 1 {
		unit = "fichiers"
	}
	p.WriteString(`<fieldset class="torrentChoices"><legend>` + text(len(files)) + " " + p.label(unit) + " " + p.label("dans qBittorrent") + "</legend>")
	for _, file := range files {
		p.torrentFileOption(file)
	}
	p.WriteString(`<small hidden data-no-files>` + p.label("Aucun fichier ne correspond au filtre.") + `</small></fieldset>`)
	p.button("", submit, "Download", "disabled")
	p.WriteString(`<small role="status"></small></form>`)
}

func (p *panel) torrentFileOption(file M) {
	p.WriteString(`<label class="torrentChoice"><input name="ref" value="` + html.EscapeString(str(file, "ref")) + `" type="radio" required><span>` + html.EscapeString(str(file, "name")) + "<small>")
	size := number(file["bytes"])
	if size > 0 {
		p.WriteString(`<span data-file-bytes="` + text(size) + `"></span>`)
	}
	if pack := str(file, "pack"); pack != "" {
		if size > 0 {
			p.WriteString(" · ")
		}
		p.WriteString(html.EscapeString(pack))
	}
	p.WriteString("</small></span>")
	switch number(file["rank"]) {
	case 3:
		p.WriteString(`<small class="positive">` + p.label("Titre et numéro") + "</small>")
	case 2:
		p.note("Vérifiez le numéro")
	case 1:
		p.note("Vérifiez le titre")
	}
	p.WriteString("</label>")
}
