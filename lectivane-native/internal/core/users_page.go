package core

import (
	"context"
	"encoding/json"
	"html"
	"slices"
	"strconv"
	"strings"
)

const directoryPageSize = 50

// The query may be an email address. Accept it only in the POST body, never
// append it to the URL or echo it back. The legacy GET remains available.
func (a *App) usersPage(ctx context.Context, u user, b M) (M, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	page, err := strconv.ParseUint(first(str(b, "page"), "0"), 10, 31)
	if err != nil || len(str(b, "query")) > 1024 || len(str(b, "origin")) > 256 {
		return nil, invalid
	}
	lang := a.interfaceLanguage(ctx, u)
	p := panel{lang: lang}
	rows, err := a.query(ctx, `SELECT entry.*, c.user_id AS manager,c.private_downloads AS delegated,g.extensions FROM (`+directoryUsers+`) entry
 LEFT JOIN community_managers c ON c.user_id=entry.id
 LEFT JOIN deposit_grants g ON g.user_id=entry.id AND ?
 ORDER BY entry.id`, u.ID, a.depositOwner(u))
	if err != nil {
		return nil, err
	}
	owner := u.ID == a.ownerID.Load() && u.Role == "owner"
	// Redact before matching to prevent probing another manager's addresses.
	for _, row := range rows {
		if u.ID == a.ownerID.Load() && yes(row["privateMail"]) {
			hidePrivateMail(row)
		}
		delete(row, "device")
	}
	sources := p.directorySources(rows)
	origin := str(b, "origin")
	if !slices.ContainsFunc(sources, func(s directorySource) bool { return s.key == origin }) {
		origin = "all"
	}
	selected, count, current, pages := p.directoryWindow(rows, origin, canonical(str(b, "query")), int(page))
	version := digest(encoded([]any{u.ID, lang, owner, origin, current, count, sourcesVersion(sources), selected}))
	if version == str(b, "version") {
		return M{"version": version}, nil
	}
	p.directoryTools(sources, origin, count, current, pages)
	for _, entry := range selected {
		assignAccountActions(u, entry, owner, entry["manager"] != nil, yes(entry["delegated"]))
		p.directoryCard(entry, number(entry["id"]) == u.ID)
	}
	p.WriteString(`</div><p class="notice" id="emptyDirectory"`)
	if count > 0 {
		p.WriteString(" hidden")
	}
	p.WriteString(">" + p.label("Aucun utilisateur ne correspond à ces filtres.") + "</p>")
	return M{"account": u.ID, "html": p.String(), "count": count, "page": current, "version": version}, nil
}

func sourcesVersion(sources []directorySource) [][]any {
	v := make([][]any, 0, len(sources))
	for _, s := range sources {
		v = append(v, []any{s.key, s.name, s.detail, s.logo, s.count})
	}
	return v
}

func (p *panel) directoryWindow(rows []M, origin, term string, page int) ([]M, int, int, int) {
	hits := rows[:0]
	oidc := p.accountSource(M{"oidcManaged": true})
	for _, row := range rows {
		src := p.accountSource(row)
		linked := row["oidcManaged"] != nil && !yes(row["oidcManaged"])
		if origin != "all" && origin != src.key && (!linked || origin != "oidc") {
			continue
		}
		if term != "" {
			values := []string{str(row, "name"), str(row, "address"), str(row, "libraryLogin"), src.name, src.detail}
			if linked {
				values = append(values, oidc.name, oidc.detail)
			}
			if !strings.Contains(canonical(strings.Join(values, " ")), term) {
				continue
			}
		}
		hits = append(hits, row)
	}
	pages := max(1, (len(hits)+directoryPageSize-1)/directoryPageSize)
	current := min(page, pages-1)
	start := current * directoryPageSize
	return hits[start:min(start+directoryPageSize, len(hits))], len(hits), current, pages
}

