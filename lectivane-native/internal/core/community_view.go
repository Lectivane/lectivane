package core

import (
	"html"
)

// The personal space is loaded on first visit. Tab switches are local. A
// version belongs to one account and one language, never to the whole server.
func addCommunityView(root M, u user, lang, known string) {
	c := obj(root["community"])
	if len(c) == 0 || !among(u.Role, "owner", "manager") {
		return
	}
	if known != "brief" {
		v := newCommunityView(root, u, lang)
		pages := M{}
		v.navigation(pages)
		pages["team"] = v.team()
		pages["all"] = v.libraries()
		pages["resources"] = v.resources()
		pages["identities"] = v.identities()
		pages["deliveries"] = v.deliveries()
		pages["events"] = v.journal()
		version := digest(text(u.ID) + "|" + lang + "|" + encoded(pages))
		root["communityVersion"] = version
		if version != known {
			root["communityHTML"] = pages
		}
	}
	delete(c, "resources")
	delete(c, "sponsors")
	delete(c, "handoffs")
	delete(c, "links")
	delete(c, "events")
}

type communityView struct {
	root, c M
	uid     int64
	owner   bool
	lang    string
	admins  map[int64]M
}

func newCommunityView(root M, u user, lang string) communityView {
	c := obj(root["community"])
	v := communityView{root: root, c: c, uid: u.ID, owner: number(c["owner"]) == u.ID, lang: lang, admins: map[int64]M{}}
	for _, r := range viewRows(c, "admins") {
		v.admins[number(r["id"])] = r
	}
	return v
}
func viewRows(m M, key string) []M {
	rows, _ := m[key].([]M)
	return rows
}
func (p *panel) cmIntro(title, hint string) {
	p.cmHeading(title, hint)
	p.WriteString("</section>")
}
func (p *panel) cmLogo(id string) {
	p.WriteString(`<span data-cm-logo="` + html.EscapeString(id) + `"></span>`)
}
func (p *panel) cmTag(label, style string) {
	p.WriteString(`<span class="cmTag ` + style + `">` + p.label(label) + "</span>")
}
func (p *panel) cmAction(action, id, label, glyph string, primary bool) {
	p.actionButton("cm-"+action, label, glyph, `data-id="`+html.EscapeString(id)+`"`, primary)
}

func (p *panel) cmUsage(label string, n, limit int64, unit string) {
	label = p.label(label)
	p.WriteString(`<div><span>` + label + `</span><b data-cm-unit="` + unit + `" data-used="` + text(n) + `" data-limit="` + text(limit) + `"></b>`)
	p.WriteString(`<progress aria-label="` + label + `" value="` + text(min(n, limit)) + `" max="` + text(limit) + `"></progress></div>`)
}

func (v communityView) resources() string {
	p := panel{lang: v.lang}
	if v.owner {
		p.cmIntro("Services des administrateurs", "Par défaut, vous traitez toutes les demandes. En mode avancé, chaque administrateur utilise ses propres services après votre validation.")
	} else {
		p.cmIntro("Mes téléchargements", "Les dépôts dans Lectivane et les copies vers vos bibliothèques gardent leurs propres autorisations.")
	}
	p.WriteString(`<div class="cmGrid cmServices">`)
	for _, r := range viewRows(v.c, "resources") {
		id := number(r["id"])
		if admin := v.admins[id]; admin != nil && (v.owner || id == v.uid) {
			p.resourceCard(r, admin, v.owner)
		}
	}
	people := viewRows(v.c, "sponsors")
	p.WriteString(`</div><section class="cmLocals"><div class="cmIntro"><div><h2>` + p.label("Lecteurs locaux") + ` <span class="cmTag">` + text(len(people)) + "</span></h2>")
	p.paragraph("Sans responsable, les demandes vont au propriétaire. Seul un responsable en mode avancé peut utiliser son propre client.")
	p.WriteString(`</div></div><div class="cmRows">`)
	for _, row := range people {
		id, mid := str(row, "id"), number(row["manager"])
		accepted := yes(row["accepted"])
		label := "Sans responsable"
		if mid != 0 {
			label = "En attente"
			if accepted {
				label = "Actif"
			}
		}
		hint := interfaceText(v.lang, label)
		if v.owner && mid != 0 {
			hint += " · " + str(v.admins[mid], "name")
		}
		p.cmLine(str(row, "name"), html.EscapeString(hint), "", "")
		if v.owner {
			p.cmAction("assign", id, "Responsable", "Settings2", false)
		} else {
			decline := "Retirer"
			if !accepted {
				p.cmAction("accept-reader", id, "Accepter", "Check", true)
				decline = "Refuser"
			}
			p.cmAction("decline-reader", id, decline, "X", false)
		}
		p.WriteString("</div></article>")
	}
	if len(people) == 0 {
		p.WriteString(`<div class="cmNoReaders">`)
		p.glyph("Users", 19)
		p.WriteString(p.label("Aucun lecteur à prendre en charge.") + "</div>")
	}
	p.WriteString("</div></section>")
	return p.String()
}

