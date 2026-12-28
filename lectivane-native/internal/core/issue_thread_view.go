package core

import (
	"html"
	"strings"
)

// Messages are append-only. A removal also changes the author, and a role
// change or rename changes the displayed byline. Include those in the cursor
// so an obsolete client discards the old text. No message goes into a URL.
func threadCursor(id int64, u user, lang string, rows []M) string {
	var stamp strings.Builder
	stamp.WriteString(encoded([]any{id, u.ID, lang}))
	for _, r := range rows {
		stamp.WriteString(encoded([]any{r["id"], r["user_id"], r["admin"], r["name"], r["created"], r["status"]}))
	}
	return digest(stamp.String())
}

// This view is derived exclusively from an authorized, consistent read.
// The cursor only changes how much of that read needs to be sent.
func renderIssueThread(id int64, u user, lang string, thread M, seen int64, known string) M {
	rows, _ := thread["events"].([]M)
	commands, _ := thread["commands"].([]string)
	cursor := threadCursor(id, u, lang, rows)
	start := 0
	if seen > 0 && seen <= int64(len(rows)) && known != "" {
		previous := cursor
		if int(seen) < len(rows) {
			previous = threadCursor(id, u, lang, rows[:seen])
		}
		if known == previous {
			start = int(seen)
		}
	}
	history := panel{lang: lang}
	for index, r := range rows[start:] {
		history.issueEvent(r, u.ID, start+index)
	}
	controls := panel{lang: lang}
	controls.issueCommands(id, number(thread["updated"]), number(thread["purgeAt"]), commands)
	return M{"history": history.String(), "controls": controls.String(), "cursor": cursor, "count": len(rows), "append": start > 0, "updated": thread["updated"]}
}

func (p *panel) issueEvent(row M, viewer int64, index int) {
	staff := yes(row["admin"])
	if staff {
		p.WriteString(`<li class="staff">`)
	} else {
		p.WriteString("<li>")
	}
	p.WriteString("<div><b>")
	if number(row["user_id"]) == viewer {
		p.WriteString(p.label("Vous"))
	} else {
		p.WriteString(html.EscapeString(str(row, "name")))
	}
	p.WriteString("</b>")
	if staff {
		p.note("Administration")
	}
	p.WriteString(`<small><time data-issue-time="` + text(number(row["created"])) + `"></time></small></div>`)
	status := str(row, "status")
	var label string
	switch status {
	case "open":
		label = "Ouvert"
		if index > 0 {
			label = "Rouvert"
		}
	case "working":
		label = "En cours"
	case "resolved":
		label = "Résolu"
	case "archive":
		label = "Archivé"
	case "restore":
		label = "Restauré"
	}
	if label != "" {
		p.WriteString(`<span class="status issueStatus ` + status + `">` + p.label(label) + "</span>")
	}
	if message := str(row, "message"); message != "" {
		p.WriteString("<p>" + html.EscapeString(message) + "</p>")
	}
	p.WriteString("</li>")
}

func (p *panel) issueCommands(id, updated, purgeAt int64, commands []string) {
	if purgeAt > 0 {
		p.WriteString(`<small class="issueExpiry">` + p.label("Suppression définitive le") + ` <time data-issue-time="` + text(purgeAt) + `"></time></small>`)
	}
	for _, action := range commands {
		var label, glyph string
		switch action {
		case "reply":
			p.button("", "Répondre", "ArrowUpRight", "")
			continue
		case "open":
			label, glyph = "Rouvrir le signalement", "RotateCcw"
		case "working":
			label, glyph = "Prendre en charge", "Clock"
		case "resolved":
			label, glyph = "Marquer résolu", "CircleCheck"
		case "archive", "restore":
			label, glyph = "Archiver", "Archive"
			if action == "restore" {
				label, glyph = "Restaurer", "RotateCcw"
			}
			p.button("archiveIssue", label, glyph, `data-id="`+text(id)+`" data-op="`+action+`" data-updated="`+text(updated)+`"`)
			continue
		default:
			continue
		}
		p.WriteString(`<button type="submit" class="btn" data-status="` + action + `">`)
		p.glyph(glyph, 16)
		p.WriteString(" " + p.label(label) + "</button>")
	}
}
