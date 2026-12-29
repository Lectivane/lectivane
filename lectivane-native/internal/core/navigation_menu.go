package core

import (
	"html"
	"strings"
)

// Only inputs affecting the menu belong in this fingerprint. A new request,
// a clock tick or a change in the active page should not rebuild the sidebar.
func addNavigationMenu(root M, u user, prefs profile, lang, known string) {
	mail := obj(root["mail"])
	profileMail := onlyFields(mail, "address", "automatic", "device")
	linked := yes(obj(root["kobo"])["linked"])
	source := ""
	if u.Library != "" {
		for _, provider := range viewRows(root, "loginProviders") {
			if str(provider, "id") == u.Library {
				source = str(provider, "name")
				break
			}
		}
	}
	version := digest(encoded([]any{u, lang, root["version"], root["setup"], root["community"] != nil, root["discovery"] != nil,
		root["canSetInterfaceDefault"], root["shelfEnabled"], linked, prefs.Avatar, prefs.Display, prefs.Color, prefs.Rename,
		profileMail, source, obj(root["oidc"])["enabled"], root["accountRemoval"], str(obj(root["policy"]), "summary")}))
	root["menuVersion"] = version
	if version == known {
		return
	}
	side := panel{lang: lang}
	side.navigation(root, u)
	prefsMenu := panel{lang: lang}
	prefsMenu.menuPreferences(root, u)
	result := M{"side": side.String(), "settings": prefsMenu.String()}
	if u.ID != 0 {
		account := panel{lang: lang}
		account.menuIdentity(u, prefs, true)
		result["account"] = account.String()
		home := panel{lang: lang}
		home.menuProfile(root, u, prefs, linked, first(source, u.Library))
		result["profile"] = home.String()
	}
	root["menu"] = result
}

var navigationGenres = []struct{ name, color string }{
	{"Science-fiction", "#8080cf"}, {"Roman", "#e7925f"}, {"Thriller", "#438c91"}, {"Fantastique", "#d07792"}, {"Aventure", "#66a27b"},
}

func (p *panel) navLink(id, label, icon string) {
	p.WriteString(`<button type="button" class="navItem" data-action="nav" data-id="` + id + `" data-title="` + p.label(label) + `">`)
	p.glyph(icon, 21)
	p.WriteString(p.label(label))
	if among(id, "queue", "requests", "community", "imports", "issues") {
		p.WriteString(`<span class="count"></span>`)
	}
	p.WriteString("</button>")
}

func (p *panel) navigation(root M, u user) {
	p.WriteString(`<div class="brandRow"><button class="brand" data-action="nav" data-id="home"><img src="/assets/mark.svg" alt="">Lectivane</button><button type="button" class="iconBtn hideWide" data-action="menu" aria-label="` + p.label("Fermer le menu") + `">`)
	p.glyph("X", 20)
	p.WriteString(`</button></div><div class="sideScroll"><nav>`)
	p.navLink("home", "Découvrir", "Compass")
	p.navLink("library", "Bibliothèque", "LibraryBig")
	if u.ID != 0 {
		p.navLink("series", "Séries", "BookCopy")
	}
	favorites := "Mes favoris"
	if yes(root["shelfEnabled"]) || yes(obj(root["kobo"])["linked"]) {
		favorites = "Mon étagère"
	}
	p.navLink("favorites", favorites, "Bookmark")
	if u.Admin == 1 {
		p.navLink("requests", "Demandes", "ClipboardList")
		p.navLink("queue", "Téléchargements", "Download")
	} else {
		p.navLink("requests", "Mes demandes", "ClipboardList")
	}
	if u.ID != 0 {
		p.navLink("issues", "Signalements", "CircleAlert")
	}
	p.WriteString("</nav>")
	if u.Admin == 1 || root["community"] != nil {
		p.WriteString(`<div class="genres admin"><h3>` + p.label("Administration") + "</h3>")
		if u.Admin == 1 {
			p.navLink("admin", "Vue d’ensemble", "LayoutGrid")
		}
		if root["community"] != nil {
			p.navLink("community", "Communauté", "Users")
			p.navLink("imports", "À importer", "Inbox")
		}
		if u.Admin == 1 {
			p.navLink("services", "Connexions", "Link2")
			p.navLink("users", "Utilisateurs", "Users")
		}
		p.WriteString("</div>")
	}
	p.WriteString(`<div class="genres genreShortcuts"><h3>` + p.label("Genres") + "</h3>")
	for _, g := range navigationGenres {
		p.WriteString(`<button type="button" class="navItem" data-action="genre" data-id="` + g.name + `"><i style="background:` + g.color + `"></i>` + p.label(g.name) + "</button>")
	}
	p.WriteString(`<button type="button" class="navItem more" data-action="genres">`)
	p.glyph("LayoutGrid", 18)
	p.WriteString("<span>" + p.label("Tous les genres") + "</span>")
	p.glyph("ChevronRight", 16)
	p.WriteString(`</button></div></div><div class="sideFoot"><button type="button" class="btn navItem" data-action="settings">`)
	p.glyph("Settings", 17)
	p.WriteString(p.label("Paramètres") + `</button><div class="live"><i></i><span id="serverText"></span>`)
	if version := str(root, "version"); version != "" {
		p.WriteString(`<small class="appVersion" title="` + p.label("Version de Lectivane") + `">v` + html.EscapeString(version) + "</small>")
	}
	p.WriteString(`</div><a class="sourceLink" href="/licence?lang=` + html.EscapeString(p.lang) + `" target="_blank" rel="noopener noreferrer">` + p.label("Licence et code source") + " ")
	p.glyph("ExternalLink", 13)
	p.WriteString("</a></div>")
}