func (p *panel) directoryTools(sources []directorySource, origin string, count, page, pages int) {
	p.WriteString(`<div class="pageHead"><h1>` + p.label("Utilisateurs") + `</h1><div class="actions directoryActions">`)
	p.button("readerGroup", "Gestion groupée", "Users", "")
	p.button("importReaders", "Importer des utilisateurs", "ArrowDownToLine", "")
	p.primary("newUser", "Ajouter un compte", "UserRoundPlus", "")
	p.WriteString(`</div></div><div class="directoryTools"><label class="directoryQuery">`)
	p.glyph("Search", 18)
	p.WriteString(`<input id="directorySearch" type="search" class="directorySearch" maxlength="256" data-page="` + text(page) + `" aria-label="` + p.label("Rechercher un utilisateur") + `" placeholder="` + p.label("Nom, e-mail ou bibliothèque…") + `" autocomplete="off"></label><label class="directoryFilter"><span aria-hidden="true">`)
	p.glyph("Library", 18)
	p.WriteString(`</span><select id="directorySource" aria-label="` + p.label("Filtrer par origine") + `"><option value="all">` + p.label("Toutes les origines") + "</option>")
	for _, s := range sources {
		p.WriteString(`<option value="` + html.EscapeString(s.key) + `" data-logo="` + html.EscapeString(s.logo) + `"`)
		if origin == s.key {
			p.WriteString(" selected")
		}
		p.WriteString(">" + html.EscapeString(s.name) + " · " + text(s.count) + "</option>")
	}
	unit := "compte"
	if count > 1 {
		unit = "comptes"
	}
	p.WriteString(`</select></label><small id="directoryCount" role="status">` + text(count) + " " + p.label(unit))
	if pages > 1 {
		p.WriteString(" · " + p.label("Page") + " " + text(page+1) + " / " + text(pages))
	}
	p.WriteString("</small></div>")
	if pages > 1 {
		p.WriteString(`<div class="directoryPager"><button type="button" class="btn compact" data-step="-1"`)
		if page == 0 {
			p.WriteString(" disabled")
		}
		p.WriteString(">")
		p.glyph("ChevronLeft", 18)
		p.WriteString(" " + p.label("Précédent") + "</button><span>" + text(page+1) + " / " + text(pages) + `</span><button type="button" class="btn compact" data-step="1"`)
		if page+1 == pages {
			p.WriteString(" disabled")
		}
		p.WriteString(">" + p.label("Suivant") + " ")
		p.glyph("ChevronRight", 18)
		p.WriteString("</button></div>")
	}
	p.WriteString(`<div class="rows readerList">`)
}

func (p *panel) directoryCard(row M, self bool) {
	src := p.accountSource(row)
	linked := row["oidcManaged"] != nil && !yes(row["oidcManaged"])
	keys := src.key
	if linked {
		keys += " oidc"
	}
	p.WriteString(`<article class="row cmEntry cmReader" data-user-source="` + html.EscapeString(keys) + `">`)
	name := first(str(row, "libraryLogin"), str(row, "name"))
	p.avatar(name, "", str(row, "avatar"))
	p.WriteString(`<div class="userIdentity"><div class="cmReaderName"><h3 class="userHeading">` + html.EscapeString(name))
	if self {
		p.WriteString(" " + p.label("(vous)"))
	}
	p.WriteString("</h3>")
	if yes(row["enabled"]) {
		p.WriteString(`<span class="cmTag ok">` + p.label("Actif") + "</span>")
	} else {
		p.WriteString(`<span class="cmTag">` + p.label("Désactivé") + "</span>")
	}
	role := "Lecteur"
	switch row["directoryRole"] {
	case "owner":
		role = "Propriétaire"
	case "manager":
		role = "Administrateur"
	}
	p.WriteString("</div><small>" + p.label(role))
	if n := number(row["daily"]); n > 0 {
		p.WriteString(" · " + text(n) + " " + p.label("demandes par jour"))
	}
	p.WriteString("</small>")
	if name != str(row, "name") {
		p.WriteString("<small>" + p.label("Profil Lectivane · ") + html.EscapeString(str(row, "name")) + "</small>")
	}
	if address := str(row, "address"); address != "" {
		p.WriteString("<small>" + html.EscapeString(address))
		if yes(row["automatic"]) {
			p.WriteString(p.label(" · Envoi automatique"))
		}
		p.WriteString("</small>")
	}
	p.WriteString(`</div><div class="userOrigins">`)
	p.sourceBadge(src)
	if linked {
		p.sourceBadge(p.accountSource(M{"oidcManaged": true}))
	}
	p.WriteString(`</div><div class="cmActions">`)
	p.button("manage-account", "Gérer", "Settings2", `data-section="home" aria-haspopup="dialog" data-id="`+text(number(row["id"]))+`" aria-label="`+p.label("Gérer")+" · "+html.EscapeString(name)+`"`)
	p.WriteString(`</div><div class="readerModes">`)
	rules := decode(row["rules"])
	for _, kind := range []struct{ id, glyph, name string }{{"book", "BookOpen", "Livre"}, {"audio", "Headphones", "Livre audio"}, {"manga", "BookCopy", "Manga"}, {"bd", "LayoutGrid", "BD"}} {
		mode := displayPermission(rules, kind.id, yes(row["requestOnly"]))
		label := "À valider"
		switch mode {
		case "auto":
			label = "Automatique"
		case "deny":
			label = "Bloqué"
		}
		p.WriteString(`<span class="mode-` + mode + `">`)
		p.glyph(kind.glyph, 15)
		p.WriteString(" " + p.label(kind.name) + " · " + p.label(label) + "</span>")
	}
	var formats []string
	if raw := str(row, "extensions"); raw != "" && json.Unmarshal([]byte(raw), &formats) == nil && len(formats) > 0 {
		p.WriteString(`<small class="grantSummary">` + p.label("Dépôt de livres") + " · " + html.EscapeString(strings.ToUpper(strings.Join(formats, ", "))) + "</small>")
	}
	p.WriteString("</div></article>")
}
