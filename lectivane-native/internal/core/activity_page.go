package core

import (
	"context"
	"html"
	"net/url"
	"slices"
	"strconv"
)

// One page per read, even for an account with years of history. Only the
// account's own confirmations and opted-in destinations belong in its feed.
const activityPageSize = 12

type activityEvent struct {
	kind   string
	row    M
	at, id int64
}

func (a *App) activityPage(ctx context.Context, u user, q url.Values) (M, error) {
	filter := q.Get("feed")
	page, err := strconv.ParseUint(first(q.Get("page"), "0"), 10, 31)
	if err != nil || !among(filter, "all", "pending", "problems", "unread") {
		return nil, invalid
	}
	lang := a.interfaceLanguage(ctx, u)
	var seen int64
	if err := a.db.QueryRowContext(ctx, "SELECT coalesce((SELECT seen FROM profiles WHERE user_id=?),0)", u.ID).Scan(&seen); err != nil {
		return nil, err
	}
	requests, err := a.requests(ctx, u)
	if err != nil {
		return nil, err
	}
	issues, err := a.issues(ctx, u)
	if err != nil {
		return nil, err
	}
	confirmations, err := a.confirmationInbox(ctx, u, lang)
	if err != nil {
		return nil, err
	}
	var deliveries []M
	if a.ownerID.Load() != 0 && among(u.Role, "owner", "manager") {
		view := M{}
		if err := a.receptionState(ctx, u, view, nil, importView{paged: true, brief: true}); err != nil {
			return nil, err
		}
		deliveries, _ = view["deliveries"].([]M)
	}
	return activityPanel(u, lang, filter, int(page), seen, requests, issues, deliveries, confirmations), nil
}

func (e activityEvent) matches(filter string, seen int64) bool {
	r := e.row
	switch filter {
	case "pending":
		return e.kind == "confirmation" || r["status"] == "pending" || e.kind == "import" && r["status"] == "offered"
	case "unread":
		return e.at > seen
	case "problems":
		tabs, _ := r["tabs"].([]string)
		return r["status"] == "failed" || slices.Contains(tabs, "failed") || yes(r["catalogueWarning"])
	}
	return true
}

func latestDelivery(r M) M {
	i, ok := r["latestImport"].(int)
	imports, _ := r["imports"].([]M)
	if !ok || i < 0 || i >= len(imports) {
		return nil
	}
	return imports[i]
}

func activityTimestamp(r M) int64 {
	if latest := latestDelivery(r); latest != nil {
		return number(latest["updated"])
	}
	return number(r["updated"])
}

func activityPanel(u user, lang, filter string, page int, seen int64, requests, issues, deliveries, confirmations []M) M {
	count := activityCount{Seen: seen}
	var entries []activityEvent
	include := func(kind string, rows []M) {
		for _, row := range rows {
			if kind == "issue" && number(row["purgeAt"]) > 0 || kind == "import" && !yes(row["notify"]) {
				continue
			}
			e := activityEvent{kind, row, activityTimestamp(row), number(row["id"])}
			count.add(e.at)
			if e.matches(filter, seen) {
				entries = append(entries, e)
			}
		}
	}
	include("request", requests)
	include("import", deliveries)
	include("confirmation", confirmations)
	include("issue", issues)
	slices.SortStableFunc(entries, func(a, b activityEvent) int {
		switch {
		case a.at > b.at || a.at == b.at && a.id > b.id:
			return -1
		case a.at < b.at || a.at == b.at && a.id < b.id:
			return 1
		default:
			return 0
		}
	})
	pages := max(1, (len(entries)+activityPageSize-1)/activityPageSize)
	page = min(page, pages-1)
	start := page * activityPageSize
	p := panel{lang: lang}
	p.activityToolbar(count.Unread, filter)
	badges := []M{}
	for _, event := range entries[start:min(start+activityPageSize, len(entries))] {
		p.activityRow(event, u, seen, &badges)
	}
	if len(entries) == 0 {
		p.WriteString(`<p class="activityEmpty">` + p.label("Aucune activité dans cette catégorie.") + "</p>")
	}
	if pages > 1 {
		p.pageNavigation("activityPage", "Activité récente", page, pages)
	}
	p.WriteString(`<div class="activityFoot">`)
	p.button("nav", "Voir les demandes", "ClipboardList", `data-id="requests"`)
	p.WriteString("</div>")
	return M{"account": u.ID, "html": p.String(), "covers": badges, "index": page, "latest": count.Latest, "unread": count.Unread}
}

func (p *panel) activityToolbar(unread int, filter string) {
	p.WriteString(`<div class="noticeShortcut"><button type="button" class="btn link" data-action="readAll"`)
	if unread == 0 {
		p.WriteString(" disabled")
	}
	p.WriteString(">")
	p.glyph("CheckCheck", 17)
	p.WriteString(p.label("Tout marquer comme lu") + "</button>")
	p.button("noticeSettings", "Mes notifications", "Settings2", "")
	p.WriteString(`</div><div class="activityTools"><div class="segments">`)
	for _, tab := range []formOption{{"all", "Tout"}, {"unread", "Non lues"}, {"pending", "À valider"}, {"problems", "Échecs"}} {
		p.WriteString(`<button type="button" aria-pressed="` + strconv.FormatBool(tab.value == filter) + `" data-action="activityFilter" data-id="` + tab.value + `">` + p.label(tab.label))
		if tab.value == "unread" && unread > 0 {
			p.WriteString(" · " + text(unread))
		}
		p.WriteString("</button>")
	}
	p.WriteString("</div></div>")
}

