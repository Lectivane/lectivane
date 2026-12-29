package core

import (
	"context"
	"html"
	"net/url"
	"strconv"
)

const issuePageSize = 40

// The state, duplicate check and bell do not need a join against books or
// conversation history. Look up the edition only when the list is opened.
func (a *App) issueReferences(ctx context.Context, u user) ([]M, error) {
	rows, err := a.query(ctx, `SELECT i.id,i.user_id,i.format,i.origin,i.status,i.updated,i.purge_at AS purgeAt,i.book_id,`+delegatedIssue+` AS delegated
 FROM book_issues i WHERE (i.user_id=?1 OR delegated) AND (i.purge_at IS NULL OR i.purge_at>?3)
 ORDER BY i.updated DESC,i.id DESC`, u.ID, u.Admin, now())
	for _, row := range rows {
		row["book"] = M{"id": row["book_id"]}
		delete(row, "book_id")
	}
	return rows, err
}

var issueReasons = map[string]string{
	"wrong": "Mauvais livre", "edition": "Mauvaise édition", "file": "Fichier illisible ou incomplet",
	"audio": "Problème de son ou de chapitres", "language": "Langue incorrecte",
	"missing": "Livre inaccessible ou manquant", "metadata": "Erreur sur la fiche ou la couverture", "other": "Autre problème",
}

func (a *App) issuePage(ctx context.Context, u user, q url.Values) (M, error) {
	tab := first(q.Get("filter"), "all")
	page, err := strconv.ParseUint(first(q.Get("page"), "0"), 10, 31)
	if err != nil || !among(tab, "all", "open", "working", "resolved", "archived") {
		return nil, invalid
	}
	refs, err := a.issueReferences(ctx, u)
	if err != nil {
		return nil, err
	}
	totals := obj(navigationTotals(u, refs, nil)["issueTabs"])
	var ids []int64
	for _, item := range refs {
		archived := number(item["purgeAt"]) > 0
		if archived == (tab == "archived") && (archived || tab == "all" || tab == str(item, "status")) {
			ids = append(ids, number(item["id"]))
		}
	}
	pages := max(1, (len(ids)+issuePageSize-1)/issuePageSize)
	index := min(int(page), pages-1)
	start := index * issuePageSize
	rows := []M{}
	if len(ids) > 0 {
		ids = ids[start:min(start+issuePageSize, len(ids))]
		// Recheck authorisation in the detail query, even for these server-side IDs.
		rows, err = a.issueDetails(ctx, u, " AND i.id IN (SELECT value FROM json_each(?4))", []any{encoded(ids)})
		if err != nil {
			return nil, err
		}
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	p.issueHeading(tab, totals)
	if len(rows) == 0 {
		p.emptyIssues(tab)
	} else {
		p.WriteString(`<div class="issueList">`)
		for _, row := range rows {
			p.issueRow(u, row)
			for _, k := range []string{"name", "created", "events", "archiveAction"} {
				delete(row, k)
			}
		}
		p.WriteString("</div>")
		if pages > 1 {
			p.pageNavigation("issuePage", "Signalements", index, pages)
		}
	}
	return M{"account": u.ID, "index": index, "html": p.String(), "rows": rows}, nil
}

func (p *panel) issueHeading(tab string, counts M) {
	title := "Mes signalements"
	if yes(counts["manage"]) {
		title = "Signalements"
	}
	p.WriteString(`<div class="pageHead"><h1>` + p.label(title) + `</h1></div><div class="segments">`)
	for _, entry := range []formOption{{"all", "Tous"}, {"open", "Ouverts"}, {"working", "En cours"}, {"resolved", "Résolus"}, {"archived", "Archivés"}} {
		p.WriteString(`<button type="button" aria-pressed="` + strconv.FormatBool(tab == entry.value) + `" data-action="tab" data-id="` + entry.value + `">` + p.label(entry.label))
		if n := number(counts[entry.value]); n > 0 {
			p.WriteString(`<span class="tabCount">` + text(n) + "</span>")
		}
		p.WriteString("</button>")
	}
	p.WriteString("</div>")
}
func (p *panel) emptyIssues(tab string) {
	glyph, title, body := "CircleCheck", "Aucun signalement dans cette catégorie", "Pour signaler un problème, ouvrez la fiche du livre et choisissez le format concerné."
	if tab == "all" {
		title = "Aucun signalement"
	}
	if tab == "archived" {
		glyph, title, body = "Archive", "Aucun signalement archivé", "Les signalements archivés sont conservés pendant 30 jours."
	}
	p.WriteString(`<div class="empty"><span>`)
	p.glyph(glyph, 28)
	p.WriteString("</span><h2>" + p.label(title) + "</h2><p>" + p.label(body) + "</p>")
	if tab != "archived" {
		p.button("nav", "Ma bibliothèque", "LibraryBig", `data-id="library"`)
	}
	p.WriteString("</div>")
}

func (p *panel) issueEdition(row M) {
	k := taskKinds[str(row, "format")]
	p.glyph(k.value, 14)
	p.WriteString(" " + p.label(k.label) + ` · <span data-issue-origin="` + html.EscapeString(str(row, "origin")) + `"></span>`)
}

func (p *panel) issueRow(u user, row M) {
	id := text(number(row["id"]))
	title := html.EscapeString(str(obj(row["book"]), "title"))
	p.WriteString(`<article class="issueLine"><button type="button" class="issueRow" data-action="issue" data-id="` + id + `"><span class="issueCover"></span><span class="issueText"><span class="issueTag">`)
	status := str(row, "status")
	if number(row["purgeAt"]) > 0 {
		status = "archive"
	}
	p.issueBadge(status)
	p.WriteString("<small>n° " + id + " · ")
	p.issueEdition(row)
	p.WriteString("</small></span><strong>" + title + "</strong><span>" + p.label(issueReasons[str(row, "category")]) + "</span><small>")
	if u.Admin == 1 || yes(row["delegated"]) {
		p.WriteString(html.EscapeString(str(row, "name")) + " · ")
	}
	p.WriteString(`<time data-issue-time="` + text(number(row["updated"])) + `"></time></small>`)
	if ts := number(row["purgeAt"]); ts > 0 {
		p.WriteString(`<small class="issueExpiry">` + p.label("Suppression définitive le") + ` <time data-issue-time="` + text(ts) + `"></time></small>`)
	}
	p.WriteString("</span>")
	p.glyph("ChevronRight", 18)
	p.WriteString("</button>")
	if op := str(row, "archiveAction"); among(op, "restore", "archive") {
		label, glyph := "Archiver", "Archive"
		if op == "restore" {
			label, glyph = "Restaurer", "RotateCcw"
		}
		attrs := `data-id="` + id + `" data-op="` + op + `" data-updated="` + text(number(row["updated"])) + `" aria-label="` + p.label(label) + " · " + title + `"`
		p.button("archiveIssue", label, glyph, attrs)
	}
	p.WriteString("</article>")
}
