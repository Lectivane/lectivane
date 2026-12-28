package core

import (
	"context"
	"html"
	"net/url"
	"strings"
	"time"
)

var referenceSources = map[string]string{
	"comicvine": "Comic Vine", "applebooks": "Apple Books France", "hardcover": "Hardcover", "google": "Google Books", "bnf": "BnF", "openlibrary": "Open Library", "gutenberg": "Project Gutenberg", "librivox": "LibriVox", "anilist": "AniList", "jikan": "Jikan", "mangadex": "MangaDex",
}

func (a *App) referenceLanguage(u user, s *shelfSeries) string {
	lang := a.language(u.ID)
	if lang == "any" {
		return first(s.lang, "any")
	}
	return lang
}

// A manual Comic Vine lookup can also resolve a misclassified comic.
func supportsReference(key, format, genre, lang string, explicit bool) bool {
	switch key {
	case "comicvine":
		return format == "book" && (explicit || genre == "bd")
	case "bnf", "gutenberg":
		return format == "book"
	case "librivox":
		return format == "audio"
	case "mangadex", "anilist", "jikan":
		return format == "book" && genre == "manga" && (key == "mangadex" || lang == "any")
	default:
		return true
	}
}

func (a *App) referenceForm(ctx context.Context, u user, q url.Values) (M, error) {
	k := editionCopy{q.Get("origin"), q.Get("id"), q.Get("format"), q.Get("revision")}
	if k.id == "" || !among(k.format, "audio", "book") {
		return nil, invalid
	}
	var s *shelfSeries
	var pos string
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	attrs := `data-id="` + html.EscapeString(k.id) + `" data-format="` + k.format + `"`
	if k.origin != "" {
		original, correction, e := a.readEdition(ctx, u, k)
		if e != nil {
			return nil, e
		}
		s, pos = editionSeries(original)
		attrs += ` data-origin="` + html.EscapeString(k.origin) + `" data-revision="` + html.EscapeString(k.revision) + `"`
		p.WriteString(`<section class="editionEditor"><div data-current-edition></div>`)
		p.note("Seule la fiche de cet exemplaire dans Lectivane changera pour les lecteurs. Le fichier, le numéro du tome et la bibliothèque d’origine seront conservés.")
		p.WriteString(`<details><summary>` + p.label("Corriger uniquement l’année") + `</summary><form data-form="editionYear" ` + attrs + `>`)
		applyEdition(original, correction, k.format, k.revision)
		p.field("year", "Année de cette édition", "number", str(original, "year"), `min="1000" max="`+text(time.Now().Year()+5)+`" required`)
		p.button("", "Enregistrer l’année", "Check", "")
		p.WriteString("</form></details>")
		if k.revision != "" {
			p.button("restoreEdition", "Restaurer la fiche d’origine", "RotateCcw", attrs)
		}
		p.WriteString("<h3>" + p.label("Rechercher une autre édition") + "</h3>")
	} else {
		pos = volumeNumber(q.Get("number"))
		if len(k.id) != 64 || pos == "" {
			return nil, invalid
		}
		shelves, e := a.seriesSnapshot(ctx, u.ID, k.id)
		if e != nil {
			return nil, e
		}
		s = shelves[k.id]
		if s == nil || !s.includes(pos) {
			return nil, missing
		}
	}
	lang, genre := a.referenceLanguage(u, s), genreKind(s.comicGenre())
	choices := []formOption{{"", "Toutes les sources actives"}}
	for _, id := range searchIDs {
		if supportsReference(id, k.format, genre, lang, true) && a.on(id) {
			choices = append(choices, formOption{id, first(referenceSources[id], id)})
		}
	}
	p.WriteString(`<form data-form="volumeLookup" ` + attrs + ` data-number="` + html.EscapeString(pos) + `">`)
	if k.origin == "" {
		p.WriteString("<div><strong>" + html.EscapeString(s.name) + " · " + p.label("Tome ") + html.EscapeString(strings.ReplaceAll(pos, ".", ",")) + "</strong><small>" + html.EscapeString(s.author) + "</small></div>")
	}
	if len(choices) > 1 {
		p.WriteString(`<div class="fieldGrid">`)
		p.choose("provider", "Source", "", choices...)
		p.field("q", "Mots-clés facultatifs", "search", "", `maxlength="140" placeholder="`+p.label("Titre, auteur ou ISBN")+`"`)
		p.WriteString("</div>")
		p.button("", "Relancer la recherche", "Search", "")
	} else {
		p.paragraph("Aucune source de métadonnées active pour ce format.")
	}
	p.WriteString(`<div class="volumeResults" aria-live="polite"></div></form>`)
	if k.origin != "" {
		p.WriteString("</section>")
	}
	return M{"html": p.String()}, nil
}

