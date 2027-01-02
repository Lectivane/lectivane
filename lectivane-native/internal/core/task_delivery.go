package core

import (
	"html"
	"strings"
)

// Dates and file sizes depend on the browser locale and time zone. Leave
// numeric values in inert slots. Strings below are either escaped or labels.
func taskDate(value any) string {
	return `<time data-task-date="` + text(number(value)) + `"></time>`
}
func taskSize(value any) string {
	return `<span data-task-size="` + text(number(value)) + `"></span>`
}

func (p *panel) taskNotice(kind, message, action, label, glyph, attrs string) {
	symbol := "CircleAlert"
	switch kind {
	case "waiting":
		symbol = "Clock"
	case "reason":
		symbol = "Info"
	}
	p.WriteString(`<div class="taskNotice ` + kind + `">`)
	p.glyph(symbol, 17)
	p.WriteString("<span>" + message + "</span>")
	if action != "" {
		p.button(action, label, glyph, attrs)
	}
	p.WriteString("</div>")
}

type taskContext struct {
	ownerID                     int64
	admin, queue, paused        bool
	inventories, labels, copies M
}

func (v taskContext) deliveries(lang string, r M) (string, string) {
	badges, notices := panel{lang: lang}, panel{lang: lang}
	id := text(number(r["id"]))
	items, _ := r["imports"].([]M)
	for _, item := range items {
		target, status := str(item, "target"), str(item, "status")
		if target == "email" && status == "oversize" {
			continue
		}
		display := obj(v.labels[target+":"+status])
		label := html.EscapeString(str(display, "label"))
		tone := str(display, "tone")
		sync := obj(v.inventories[target])
		attrs := `data-id="` + id + `" data-target="` + html.EscapeString(target) + `"`
		action := ""
		if v.admin {
			action = str(item, "action")
		}
		switch {
		case status == "deferred":
			message := label + notices.label(". Lectivane vérifiera si le titre est déjà présent avant de l’envoyer.")
			if number(sync["nextSync"]) > 0 {
				message += notices.label(" Prochaine vérification le ") + taskDate(sync["nextSync"]) + "."
			}
			if action != "cancelDeferred" {
				action = ""
			}
			notices.taskNotice("waiting", message, action, "Annuler la reprise", "X", attrs)
		case tone == "failed":
			if reason := first(str(item, "advice"), str(item, "error")); reason != "" {
				label += " · " + html.EscapeString(reason)
			}
			switch {
			case action == "destination":
				notices.taskNotice("error", label, action, "Réglages d’import", "Settings2", `data-id="grimmory" data-import-help="1"`)
			case action == "deferImport" && yes(sync["failed"]):
				notices.taskNotice("error", label, action, "Réessayer après synchronisation", "Clock", attrs)
			default:
				notices.taskNotice("error", label, "", "", "", "")
			}
		default:
			badges.WriteString(`<span class="importState ` + html.EscapeString(tone) + `"`)
			if hint := str(display, "hint"); hint != "" {
				badges.WriteString(` title="` + html.EscapeString(hint) + `"`)
			}
			badges.WriteString(">")
			if tone == "done" {
				badges.glyph("CircleCheck", 15)
			} else {
				badges.glyph("Clock", 15)
			}
			badges.WriteString(label + "</span>")
			check := str(display, "check")
			if check == "" {
				continue
			}
			kind := "waiting"
			if warning := str(item, "warning"); warning != "" {
				kind, check = "error", warning
			}
			message := html.EscapeString(check) + " · "
			if yes(sync["failed"]) {
				message += notices.label("Dernier inventaire en échec · ")
			}
			switch {
			case yes(sync["syncing"]):
				message += notices.label("Synchronisation en cours")
			case number(sync["nextSync"]) > 0:
				message += notices.label("Prochaine vérification prévue le ") + taskDate(sync["nextSync"])
			default:
				message += notices.label("Un administrateur peut vérifier le catalogue")
			}
			if action != "scanGrimmory" {
				action = ""
			}
			notices.taskNotice(kind, message+notices.label(". Le fichier ne sera pas renvoyé."), action, "Actualiser Grimmory", "RefreshCw", `data-id="`+id+`"`)
		}
	}
	if warning := str(r, "mailWarning"); warning != "" {
		badges.WriteString(`<small class="mailLimit" id="mailLimit-` + id + `">`)
		badges.glyph("Mail", 15)
		if warning == "unsent" {
			badges.WriteString(badges.label("Mail non envoyé · "))
		}
		if limit := number(r["mailLimitMB"]); limit > 0 {
			badges.WriteString(taskSize(r["bytes"]) + " · " + badges.label("Pièce jointe limitée à") + " " + text(limit) + " " + badges.label("Mio"))
		} else {
			badges.WriteString(badges.label("Pièce jointe trop grande"))
		}
		badges.WriteString("</small>")
	}
	if s := first(str(r, "reason"), str(r, "error")); s != "" {
		kind := "error"
		if str(r, "reason") != "" {
			kind = "reason"
		}
		notices.taskNotice(kind, html.EscapeString(s), "", "", "", "")
	}
	if badges.Len() == 0 {
		return "", notices.String()
	}
	return `<div class="deliveries">` + badges.String() + "</div>", notices.String()
}

func taskEdition(b M, format string) M {
	ed := obj(b[format+"Edition"])
	result := M{}
	for _, k := range []string{"title", "author", "publisher", "year"} {
		result[k] = first(str(ed, k), str(b, k))
	}
	if id := str(ed, "isbn"); id != "" {
		result["isbn"] = id
	} else if format == "book" || len(stringsOf(b["formats"])) == 1 {
		result["isbn"] = b["isbn"]
	}
	return result
}

func taskInfo(r, edition M, lang string, admin bool) string {
	pieces := []string{}
	for _, s := range []string{str(edition, "author"), interfaceText(lang, taskLanguages[str(r, "language")])} {
		if s != "" {
			pieces = append(pieces, html.EscapeString(s))
		}
	}
	if name := str(r, "name"); name != "" && (admin || yes(r["managerReview"])) {
		pieces = append(pieces, html.EscapeString(name))
	}
	pieces = append(pieces, taskDate(r["created"]))
	return strings.Join(pieces, " · ")
}
