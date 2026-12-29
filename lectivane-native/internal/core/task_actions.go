package core

import (
	"html"
	"strings"
)

// Only the identifiers issued by planRequestActions can become commands.
// An unknown identifier must never be treated as an action name or URL.
type taskCommand struct{ action, label, glyph, style string }

var taskCommands = map[string]taskCommand{
	"sendFile":        {"sendFile", "Importer", "ArrowUpRight", ""},
	"sendLink":        {"emailBook", "Envoyer un lien", "Mail", ""},
	"resendLink":      {"emailBook", "Renvoyer un lien", "Mail", ""},
	"sendMail":        {"emailBook", "Envoyer par mail", "Mail", ""},
	"resendMail":      {"emailBook", "Renvoyer par mail", "Mail", ""},
	"deleteCancelled": {"deleteRequest", "Supprimer", "Trash2", "removeRequest"},
	"deleteRequest":   {"deleteRequest", "Supprimer la demande", "Trash2", "removeRequest"},
	"reject":          {"reject", "Refuser", "X", ""},
	"cancel":          {"cancel", "Annuler", "X", ""},
	"cancelRequest":   {"cancel", "Annuler la demande", "CircleMinus", ""},
	"checkPack":       {"pickTorrent", "Vérifier les intégrales", "Search", ""},
	"search":          {"choose", "Rechercher le fichier", "Search", "primary"},
	"examine":         {"choose", "Examiner", "Search", "primary"},
	"recover":         {"recover", "Reprendre le suivi", "Link2", ""},
	"classify":        {"classify", "Classer", "Folder", "primary"},
	"source":          {"choose", "Choisir la source", "Search", ""},
	"checkVolume":     {"pickTorrent", "Vérifier le tome", "BookOpen", "primary"},
	"checkFiles":      {"pickTorrent", "Vérifier les intégrales", "BookOpen", ""},
	"retry":           {"retry", "Réessayer", "RefreshCw", ""},
	"reselect":        {"reselect", "Relancer la recherche", "RefreshCw", ""},
	"alternateSource": {"choose", "Choisir la source", "Download", ""},
	"chooseSource":    {"choose", "Choisir la source", "Download", "primary"},
	"complete":        {"complete", "Déjà obtenu", "CircleCheck", ""},
	"selectFile":      {"choose", "Choisir un fichier", "Search", "primary"},
	"reclassify":      {"classify", "Modifier le classement", "Folder", ""},
	"replaceVolume":   {"pickTorrent", "Choisir le fichier du tome", "Download", "primary"},
	"selectVolume":    {"pickTorrent", "Choisir le fichier du tome", "Download", ""},
}

var taskHints = map[string]string{
	"pending":    "En attente de validation par un administrateur.",
	"unassigned": "La demande est enregistrée. Aucun service de téléchargement n’est actif pour ce compte.",
	"pack":       "Intégrale déjà téléchargée · Édition à vérifier avant de récupérer le tome.",
	"searching":  "Lectivane recherche une édition compatible.",
	"choose":     "Vous pouvez examiner les fichiers proposés.",
	"waiting":    "Un administrateur doit choisir le fichier.",
	"queued":     "Le transfert démarrera dès qu’une place se libérera.",
	"running":    "Téléchargement en cours · Lectivane suit le transfert.",
	"failed":     "Un administrateur doit vérifier le transfert avant de le relancer.",
	"local":      "Copie disponible dans Lectivane.",
	"external":   "Transfert terminé chez le client de téléchargement.",
	"obtained":   "Demande marquée comme obtenue.",
}
var taskPhases = map[string]string{
	"unassigned":     "En attente de prise en charge",
	"deliveryFailed": "Livraison en échec",
	"verifying":      "Présence à confirmer",
	"deferred":       "Import en attente",
	"sending":        "Livraison en cours",
}

func taskHint(r M, paused bool) string {
	switch {
	case paused && r["phase"] == "searching":
		return "File en pause · Un administrateur peut la réactiver."
	case paused && r["status"] == "queued":
		return "En pause · Reprise par un administrateur."
	case number(r["releasedAt"]) > 0 && str(r, "filename") == "":
		return "Copie locale retirée après vérification en bibliothèque."
	case r["phase"] == "deliveryFailed":
		if str(r, "filename") != "" {
			return "Copie disponible dans Lectivane · Vérifiez la livraison en échec."
		}
		return "Transfert terminé · Vérifiez la livraison en échec."
	}
	return taskHints[first(str(r, "phase"), str(r, "status"))]
}

