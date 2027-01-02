package core

import (
	"html"
	"slices"
	"strings"
)

// The browser sorts and filters the visible fields locally. Authorization
// still belongs to the single-use ticket, rechecked at submission.
type offerView struct {
	lang                                       string
	request                                    int64
	inline, suggest, admin, approving, pending bool
}

func (v offerView) message(counts map[string]int, failed bool) string {
	tr := func(label string) string { return interfaceText(v.lang, label) }
	if v.inline {
		if failed {
			return tr("Aucun fichier trouvé auprès des sources disponibles.")
		}
		return tr("Aucun fichier trouvé pour cette recherche.")
	}
	var reasons []string
	for _, d := range []formOption{{"blocked", "type non autorisé"}, {"comic", "BD ou manga"}, {"format", "autre format"}, {"pack", "lot de plusieurs titres"}, {"chapter", "chapitre isolé"}, {"derivative", "série dérivée"}, {"edition", "titre, auteur ou tome différent"}, {"language", "autre langue"}, {"unknown", "langue non précisée"}, {"invalid", "lien inutilisable"}} {
		if count := counts[d.value]; count > 0 {
			reasons = append(reasons, text(count)+" × "+tr(d.label))
		}
	}
	if len(reasons) == 0 {
		source := tr("La recherche")
		if v.suggest {
			source = "Prowlarr"
		}
		return source + " " + tr("n’a renvoyé aucun fichier pour cette recherche. Essayez un titre plus court avec « Affiner ».")
	}
	hint := "Utilisez « Affiner » pour essayer d’autres mots."
	if counts["unknown"] > 0 {
		hint = "Pour vérifier les fichiers sans langue indiquée, choisissez « Toutes les langues » dans les filtres."
	}
	return tr("Fichiers écartés") + " · " + strings.Join(reasons, " · ") + ". " + tr(hint)
}

func (v offerView) card(r M) M {
	title := first(str(r, "title"), str(r, "name"))
	source := str(defs.SourceNames, str(r, "source"))
	if r["source"] == "usenet" {
		source = "Usenet"
	}
	lang := str(r, "language")
	name := first(interfaceText(v.lang, langNames[lang]), lang)
	row := M{"title": title, "ticket": r["ticket"], "source": interfaceText(v.lang, source), "size": r["size"]}
	for _, field := range []string{"seeds", "indexer", "category", "ext", "type", "checkAuthor"} {
		if r[field] != nil && r[field] != "" {
			row[field] = r[field]
		}
	}
	if v.inline && str(r, "author") != "" {
		row["author"] = r["author"]
	}
	for _, field := range []string{"strongMatch", "direct", "requireAck", "distant", "otherFormat"} {
		if yes(r[field]) {
			row[field] = true
		}
	}
	if name != "" {
		row["lang"] = name
	}
	if str(r, "match") != "" {
		row["match"] = interfaceText(v.lang, str(r, "match"))
	}
	if evidence := str(r, "comparison"); evidence != "" {
		if r["source"] == "torrent" && !yes(r["distant"]) && !yes(r["otherFormat"]) {
			level := "Correspondance probable"
			if yes(r["reliable"]) {
				level = "Correspondance fiable"
			}
			row["match"] = interfaceText(v.lang, level)
		}
		if n := str(r, "detectedVolume"); n != "" {
			// A bare series number is an observation, not a confirmed volume.
			if !yes(r["volumeConfirmed"]) {
				row["match"] = strings.ReplaceAll(interfaceText(v.lang, "Tome {n} à vérifier"), "{n}", n)
				if !yes(r["ambiguousVolume"]) {
					evidence = interfaceText(v.lang, "Correspondance probable") + " · " + interfaceText(v.lang, "Titre et auteur retrouvés · Tome absent de la fiche")
				}
			} else {
				evidence = strings.ReplaceAll(interfaceText(v.lang, "Titre et auteur retrouvés · Tome {n} confirmé"), "{n}", n)
				if source := str(r, "volumeSource"); source != "" {
					evidence += " (" + source + ")"
				}
			}
		} else if !yes(r["reliable"]) && !yes(r["otherFormat"]) {
			evidence += " · " + interfaceText(v.lang, "Vérification requise")
		}
		if hint := str(r, "editionHint"); hint != "" {
			evidence += " · " + interfaceText(v.lang, hint)
		}
		row["comparison"] = evidence
	}
	if hint := str(r, "formatHint"); hint != "" && !yes(r["distant"]) {
		evidence := str(row, "comparison")
		if evidence != "" {
			evidence += " · "
		}
		row["comparison"] = evidence + interfaceText(v.lang, hint)
	}
	if v.suggest {
		if yes(r["review"]) && !yes(r["distant"]) && !yes(r["otherFormat"]) {
			row["partial"] = true
		}
		if !yes(r["enabled"]) {
			row["unavailable"] = true
		}
		return row
	}
	mode := "ask"
	if yes(r["direct"]) || v.approving {
		mode = "direct"
	}
	if !yes(r["enabled"]) && v.admin {
		mode = "setup"
	}
	row["mode"] = mode
	label := "Choisir"
	switch {
	case !yes(r["enabled"]) && (v.request != 0 || v.admin):
		label = "Client à configurer"
	case yes(r["distant"]) || yes(r["otherFormat"]):
		label = "Examiner"
	case v.inline && yes(r["direct"]):
		label = "Télécharger"
	case v.inline:
		label = "Demander"
	}
	row["label"] = interfaceText(v.lang, label)
	if name == "" {
		row["lang"] = interfaceText(v.lang, "Inconnue")
	}
	return row
}