// Keep the original result intact. The browser only needs the cover and,
// for a correction, enough data to compare the two editions locally.
func (p *panel) referenceChoices(data M, correcting, admin bool, format string) M {
	books, _ := data["books"].([]M)
	problems, _ := data["errors"].([]string)
	if yes(data["cached"]) {
		p.note("Fiches déjà connues de Lectivane. Relancez la recherche pour interroger les sources.")
	}
	if len(problems) > 0 {
		p.WriteString("<small>" + p.label("Sources indisponibles · ") + html.EscapeString(strings.Join(problems, ", ")) + "</small>")
	}
	switch {
	case correcting && len(books) == 0:
		p.paragraph("Aucune édition compatible trouvée. Essayez l’ISBN ou corrigez uniquement l’année.")
	case correcting:
		p.note("Vérifiez le titre et la date. La numérotation peut varier selon l’édition.")
	case len(books) == 0:
		p.paragraph("Aucune fiche confirmée pour cette série et ce numéro. Essayez le titre du tome ou son ISBN.")
	default:
		hint := "Seul un administrateur peut confirmer la fiche de la série."
		if admin {
			hint = "Le choix sera partagé avec les lecteurs et les demandes en attente. Aucun transfert ne sera lancé."
		}
		p.WriteString("<small>" + p.label("Les éditions peuvent numéroter les albums différemment.") + " " + p.label(hint) + "</small>")
	}
	items := make([]M, 0, len(books))
	for _, b := range books {
		p.referenceLine(b, correcting, admin)
		item := M{}
		for _, key := range []string{"id", "title", "cover", "art", "isbn", "formats", format + "Edition", "author", "provider", "year", "publisher"} {
			if b[key] != nil {
				item[key] = b[key]
			}
		}
		items = append(items, item)
	}
	return M{"books": items, "lookup": data["lookup"], "html": p.String()}
}

func (p *panel) referenceLine(b M, correcting, admin bool) {
	p.WriteString(`<article class="referenceChoice"><span class="volumeArt"></span><div><small>`)
	if str(b, "provider") == "Comic Vine" {
		p.WriteString(`<a href="https://comicvine.gamespot.com/" target="_blank" rel="noopener noreferrer">Comic Vine</a> · ` + p.label("Langue à vérifier"))
	} else {
		p.WriteString(html.EscapeString(str(b, "provider")))
	}
	p.WriteString("</small><strong>" + html.EscapeString(str(b, "title")) + "</strong><small>")
	p.WriteString(first(html.EscapeString(str(b, "year")), p.label("Année inconnue")))
	for _, key := range []string{"publisher", "isbn", "language", "author"} {
		if val := str(b, key); val != "" {
			if key == "isbn" {
				val = "ISBN " + val
			}
			p.WriteString(" · " + html.EscapeString(val))
		}
	}
	p.WriteString("</small>")
	if admin || correcting {
		action := "linkVolume"
		if correcting {
			action = "compareEdition"
		}
		p.button(action, "Choisir cette édition", "Link2", `data-id="`+html.EscapeString(str(b, "id"))+`"`)
	}
	p.WriteString("</div></article>")
}
