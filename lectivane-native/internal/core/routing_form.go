package core

import (
	"context"
	"html"
	"slices"
)

// Load the rule, the inventory and the destination from the same database
// snapshot. Re-read all three on save, as for the original routing editor.
func (a *App) routingForm(ctx context.Context, u user, kind, id string) (M, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	if kind == "destination" && !slices.Contains(defs.Targets, id) {
		return nil, missing
	}
	rows, err := a.query(ctx, "SELECT id,config FROM services WHERE id IN ('classification',?,?)", id, "send"+id)
	if err != nil {
		return nil, err
	}
	configs := map[string]M{}
	for _, row := range rows {
		configs[str(row, "id")] = decode(row["config"])
	}
	rules := classificationSettings(configs["classification"])
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	result := M{}
	var accounts []M
	if kind == "simulate" || kind == "destination" {
		accounts, err = a.query(ctx, `SELECT id,name,enabled,"privateMail" FROM (`+directoryUsers+`) AS d ORDER BY id`, u.ID)
		if err != nil {
			return nil, err
		}
		for _, row := range accounts {
			if u.ID == a.ownerID.Load() && yes(row["privateMail"]) {
				hidePrivateMail(row)
			}
		}
	}
	switch kind {
	case "classification":
		p.WriteString(`<form data-form="classification">`)
		p.classification(rules)
		p.button("", "Enregistrer le classement", "Check", "")
		p.WriteString("</form>")
	case "simulate":
		p.simulation(false, yes(rules["enabled"]), accounts)
	case "destination":
		var plan M
		for _, d := range defs.Destinations {
			if d["id"] == id {
				plan = redact(combine(d, configs["send"+id], M{"folder": folder(id)}), "password")
				break
			}
		}
		if plan == nil {
			return nil, missing
		}
		config := configs[id]
		inventory := onlyFields(config, "url", "username", "libraryId", "detectShelves", "shelfTypes")
		inventory["enabled"] = enabled(config, id)
		p.destination(id, plan, rules, inventory, accounts)
		result["plan"] = onlyFields(plan, "id", "mode", "libraryId", "pathId", "pathLabel", "folder", "formats", "routes")
		if yes(inventory["enabled"]) && supportsShelfSelection(id) {
			result["inventory"] = inventory
		}
	default:
		return nil, missing
	}
	result["html"] = p.String()
	return result, nil
}

func supportsShelfSelection(id string) bool {
	return among(id, "grimmory", "bookorbit", "komga", "kavita", "jellyfin")
}

func (p *panel) classification(c M) {
	p.WriteString(`<section class="autoRules">`)
	p.check("autoClassify", "Classer automatiquement les nouvelles demandes", yes(c["enabled"]))
	p.note("Pour tous les serveurs. Lectivane utilise le genre, le titre et le nom du fichier. En cas de contradiction, un administrateur vérifie le type.")
	p.WriteString("<details data-fallback")
	if !yes(c["enabled"]) {
		p.WriteString(" hidden")
	}
	p.WriteString("><summary>" + p.label("CBZ et CBR sans genre identifiable") + "</summary>")
	p.note("Ces formats peuvent contenir une BD ou un manga. « Faire vérifier » met la demande en attente.")
	p.WriteString(`<div class="fieldGrid">`)
	options := []formOption{{"review", "Faire vérifier"}, {"manga", "Manga"}, {"bd", "Bande dessinée"}, {"book", "Livre numérique"}}
	p.choose("cbz", "Fichier CBZ", str(c, "cbz"), options...)
	p.choose("cbr", "Fichier CBR", str(c, "cbr"), options...)
	p.WriteString("</div></details></section>")
}