// Share one confirmation form per distinct action. A result list of several
// hundred files needs at most three templates and no follow-up HTTP call.
func (v offerView) project(rows, others, distant []M, counts map[string]int, errors []string, language string) M {
	out := M{"rows": rows, "otherFormats": others, "distant": distant, "errors": errors, "language": language}
	if len(rows) == 0 && len(others) > 0 {
		out["message"] = interfaceText(v.lang, "Seuls des fichiers à vérifier sont disponibles.")
	} else if len(rows) == 0 {
		out["message"] = v.message(counts, len(errors) > 0)
	}
	forms := M{}
	for _, list := range [][]M{rows, others, distant} {
		for i, raw := range list {
			d := v.card(raw)
			list[i] = d
			if mode := str(d, "mode"); mode != "" && forms[mode] == nil {
				forms[mode] = v.confirmation(mode)
			}
		}
	}
	if !v.suggest {
		out["forms"] = forms
		if len(rows) > 0 {
			out["filtersHTML"] = v.filters(rows)
		}
	}
	return out
}

func (v offerView) filters(rows []M) string {
	p := panel{lang: v.lang}
	p.WriteString(`<div class="offerFilters"`)
	if !v.inline {
		p.WriteString(` id="resultFilters"`)
	}
	p.WriteString(">")
	for _, field := range []struct{ key, name, title, all string }{{"source", "bySource", "Source", "Toutes"}, {"type", "byType", "Fichier", "Tous"}, {"lang", "byLanguage", "Langue estimée", "Toutes"}} {
		set := map[string]bool{}
		for _, row := range rows {
			if val := str(row, field.key); val != "" {
				set[val] = true
			}
		}
		options := []string{}
		for value := range set {
			options = append(options, value)
		}
		slices.Sort(options)
		p.WriteString(`<label class="field">` + p.label(field.title) + `<select name="` + field.name + `"><option value="">` + p.label(field.all) + "</option>")
		for _, value := range options {
			safe := html.EscapeString(value)
			p.WriteString(`<option value="` + safe + `">` + safe + "</option>")
		}
		p.WriteString("</select></label>")
	}
	p.choose("byOrder", "Trier par", "default", formOption{"default", "Pertinence"}, formOption{"small", "Taille croissante"}, formOption{"large", "Taille décroissante"}, formOption{"seeds", "Sources torrent"})
	p.WriteString("</div>")
	return p.String()
}

func (v offerView) confirmation(mode string) M {
	p := panel{lang: v.lang}
	direct := mode != "ask"
	heading, label, glyph, message := "Proposer ce fichier", "Envoyer la demande", "Plus", "Ce fichier sera proposé à l’administrateur pour validation."
	if direct {
		heading, label, glyph, message = "Confirmer le transfert", "Télécharger", "Download", "Après confirmation, ce fichier sera ajouté à la file de téléchargement."
		if v.approving {
			label = "Lancer le transfert"
			if v.pending {
				label = "Approuver et lancer"
			}
		}
	}
	p.WriteString(`<button type="button" class="btn link" data-action="backToFiles">`)
	p.glyph("ArrowLeft", 18)
	p.WriteString(p.label("Retour aux résultats") + `</button><div class="fileReview"><h3>` + p.label("Fichier sélectionné") + `</h3><strong></strong></div><div data-file-warning></div>`)
	if mode == "setup" {
		p.WriteString(`<p class="notice">` + p.label("Configurez et activez le client") + ` <span data-client></span> ` + p.label("dans les connexions pour transférer ce fichier.") + "</p>")
	} else {
		p.WriteString("<p>" + p.label(message) + "</p>")
		if v.request > 0 {
			p.WriteString(`<form data-form="start" data-id="` + text(v.request) + `">`)
		} else {
			p.WriteString(`<form data-form="selectOffer">`)
		}
		if mode == "proposal" {
			p.WriteString(`<input type="hidden" name="proposal" value="1">`)
		} else {
			p.WriteString(`<input type="hidden" name="ticket">`)
		}
		if v.inline {
			p.field("title", "Titre", "text", "", `required maxlength="300"`)
			p.field("author", "Auteur", "text", "", `required maxlength="250"`)
		}
		if v.request == 0 && !direct {
			p.requestNote(v.admin)
		}
		p.WriteString(`<div data-ack></div>`)
		if v.request == 0 {
			p.WriteString(`<div data-delivery></div>`)
		}
		p.button("", label, glyph, "")
		p.WriteString("</form>")
	}
	return M{"heading": interfaceText(v.lang, heading), "html": p.String()}
}
