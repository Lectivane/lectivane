package core

import (
	"context"
	"html"
	"strings"
)

var importDecisionsMenu = []formOption{{"off", "Ne pas importer"}, {"ask", "Me demander"}, {"auto", "Automatique"}}
var receiveKinds = []formOption{{"book", "Livres numériques"}, {"audio", "Livres audio"}, {"manga", "Mangas"}, {"bd", "Bandes dessinées"}}

func (a *App) receptionForm(ctx context.Context, u user, id string, p *panel) (M, error) {
	manager, err := a.destinationManager(ctx, id)
	if err != nil || manager != u.ID || !yes(a.config("send" + id)["enabled"]) {
		return nil, forbidden
	}
	mode, notify, err := a.receptionChoice(ctx, id, u.ID)
	if err != nil {
		return nil, err
	}
	p.spaceStart("reception", id, 0)
	options := append([]formOption{{"inherit", "Selon les réglages de la bibliothèque"}}, importDecisionsMenu...)
	p.choose("mode", "Imports dans mes bibliothèques", mode, options...)
	p.note("Me demander ajoute une proposition à valider. Automatique importe les nouveaux titres après contrôle des doublons.")
	p.check("notify", "Me prévenir dans Lectivane pour chaque import ou proposition", notify)
	cfg := a.config(id)
	if !enabled(cfg, id) {
		p.note("Activez l’inventaire pour vérifier les doublons.")
	}
	return p.spaceEnd(libraryName(id, cfg), "Enregistrer"), nil
}

func folderReceiver(provider string) bool {
	return among(provider, "komga", "kavita", "jellyfin", "audiobookshelf")
}

func receiveKindAllowed(provider, kind string) bool {
	switch provider {
	case "audiobookshelf":
		return kind == "audio"
	case "komga", "kavita":
		return kind != "audio"
	default:
		return true
	}
}

func (p *panel) receiveForm(s, d M, mode string) M {
	id, label, provider := str(s, "id"), str(s, "label"), str(s, "provider")
	paths := among(provider, "bookorbit", "grimmory")
	p.spaceStart("receive", id, number(s["revision"]))
	p.WriteString(`<input type="hidden" name="version" value="` + html.EscapeString(str(d, "version")) + `">`)
	p.WriteString("<p>" + html.EscapeString(strings.ReplaceAll(interfaceText(p.lang, "Choisissez les livres à copier de Lectivane vers {nom}. Une synchronisation récente permet de vérifier que le livre est absent."), "{nom}", label)) + "</p>")
	if folderReceiver(provider) {
		state := "à monter sur le serveur"
		if folder(id) != "" {
			state = "configuré"
		}
		p.WriteString("<small>" + p.label("Volume dédié") + " · " + html.EscapeString(strings.ToUpper(strings.ReplaceAll(id, "-", "_"))) + "_DROP_DIR · " + p.label(state) + "</small>")
	} else {
		p.WriteString(`<div class="fieldGrid">`)
		secretLabel := "Clé API"
		if provider != "bookorbit" {
			p.field("username", "Compte d’import", "text", str(d, "username"), `autocomplete="off"`)
			secretLabel = "Mot de passe"
		}
		p.secret("password", secretLabel, str(d, "password") != "")
		p.WriteString("</div>")
		action := "Tester le compte"
		if paths {
			action = "Charger les bibliothèques"
		}
		p.button("cm-paths", action, "RefreshCw", `data-id="`+html.EscapeString(id)+`"`)
		p.WriteString(`<small role="status" data-check></small>`)
	}
	p.check("ownOnly", "Uniquement mes demandes et celles de mes lecteurs importés", d["ownOnly"] != false)
	warning := map[string]string{
		"off":  "Les imports de nouveaux livres sont suspendus dans « Imports et accès ».",
		"ask":  "« Imports et accès » demande votre accord pour toutes les catégories activées.",
		"auto": "« Imports et accès » active la copie automatique pour toutes les catégories activées.",
	}[mode]
	if warning != "" {
		p.WriteString(`<small class="cmImportRule">` + p.label(warning) + "</small>")
	} else {
		p.note("Avec « Me demander », chaque titre est proposé dans « À importer ». Avec « Automatique », les titres absents sont copiés sans validation.")
	}
	p.WriteString(`<div class="cmPanel">`)
	for _, choice := range receiveKinds {
		kind := choice.value
		if !receiveKindAllowed(provider, kind) {
			continue
		}
		p.WriteString(`<div class="cmPair">`)
		p.choose(kind, choice.label, first(str(obj(d["decisions"]), kind), "off"), importDecisionsMenu...)
		rule := receiveRoute(d, kind)
		if paths {
			p.WriteString(`<label class="field">` + p.label("Destination") + `<select name="path_` + kind + `"><option value="">` + p.label("Choisir…") + "</option>")
			if str(rule, "libraryId") != "" {
				p.WriteString(`<option value="saved" selected>` + html.EscapeString(first(str(rule, "pathLabel"), interfaceText(p.lang, "Bibliothèque enregistrée"))) + "</option>")
			}
			p.WriteString("</select></label>")
		} else if folderReceiver(provider) && kind != "book" {
			p.field("folder_"+kind, "Sous-dossier facultatif", "text", str(rule, "folder"), "")
		}
		p.WriteString("</div>")
	}
	p.WriteString("</div>")
	p.note("Une modification des règles annule les propositions et livraisons en attente de ce serveur.")
	return p.spaceEnd(interfaceText(p.lang, "Importer depuis Lectivane")+" · "+label, "Enregistrer")
}

func receiveRoute(d M, kind string) M {
	if kind == "book" {
		return d
	}
	return obj(obj(d["routes"])[kind])
}

// Resolve saved IDs from the current configuration. The browser only
// sends the selected items from a live path lookup and the form fields.
func receiveSelection(s, previous, b M) (M, error) {
	fields := obj(b["fields"])
	if str(fields, "version") != str(previous, "version") || number(s["revision"]) != number(b["revision"]) {
		return nil, conflict("Cette connexion vient de changer. Actualisez la page.")
	}
	provider := str(s, "provider")
	config := onlyFields(fields, "username", "password")
	config["mode"] = "upload"
	if folderReceiver(provider) {
		config["mode"] = "folder"
	}
	decisions, routes := M{}, M{}
	test := yes(b["test"])
	for _, option := range receiveKinds {
		kind := option.value
		action := first(str(fields, kind), "off")
		decisions[kind] = action
		if action == "off" || test {
			continue
		}
		if !receiveKindAllowed(provider, kind) {
			return nil, invalid
		}
		if among(provider, "bookorbit", "grimmory") {
			route := obj(obj(b["paths"])[kind])
			if fields["path_"+kind] == "saved" {
				route = receiveRoute(previous, kind)
			}
			if str(route, "libraryId") == "" {
				return nil, bad("Choisissez une destination pour " + strings.ToLower(option.label) + ".")
			}
			data := M{"libraryId": str(route, "libraryId"), "pathId": str(route, "pathId"), "pathLabel": first(str(route, "pathLabel"), str(route, "label"))}
			if kind == "book" {
				config = combine(config, data)
			} else {
				data["mode"] = "library"
				routes[kind] = data
			}
		} else if kind != "book" {
			routes[kind] = M{"mode": "same"}
			if dir := strings.TrimSpace(str(fields, "folder_"+kind)); dir != "" {
				routes[kind] = M{"mode": "folder", "folder": dir}
			}
		}
	}
	config["routes"] = routes
	return M{"config": config, "decisions": decisions, "ownOnly": yes(fields["ownOnly"]), "test": test}, nil
}