func (p *panel) destination(id string, c, rules, inventory M, accounts []M) {
	name := str(definitionsByID[id], "name")
	attrs := `data-id="` + html.EscapeString(id) + `"`
	p.WriteString(`<form data-form="destination" class="routingEditor" ` + attrs + ">")
	p.classification(rules)
	p.WriteString(`<section class="importChoices">`)
	p.check("enabled", interfaceText(p.lang, "Importer les téléchargements dans")+" "+name, yes(c["enabled"]))
	p.WriteString(`<details class="importSettings"`)
	direct := among(id, "grimmory", "bookorbit", "calibre")
	if direct && c["mode"] == "upload" && !yes(c["password"]) {
		p.WriteString(" open")
	}
	p.WriteString("><summary>" + p.label("Connexion et mode d’import") + "</summary>")
	p.importMethod(id, name, c)
	p.WriteString(`<div id="folderSettings"><p>`)
	switch id {
	case "grimmory":
		p.WriteString(p.label("Les fichiers attendront votre validation dans Bookdrop."))
	case "bookorbit":
		p.WriteString(p.label("Partagez ce dossier avec Library Dock. Activez le classement automatique dans BookOrbit si souhaité."))
	case "calibre":
		p.WriteString(p.label("Montez le même dossier dans /cwa-book-ingest sur Calibre-Web Automated."))
	default:
		p.WriteString(p.label("Partagez ce dossier avec la bibliothèque") + " " + html.EscapeString(name) + " " + p.label("et activez son analyse périodique. Chaque EPUB, PDF, CBZ ou CBR aura son propre sous-dossier."))
	}
	p.WriteString("</p><strong>" + html.EscapeString(first(str(c, "folder"), interfaceText(p.lang, "Volume à configurer sur le serveur"))) + "</strong></div>")
	if direct {
		p.uploadOptions(id, c, str(inventory, "url"))
	}
	p.WriteString("<div data-test-storage>")
	p.button("testDestination", "Tester la connexion", "Radio", attrs)
	p.WriteString("</div>")
	p.field("template", "Modèle de nom du fichier", "text", str(c, "template"), `maxlength="120"`)
	p.note("{titre}, {auteur}, {annee}, {format}, {lecteur}. Le numéro de demande et l’extension sont ajoutés automatiquement.")
	p.WriteString(`</details><div class="routeHeading"><h3>` + p.label("Destinations par type") + "</h3><div data-load-paths>")
	p.button("testDestination", "Charger les bibliothèques", "RefreshCw", attrs)
	p.WriteString(`</div></div><div id="testResult" role="status"></div><div id="importRoutes"></div><small data-inactive>` + p.label("Import désactivé pour") + " " + html.EscapeString(name) + p.label(". Vous pouvez préparer les destinations à l’avance.") + "</small></section>")
	p.simulation(true, yes(rules["enabled"]), accounts)
	if yes(inventory["enabled"]) && supportsShelfSelection(id) {
		p.WriteString(`<details class="shelfOptions"><summary>` + p.label("Classement des titres déjà en bibliothèque") + "</summary>")
		p.note("À la prochaine synchronisation, Lectivane peut compléter un genre manquant à partir de la bibliothèque d’origine. Aucun fichier ne sera déplacé.")
		p.check("detectShelves", "Reconnaître les bibliothèques nommées « Mangas » ou « BD »", inventory["detectShelves"] != false)
		p.WriteString(`<div id="shelfFields"></div>`)
		p.button("inventoryChoices", "Afficher les bibliothèques du catalogue", "RefreshCw", attrs)
		p.WriteString(`<small data-inventory-result role="status"></small></details>`)
	}
	p.button("", "Enregistrer les réglages", "Check", "")
	p.WriteString("</form>")
}

func (p *panel) importMethod(id, name string, c M) {
	mode := str(c, "mode")
	switch id {
	case "grimmory":
		p.choose("mode", "Mode d’import", mode, formOption{"upload", "API de la bibliothèque Grimmory"}, formOption{"folder", "Dossier Bookdrop (validation dans Grimmory)"})
	case "bookorbit":
		p.choose("mode", "Mode d’import", mode, formOption{"upload", "API de BookOrbit"}, formOption{"folder", "Dossier Library Dock"})
	case "calibre":
		p.choose("mode", "Mode d’import", mode, formOption{"upload", "Envoi direct à Calibre-Web"}, formOption{"folder", "Dossier de Calibre-Web Automated"})
	default:
		p.choose("mode", "Mode d’import", "folder", formOption{"folder", interfaceText(p.lang, "Dossier surveillé par") + " " + name})
	}
}

func (p *panel) uploadOptions(id string, c M, url string) {
	p.WriteString(`<div id="uploadSettings" class="stack">`)
	label, password := "Adresse du serveur", "Mot de passe"
	switch id {
	case "grimmory":
		label = "Adresse de Grimmory pour les imports"
		p.note("Utilisez un compte local Grimmory autorisé à ajouter des fichiers. Les identifiants OPDS sont distincts.")
	case "bookorbit":
		password = "Clé API BookOrbit"
		p.note("Créez une clé API BookOrbit avec le droit d’ajout dans la bibliothèque choisie.")
	default:
		p.note("Activez les envois dans Calibre-Web et utilisez un compte local avec le droit d’ajouter des livres.")
	}
	p.libraryURL("url", label, first(str(c, "url"), url))
	if id == "grimmory" {
		p.note("Pour les gros PDF et BD, indiquez ici l’adresse directe de Grimmory sur votre réseau de confiance, avec son port. Préférez HTTPS. Cette adresse sert aux envois et à leur actualisation. L’adresse des lecteurs et celle de synchronisation restent inchangées.")
		p.note("Si vous changez d’adresse, saisissez à nouveau le mot de passe puis cliquez sur « Charger les bibliothèques » pour vérifier les destinations.")
	}
	p.WriteString(`<div class="fieldGrid">`)
	if id != "bookorbit" {
		p.field("username", "Identifiant", "text", str(c, "username"), `autocomplete="off"`)
	}
	if id == "bookorbit" && !yes(c["password"]) {
		p.field("password", password, "password", "", `autocomplete="new-password" placeholder="bok_…"`)
	} else {
		p.secret("password", password, yes(c["password"]))
	}
	p.WriteString("</div></div>")
}