func (p *panel) activityRow(event activityEvent, u user, seen int64, covers *[]M) {
	r := event.row
	action, id, class, extra := "activityItem", text(event.id), "activityRow", ""
	if event.at > seen {
		class += " unseen"
	}
	status := str(r, "status")
	switch event.kind {
	case "confirmation":
		class += " confirmationRow"
		action, id = "cm-tab", str(r, "tab")
		if str(r, "library") != "" {
			action, id = "cm-access", str(r, "library")
		}
	case "import":
		if among(status, "offered", "failed") {
			action, id = "cm-decide", str(r, "target")
		} else {
			action, id = "import-history", "imports"
		}
		extra = ` data-request="` + text(number(r["request"])) + `"`
	case "issue":
		action = "issue"
	}
	p.WriteString(`<button type="button" class="` + class + `" data-action="` + action + `" data-id="` + html.EscapeString(id) + `" data-activity-time="` + text(event.at) + `"` + extra + `><span class="activityCover">`)
	b := obj(r["book"])
	if event.kind == "confirmation" {
		glyph := map[string]string{"all": "Library", "identities": "Users", "resources": "Settings2", "deliveries": "ShieldCheck"}[str(r, "tab")]
		p.glyph(first(glyph, "Bell"), 20)
	} else if len(b) > 0 {
		p.WriteString(`<span data-activity-cover="` + text(len(*covers)) + `"></span>`)
		if category := str(r, "category"); among(category, "book", "bd", "manga") {
			b = combine(b, M{"copyCategory": category})
		}
		*covers = append(*covers, activityCover(b, str(r, "format")))
	} else {
		p.glyph("ArrowDownToLine", 18)
	}
	title := first(str(r, "title"), str(b, "title"))
	p.WriteString(`</span><span class="activityText"><strong>` + html.EscapeString(title) + "</strong><small>")
	switch event.kind {
	case "import":
		p.WriteString(p.label("Import") + " · " + html.EscapeString(str(r, "label")))
	case "confirmation":
		p.WriteString(html.EscapeString(str(r, "label")))
	default:
		if event.kind == "issue" {
			p.WriteString(p.label("Signalement") + " · ")
		}
		kind := taskKinds[str(r, "format")]
		p.glyph(kind.value, 14)
		p.WriteString(" " + p.label(kind.label))
		if u.Admin == 1 {
			p.WriteString(" · " + html.EscapeString(str(r, "name")))
		}
	}
	p.WriteString("</small>")
	if event.kind == "request" {
		if problem := first(str(r, "reason"), str(r, "error")); problem != "" {
			p.WriteString(`<small class="danger">` + html.EscapeString(problem) + "</small>")
		}
		if yes(r["catalogueWarning"]) {
			p.WriteString(`<small class="danger">` + p.label("Catalogue à vérifier") + "</small>")
		}
	}
	p.WriteString(`</span><span class="activityMeta">`)
	switch event.kind {
	case "confirmation":
		p.WriteString(`<span class="status pending">` + p.label("À valider") + "</span>")
	case "issue":
		p.issueBadge(status)
	case "import":
		name := map[string]string{"offered": "À décider", "failed": "Échec", "confirmed": "Présence confirmée"}[status]
		p.WriteString(p.label(first(name, "Transmis")))
	default:
		label := p.label(taskStatuses[status])
		if item := latestDelivery(r); item != nil {
			caption := deliveryCaption(str(item, "target"), str(item, "status"), p.lang)
			status = first(str(caption, "tone"), status)
			label = html.EscapeString(str(caption, "label"))
		} else if r["selection"] == "searching" {
			label = p.label("Recherche en cours")
		}
		p.WriteString(`<span class="status ` + html.EscapeString(status) + `">` + label + "</span>")
	}
	p.WriteString("<small></small></span>")
	p.glyph("ChevronRight", 16)
	p.WriteString("</button>")
}

func (p *panel) issueBadge(status string) {
	name := map[string]string{"open": "Ouvert", "working": "En cours", "resolved": "Résolu", "archive": "Archivé"}[status]
	p.WriteString(`<span class="status issueStatus ` + html.EscapeString(status) + `">` + p.label(name) + "</span>")
}

func activityCover(b M, format string) M {
	card := M{"preferred": format, "mediaKind": mediaProfile(b, format)}
	for _, k := range []string{"id", "art", "cover", "title", "author", "isbn", "formats"} {
		if b[k] != nil {
			card[k] = b[k]
		}
	}
	edition := obj(b[format+"Edition"])
	if len(edition) > 0 {
		card[format+"Edition"] = M{"cover": edition["cover"], "isbn": edition["isbn"]}
	}
	return card
}