func (p *panel) menuPreferences(root M, u user) {
	p.WriteString(`<div class="stack"><h3>` + p.label("Mes préférences") + "</h3>")
	if root["discovery"] != nil {
		p.button("discovery", "Découverte et langue", "Compass", "")
	}
	p.WriteString(`<span data-theme-control></span>`)
	if u.ID != 0 {
		p.button("profile", "Mon profil", "UserRound", "")
	} else if yes(root["setup"]) {
		p.button("login", "Créer le premier compte", "UserRound", "")
	} else {
		p.button("login", "Se connecter", "UserRound", "")
	}
	if u.Admin == 1 {
		p.WriteString("<h3>" + p.label("Serveur") + "</h3>")
		if yes(root["canSetInterfaceDefault"]) {
			p.button("interfaceDefault", "Langue par défaut du serveur", "Languages", "")
		}
		p.button("nav", "Administration", "LayoutGrid", `data-id="admin"`)
		if root["discovery"] != nil {
			p.button("defaultDiscovery", "Accueil par défaut du serveur", "Compass", "")
		}
		p.button("nav", "Connexions", "Link2", `data-id="services"`)
		p.button("nav", "Utilisateurs", "Users", `data-id="users"`)
	}
	p.WriteString("</div>")
}

func (p *panel) menuIdentity(u user, prefs profile, compact bool) {
	name := first(prefs.Display, u.Name)
	role := "Lecteur"
	if u.Role == "owner" {
		role = "Propriétaire"
	} else if u.Role == "manager" || u.Admin == 1 {
		role = "Administrateur"
	}
	if compact {
		p.WriteString(`<button type="button" class="profile" data-action="profile" aria-label="` + p.label("Mon profil") + `">`)
	} else {
		p.WriteString(`<div class="identityCard">`)
	}
	p.avatar(name, prefs.Color, prefs.Avatar)
	if compact {
		p.WriteString("<span>" + html.EscapeString(name) + "<small>" + p.label(role) + "</small></span>")
		p.glyph("ChevronDown", 16)
		p.WriteString("</button>")
		return
	}
	p.WriteString("<div><h3>" + html.EscapeString(name) + "</h3><small>" + p.label(role))
	if prefs.Display != "" {
		p.WriteString(" · " + html.EscapeString(u.Name))
	}
	p.WriteString("</small></div></div>")
}

func (p *panel) menuProfile(root M, u user, prefs profile, linked bool, source string) {
	p.menuIdentity(u, prefs, false)
	p.WriteString(`<div class="profileStats">`)
	for _, label := range []string{"Favoris", "Demandes", "Terminées"} {
		p.WriteString("<span><b></b>" + p.label(label) + "</span>")
	}
	p.WriteString("</div><small>" + html.EscapeString(str(obj(root["policy"]), "summary")) + "</small>")
	if u.Proxy {
		p.paragraph("Connexion par proxy. Déconnectez-vous auprès du fournisseur d’identité.")
	} else {
		mail := obj(root["mail"])
		if address := str(mail, "address"); address != "" {
			mode := "Envoi sur demande"
			if yes(mail["automatic"]) {
				mode = "Envoi automatique"
			}
			p.WriteString("<p>" + html.EscapeString(address) + " · " + p.label(mode) + "</p>")
		}
		if device := str(mail, "device"); device != "" {
			p.WriteString("<p>" + p.label("Liseuse") + " · " + html.EscapeString(device) + "</p>")
		}
	}
	p.WriteString(`<div class="stack">`)
	p.button("personal", "Personnaliser mon profil", "UserRound", "")
	label := "Associer ma Kobo"
	if linked {
		label = "Ma Kobo"
	}
	p.button("kobo-settings", label, "BookOpen", "")
	if u.Proxy {
		p.button("personalMail", "Mon adresse de réception", "Mail", "")
	}
	p.button("notifications", "Activité récente", "Bell", "")
	if !u.Proxy {
		if prefs.Rename {
			p.button("rename", "Changer mon identifiant", "Settings2", "")
		}
		p.button("security", "Double authentification", "ShieldCheck", "")
		switch {
		case u.Library != "":
			p.WriteString("<small>" + p.label("Connexion via") + " " + html.EscapeString(source) + ". " + p.label("Modifiez le mot de passe dans votre bibliothèque.") + "</small>")
		case u.OIDC != 0:
			p.note("Session OpenID Connect. La déconnexion ferme cette session Lectivane.")
		default:
			p.button("changePass", "Modifier le mot de passe", "KeyRound", "")
			if u.Managed != nil && *u.Managed == 0 {
				p.button("linkAccount", "Dissocier mon identité OIDC", "ShieldCheck", "")
			} else if yes(obj(root["oidc"])["enabled"]) {
				p.button("linkAccount", "Associer mon identité OIDC", "ShieldCheck", "")
			}
		}
	}
	p.button("settings", "Paramètres", "Settings", "")
	if !u.Proxy {
		p.button("logout", "Se déconnecter", "LogOut", "")
	}
	p.WriteString("</div>")
	if access := obj(root["accountRemoval"]); len(access) > 0 {
		p.WriteString(`<div class="accountRemoval">`)
		if yes(access["allowed"]) {
			p.WriteString(`<button type="button" class="btn ghost danger" data-action="closeAccount">`)
			p.glyph("Trash2", 17)
			p.WriteString(p.label("Supprimer mon compte") + "</button>")
		} else if reason := strings.TrimSpace(str(access, "reason")); reason != "" {
			p.note(reason)
		}
		p.WriteString("</div>")
	}
}