func (p *panel) taskButton(cmd string, r M) {
	id := text(number(r["id"]))
	attrs := `data-id="` + id + `"`
	switch cmd {
	case "download":
		p.WriteString(`<a href="/api/requests/` + id + `/file" class="btn" download>`)
		p.glyph("Download", 17)
		p.WriteString(" " + p.label("Récupérer") + "</a>")
	case "mailDisabled":
		p.WriteString(`<button class="btn" type="button" disabled aria-describedby="mailLimit-` + id + `">`)
		p.glyph("Mail", 16)
		p.WriteString(" " + p.label("Envoyer par mail") + "</button>")
	case "findVolume":
		b := obj(r["book"])
		p.primary("findVolume", "Rechercher la fiche", "Search", `data-id="`+html.EscapeString(str(b, "seriesId"))+`" data-number="`+html.EscapeString(str(b, "seriesNumber"))+`" data-format="`+html.EscapeString(str(r, "format"))+`"`)
	default:
		c, ok := taskCommands[cmd]
		if !ok {
			return
		}
		p.WriteString(`<button type="button" class="btn ` + c.style + `" data-action="` + c.action + `" ` + attrs + ">")
		p.glyph(c.glyph, 17)
		p.WriteString(p.label(c.label) + "</button>")
	}
}

func (p *panel) taskControls(r M, queue bool, copy M) {
	var menu requestMenu
	switch m := r["menu"].(type) {
	case requestMenu:
		menu = m
	case *requestMenu:
		menu = *m
	}
	main, extra := panel{lang: p.lang}, panel{lang: p.lang}
	if copy != nil && !menu.Priority {
		main.button("detail", "Voir le livre", "BookOpen", `data-id="`+html.EscapeString(str(copy, "id"))+`" data-format="`+html.EscapeString(str(r, "format"))+`"`)
		if yes(r["canCancel"]) {
			extra.taskButton("cancelRequest", r)
		}
	} else {
		for _, cmd := range menu.Main {
			main.taskButton(cmd, r)
		}
	}
	for _, cmd := range menu.More {
		if cmd == "deleteRequest" {
			if queue {
				continue
			}
		} else if copy != nil && (!menu.Priority || cmd == "reclassify") {
			continue
		}
		extra.taskButton(cmd, r)
	}
	if main.Len() == 0 && extra.Len() == 0 {
		return
	}
	p.WriteString(`<div class="taskControls">` + main.String())
	if extra.Len() > 0 {
		format := "Livre"
		if r["format"] == "audio" {
			format = "Livre audio"
		}
		label := p.label("Autres actions pour « ") + html.EscapeString(str(obj(r["book"]), "title")) + " » (" + p.label(format) + ")"
		p.WriteString(`<details name="taskActions" class="taskMore"><summary title="` + p.label("Autres actions") + `" aria-label="` + label + `">`)
		p.glyph("Ellipsis", 20)
		p.WriteString(`</summary><div class="taskOptions">` + extra.String() + "</div></details>")
	}
	p.WriteString("</div>")
}

func (p *panel) taskSteps(r M) {
	steps := obj(r["steps"])
	if len(steps) == 0 {
		return
	}
	p.WriteString(`<ol class="requestSteps" aria-label="` + p.label("Suivi de la demande") + `">`)
	current := false
	for _, stage := range []formOption{{"request", "Demande"}, {"transfer", "Transfert"}, {"library", "Bibliothèque"}, {"mail", "E-mail"}} {
		complete, ok := steps[stage.value]
		if !ok {
			continue
		}
		switch {
		case yes(complete):
			p.WriteString(`<li class="passed">`)
			p.glyph("CircleCheck", 14)
		case !current:
			p.WriteString(`<li aria-current="step">`)
			current = true
		default:
			p.WriteString("<li>")
		}
		p.WriteString(p.label(stage.label) + "</li>")
	}
	p.WriteString("</ol>")
}

func taskDescription(edition M) string {
	var parts []string
	for _, key := range []string{"publisher", "year", "isbn"} {
		if value := str(edition, key); value != "" && value != "0" {
			if key == "isbn" {
				value = "ISBN " + value
			}
			parts = append(parts, value)
		}
	}
	return strings.Join(parts, " · ")
}
