package core

import (
	"context"
	"html"
)

// A community manager may edit only their own approved connection. Apply
// the same restriction to the credentials view as to connection tests.
func (a *App) serviceSetup(ctx context.Context, u user, id string) (M, error) {
	provider := connector(id)
	if definitionsByID[provider] == nil || id == "torrent" {
		return nil, missing
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	if namedServer(id) {
		if !libraryID(provider) || a.ownerID == 0 || !among(u.Role, "owner", "manager") {
			return nil, forbidden
		}
		row, err := a.one(ctx, `SELECT s.url,c.config,c.sync_minutes FROM community_servers s LEFT JOIN services c ON c.id=s.id
 WHERE s.id=? AND s.provider=? AND s.approved AND NOT s.retired AND s.manager=?`, id, provider, u.ID)
		if err != nil {
			return nil, forbidden
		}
		c := redact(decode(row["config"]), "key", "password", "token")
		c["url"] = row["url"]
		c["syncMinutes"] = a.configuredInterval(row)
		p.sharedLibrary(provider, c, u.ID == a.ownerID)
	} else {
		if !a.canManageInstance(u) {
			return nil, forbidden
		}
		rows, err := a.query(ctx, "SELECT config,sync_minutes FROM services WHERE id=?", id)
		if err != nil {
			return nil, err
		}
		var row M
		if len(rows) > 0 {
			row = rows[0]
		}
		c := redact(decode(row["config"]), "key", "password", "token")
		c["enabled"] = enabled(c, id)
		c["syncMinutes"] = a.configuredInterval(row)
		p.instanceService(id, c)
	}
	return M{"html": p.String()}, nil
}

func (p *panel) instanceService(id string, c M) {
	library := libraryID(id)
	if !library {
		p.WriteString("<p>" + p.label(str(definitionsByID[id], "help")) + "</p>")
	}
	p.WriteString(`<form data-form="service" data-id="` + html.EscapeString(id) + `">`)
	if library {
		p.check("enabled", "Synchroniser le catalogue", yes(c["enabled"]))
		p.check("shareFiles", "Autoriser les lecteurs à récupérer les fichiers", yes(c["shareFiles"]))
		p.note("Téléchargement et envoi à l’adresse du profil, selon les formats autorisés. Les administrateurs ont déjà accès aux fichiers.")
	} else {
		p.check("enabled", "Activer cette connexion", yes(c["enabled"]))
		switch id {
		case "prowlarr":
			p.check("distantResults", "Autoriser les lecteurs à afficher les résultats écartés", yes(c["distantResults"]))
			p.note("En cas de doute sur le titre, le tome ou l’auteur, la validation reste obligatoire par défaut. Pour permettre à un lecteur de confirmer lui-même le fichier, ouvrez Utilisateurs → Autorisations. La langue, le format et les sources autorisées restent respectés.")
		case "hardcover":
			p.check("series", "Compléter les séries à l’ouverture", c["series"] != false)
			p.note("Lectivane recherche la série, l’auteur ou l’ISBN sur Hardcover. Les résultats par langue sont conservés pendant 24 h.")
		}
	}
	p.serviceCredentials(id, c, false)
	switch {
	case library:
		p.loginOptions(id, c, true, false)
		p.syncOptions(c)
		p.WriteString(`<div id="testResult" role="status"></div><div class="actions">`)
		p.button("testLibrary", "Tester la connexion", "Radio", `data-id="`+html.EscapeString(id)+`"`)
		p.save()
		p.WriteString("</div>")
	case id == "comicvine":
		p.connectionTest("Tester la clé")
	default:
		p.save()
	}
	p.WriteString("</form>")
}

func (p *panel) libraryURL(key, label, value string) {
	example := "http://192.168.1.2:6060"
	extra := ""
	if key == "public" {
		example = "https://livres.exemple.fr"
		extra = p.label("Racine de l’interface Web pour ouvrir directement les fiches. Gardez le sous-dossier éventuel et retirez le chemin OPDS.") + " "
	}
	p.WriteString(`<div class="addressField">`)
	p.field(key, label, "text", value, `inputmode="url" autocomplete="off" spellcheck="false" autocapitalize="off" data-library-address maxlength="500" placeholder="`+example+`" aria-describedby="hint-`+key+`"`)
	p.WriteString(`<small id="hint-` + key + `">` + extra + p.label("Sans préfixe, Lectivane ajoute https:// pour un domaine public et http:// pour le réseau local.") + "</small></div>")
}

func (p *panel) serviceCredentials(id string, c M, shared bool) {
	for _, raw := range asList(definitionsByID[id]["fields"]) {
		pair := asList(raw)
		key, label := text(pair[0]), text(pair[1])
		kind := "text"
		if len(pair) > 2 {
			kind = first(text(pair[2]), kind)
		}
		if shared && among(key, "url", "public") {
			continue
		}
		switch {
		case key == "libraryId":
			// The browser populates the list after testing, without losing a saved restriction.
			p.WriteString(`<div data-library-picker="` + html.EscapeString(id) + `"><input type="hidden" name="libraryId" value="` + html.EscapeString(str(c, key)) + `"></div>`)
			continue
		case libraryID(id) && kind == "url":
			p.libraryURL(key, label, str(c, key))
			continue
		case among(id, "grimmory", "bookorbit") && among(key, "username", "password"):
			if shared {
				label += " OPDS"
			} else {
				label = interfaceText(p.lang, label) + " OPDS"
			}
		case shared && id == "kavita" && key == "key":
			label = "Clé API Kavita (Auth Key)"
		}
		if kind == "password" {
			if shared {
				p.secret(key, label, yes(c[key]))
			} else {
				hint := ""
				if yes(c[key]) {
					hint = p.label("Déjà renseigné · vide pour conserver")
				}
				p.field(key, label, kind, "", `autocomplete="new-password" placeholder="`+hint+`"`)
			}
		} else {
			p.field(key, label, kind, str(c, key), `autocomplete="off"`)
		}
	}
}

func (p *panel) sharedLibrary(id string, c M, owner bool) {
	p.WriteString(`<div class="cmCredentials"><div class="fieldGrid">`)
	p.serviceCredentials(id, c, true)
	p.WriteString(`</div><small role="status" data-check></small></div>`)
	p.sharingOptions(id, c)
	p.loginOptions(id, c, owner, true)
	p.syncOptions(c)
}

func (p *panel) sharingOptions(id string, c M) {
	scope := "catalog"
	switch {
	case !yes(c["enabled"]):
		scope = "off"
	case yes(c["shareFiles"]):
		scope = "files"
	case yes(c["askFiles"]):
		scope = "ask"
	}
	p.WriteString(`<fieldset class="cmShare" aria-describedby="cmShareAudience"><legend>` + p.label("Quel accès donner aux lecteurs de Lectivane ?") + `</legend><small id="cmShareAudience">` + p.label("Ce choix s’applique à tous les lecteurs, locaux et importés, quel que soit l’administrateur qui les gère.") + "</small><div>")
	for _, mode := range []struct{ key, title, hint string }{
		{"off", "Ne pas partager", "Les titres sont masqués. La connexion des lecteurs se règle séparément."},
		{"catalog", "Voir les fiches", "Les lecteurs voient les fiches sans pouvoir télécharger les fichiers de ce serveur."},
		{"ask", "Télécharger sur demande", "Après validation, le lecteur peut télécharger cet exemplaire pendant 7 jours."},
		{"files", "Télécharger directement", "Chacun peut télécharger les formats autorisés pour son compte sans attendre votre validation."},
	} {
		p.WriteString(`<label class="loginChoice"><input type="radio" name="scope" value="` + mode.key + `"`)
		if scope == mode.key {
			p.WriteString(" checked")
		}
		p.WriteString(" required><span><strong>" + p.label(mode.title))
		if mode.key == "files" {
			p.WriteString(` <span class="cmRecommended">` + p.label("Recommandé") + "</span>")
		}
		p.WriteString("</strong><small>" + p.label(mode.hint) + "</small></span></label>")
	}
	p.WriteString(`</div><div class="cmExtras"><small class="cmAccessHelp">` + p.label("Le responsable traite les demandes dans Communauté → Imports et accès. Il peut aussi retirer un accès.") + "</small>")
	p.check("shareMail", "Autoriser aussi l’envoi des fichiers par mail", yes(c["shareMail"]))
	if supportsLogin(id) {
		p.check("public", "Afficher le lien vers ce serveur aux lecteurs", str(c, "public") != "")
	}
	p.WriteString("</div></fieldset>")
}

func (p *panel) loginOptions(id string, c M, owner, shared bool) {
	if !supportsLogin(id) {
		return
	}
	name := html.EscapeString(str(definitionsByID[id], "name"))
	active := yes(c["allowLogin"])
	invited := c["onlyImported"] != false
	p.WriteString(`<section class="readerLogin"><label class="check"><input type="checkbox" name="allowLogin"`)
	if active {
		p.WriteString(" checked")
	}
	p.WriteString("> " + p.label("Autoriser la connexion avec") + " " + name + `</label><small data-login-off`)
	if active {
		p.WriteString(" hidden")
	}
	p.WriteString(">" + p.label("La synchronisation des livres fonctionne aussi sans cette option.") + `</small><div data-login-options data-server="` + html.EscapeString(str(c, "url")) + `"`)
	if !active {
		p.WriteString(" hidden")
	}
	p.WriteString(">")
	p.note("Les lecteurs utilisent leurs identifiants pour entrer dans Lectivane. Cocher cette case n’importe aucun compte.")
	if owner {
		p.WriteString("<fieldset><legend>" + p.label("Qui peut se connecter ?") + "</legend>")
	}
	for _, opt := range []struct{ value, label, help string }{
		{"invited", "Lecteurs déjà ajoutés uniquement", "Seuls les lecteurs déjà liés à ce serveur peuvent entrer. Aucun e-mail d’invitation n’est envoyé."},
		{"all", "Tous les comptes du serveur", "Chaque compte valide obtient un profil lecteur à sa première connexion, sans import préalable."},
	} {
		checked := (opt.value == "invited") == invited
		if owner {
			p.WriteString(`<label class="loginChoice"><input type="radio" name="onlyImported" value="` + opt.value + `"`)
			if checked {
				p.WriteString(" checked")
			}
			p.WriteString("><span><strong>" + p.label(opt.label) + "</strong><small>" + p.label(opt.help) + "</small></span></label>")
		} else if checked {
			p.WriteString(`<div class="loginPolicy"><strong>` + p.label(opt.label) + "</strong><small>" + p.label(opt.help) + " " + p.label("Le propriétaire de Lectivane définit cette règle.") + "</small></div>")
		}
	}
	if owner {
		p.WriteString("</fieldset>")
	}
	p.WriteString(`<div class="loginImport"><strong>` + p.label("Import facultatif des lecteurs") + "</strong>")
	if shared {
		p.note("Vous gérez ce serveur. Après enregistrement, cliquez sur « Importer les lecteurs » sur sa fiche et cochez les comptes souhaités.")
	} else {
		p.note("Pour choisir les lecteurs, enregistrez puis ouvrez Utilisateurs → Importer des utilisateurs.")
	}
	p.WriteString("</div>")
	if owner {
		login := "identifiant"
		if id == "komga" {
			login = "adresse e-mail"
		}
		p.WriteString("<details><summary>" + p.label("Paramètres avancés") + "</summary>")
		p.field("loginURL", "Autre adresse de connexion", "text", str(c, "loginURL"), `maxlength="500" inputmode="url" autocomplete="off" spellcheck="false" placeholder="https://bibliotheque.exemple.fr" aria-describedby="loginURLHint"`)
		p.WriteString(`<small id="loginURLHint"><span data-login-optional>` + p.label("Laissez ce champ vide pour utiliser l’adresse du serveur.") + `</span><span data-login-required hidden>` + p.label("Indiquez l’adresse HTTPS de") + " " + name + " " + p.label("pour la connexion des lecteurs.") + "</span></small>")
		p.WriteString("<small>" + p.label("Le lecteur utilise son") + " " + p.label(login) + " " + p.label("et son mot de passe") + " " + name + p.label(". Pour un premier accès sans import ou en cas d’homonymie, il sélectionne son serveur dans « Choisir mon compte ».") + "</small>")
		if id == "calibre" {
			p.note("Le thème Calibre-Web doit permettre de vérifier le profil.")
		}
		p.WriteString("</details>")
	}
	p.WriteString("</div></section>")
}

var syncIntervals = []formOption{{"0", "Manuellement"}, {"15", "Toutes les 15 minutes"}, {"30", "Toutes les 30 minutes"}, {"60", "Toutes les heures"}, {"120", "Toutes les 2 heures"}, {"360", "Toutes les 6 heures"}, {"720", "Toutes les 12 heures"}, {"1440", "Tous les jours"}, {"10080", "Toutes les semaines"}}

func (p *panel) syncOptions(c M) {
	values := syncIntervals
	minutes := first(str(c, "syncMinutes"), "60")
	selected := "custom"
	for _, v := range values {
		if v.value == minutes {
			selected = minutes
			break
		}
	}
	p.WriteString(`<div class="syncPreferences">`)
	p.choose("syncMinutes", "Fréquence de synchronisation", selected, append(values, formOption{"custom", "Personnaliser…"})...)
	p.WriteString(`<label class="field" data-interval`)
	if selected != "custom" {
		p.WriteString(" hidden")
		minutes = "60"
	}
	p.WriteString(">" + p.label("Intervalle en minutes") + `<input type="number" inputmode="numeric" name="customMinutes" min="5" max="10080" step="1" value="` + html.EscapeString(minutes) + `" required`)
	if selected != "custom" {
		p.WriteString(" disabled")
	}
	hint := "Le délai commence à la fin de chaque synchronisation. Les imports sont vérifiés séparément."
	switch selected {
	case "custom":
		hint = "De 5 minutes à 7 jours (10 080 minutes)."
	case "0":
		hint = "Vous gardez le bouton de synchronisation et les vérifications après import."
	}
	p.WriteString("></label><small data-sync-help>" + p.label(hint) + "</small></div>")
}