var groupControls = map[string]struct {
	label, glyph string
	primary      bool
}{
	"resource": {"Configurer", "Settings2", true}, "off": {"Déconnecter", "X", false},
	"approve": {"Autoriser ces services", "ShieldCheck", true}, "resume": {"Réactiver", "Check", false},
	"suspend": {"Suspendre", "X", false}, "limits": {"Plafonds", "Settings2", false},
	"centralize": {"Revenir au mode centralisé", "ArrowLeft", false}, "delegate": {"Autoriser le mode avancé", "Settings2", false},
}

func (p *panel) resourceControls(r M) {
	p.WriteString(`<div class="cmActions">`)
	commands, _ := r["commands"].([]string)
	for _, op := range commands {
		if ctrl, ok := groupControls[op]; ok {
			p.cmAction(op, str(r, "id"), ctrl.label, ctrl.glyph, ctrl.primary)
		}
	}
	p.WriteString("</div>")
}

func (p *panel) resourceCard(r, admin M, owner bool) {
	name := str(admin, "name")
	advanced := yes(r["delegated"])
	mode := "Mode centralisé"
	if advanced {
		p.WriteString(`<article class="cmCard cmAdvanced"><div class="cmTop">`)
		mode = "Mode avancé"
	} else {
		p.WriteString(`<article class="cmEntry cmService">`)
		if !owner {
			mode = "Téléchargements centralisés"
		}
	}
	p.WriteString(`<div class="cmIdentity">`)
	p.avatar(name, str(admin, "color"), str(admin, "avatar"))
	p.WriteString("<div><strong>" + html.EscapeString(name) + "</strong>")
	p.note(mode)
	p.WriteString("</div></div>")
	if !advanced {
		p.resourceControls(r)
		if owner {
			p.paragraph("Vous traitez les demandes de cet administrateur et de ses lecteurs.")
		} else {
			p.paragraph("Envoyez une demande depuis la fiche du livre. Le propriétaire choisit le fichier et lance le téléchargement pour vous et vos lecteurs.")
		}
		p.WriteString("</article>")
		return
	}
	switch str(r, "state") {
	case "pending":
		p.cmTag("À valider", "wait")
	case "suspended":
		p.cmTag("Suspendu", "wait")
	case "active":
		p.cmTag("Actif", "ok")
	default:
		p.cmTag("Non configuré", "wait")
	}
	p.WriteString("</div>")
	if r["state"] == "active" {
		if owner {
			p.paragraph("Cet administrateur traite les demandes de son groupe avec ses propres services.")
		} else {
			p.paragraph("Vous traitez les demandes de vos lecteurs avec vos propres services.")
		}
	}
	if url := str(obj(r["prowlarr"]), "url"); url != "" {
		torrent := obj(r["torrent"])
		id, title := "torrent", "qBittorrent"
		if torrent["client"] == "transmission" {
			id, title = "transmission", "Transmission"
		}
		p.WriteString(`<div class="cmEndpoints"><b>`)
		p.cmLogo("prowlarr")
		p.WriteString("Prowlarr</b><span>" + html.EscapeString(url) + "</span><b>")
		p.cmLogo(id)
		p.WriteString(title + "</b><span>" + html.EscapeString(str(torrent, "url")) + "</span></div>")
		if torrent["retrieval"] == "folder" {
			status := "à monter sur le serveur"
			if yes(r["mounted"]) {
				status = "configuré"
			}
			p.WriteString("<small>" + html.EscapeString(str(r, "folderVariable")) + " · " + p.label(status) + "</small>")
		}
	} else {
		p.paragraph("Sans services actifs, les demandes restent en attente.")
	}
	p.WriteString(`<section class="cmUsage"><small>`)
	p.glyph("Clock", 15)
	p.WriteString(p.label("Dernières 24 heures") + "</small>")
	p.cmUsage("Demandes du groupe", number(r["requests"]), number(r["daily"]), "count")
	p.cmUsage("Volume total du groupe", number(r["bytes"]), number(r["volumeMB"])<<20, "bytes")
	p.WriteString("</section>")
	p.resourceControls(r)
	p.WriteString("</article>")
}
