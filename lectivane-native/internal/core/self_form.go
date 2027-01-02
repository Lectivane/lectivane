package core

import (
	"context"
	"html"
	"strings"
)

// A personal view never accepts another user's ID. Keep the profile editor
// independent of the administrator's directory and its masked addresses.
func (a *App) selfForm(ctx context.Context, u user, op string) (M, error) {
	if u.ID <= 0 {
		return nil, forbidden
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	local := !u.Proxy && u.Library == "" && u.OIDC == 0 && (u.Managed == nil || *u.Managed == 0)
	switch op {
	case "profile":
		prefs, err := a.preferences(ctx, u)
		if err != nil {
			return nil, err
		}
		mail := a.recipient(u.ID)
		smtp := a.cfg.Defaults.mailForm(a.config("smtp"))
		if yes(smtp["enabled"]) {
			mail["enabled"] = true
			mail["sender"] = smtp["from"]
		}
		p.profileFields(u.Name, prefs)
		p.profileLanguages(prefs.InterfaceLanguage, a.cfg.Defaults.interfaceDefault(a.config("interface")))
		p.profileDelivery(mail)
		p.profileDiscovery(prefs, obj(a.policy(u.ID)["rules"]), a.language(u.ID))
		p.button("", "Enregistrer mon profil", "Check", "")
	case "delete":
		if !local || u.ID == a.ownerID.Load() {
			return nil, forbidden
		}
		if u.Admin == 1 {
			var other bool
			if err := a.db.QueryRowContext(ctx, otherLocalAdmin, u.ID).Scan(&other); err != nil {
				return nil, err
			}
			if !other {
				return nil, forbidden
			}
		}
		p.removeSelf(u)
	case "rename":
		if !a.canRename(u) {
			return nil, forbidden
		}
		p.WriteString("<p>" + p.label("Votre identifiant de connexion actuel est") + " <b>" + html.EscapeString(u.Name) + "</b>" + p.label(". Vos favoris et demandes seront conservés. Les autres sessions seront fermées.") + `</p><form data-form="rename">`)
		p.field("name", "Nouvel identifiant", "text", u.Name, `minlength="2" maxlength="50" autocomplete="username" required`)
		p.passwordPrompt("current")
		p.button("", "Modifier mon identifiant", "Check", "")
	case "password":
		if !local {
			return nil, forbidden
		}
		p.WriteString(`<form data-form="password">`)
		p.passwordPrompt("current")
		p.field("password", "Nouveau mot de passe", "password", "", `minlength="10" maxlength="256" autocomplete="new-password" placeholder="`+p.label("10 caractères minimum")+`" required`)
		p.button("", "Enregistrer", "", "")
	case "link", "unlink":
		if !local || (op == "unlink") != (u.Managed != nil && *u.Managed == 0) {
			return nil, forbidden
		}
		label := "Continuer"
		if op == "unlink" {
			label = "Dissocier"
			p.paragraph("Les sessions OIDC de ce compte seront fermées.")
		} else {
			if !yes(combine(defs.OIDC, a.config("oidc"))["enabled"]) {
				return nil, forbidden
			}
			p.paragraph("Confirmez votre mot de passe local, puis connectez-vous à votre fournisseur pour conserver votre bibliothèque et vos demandes.")
		}
		p.WriteString(`<form data-form="` + op + `">`)
		p.passwordPrompt("password")
		p.button("", label, "ShieldCheck", "")
	default:
		return nil, invalid
	}
	p.WriteString("</form>")
	return M{"html": p.String()}, nil
}

func (p *panel) passwordPrompt(key string) {
	p.field(key, "Mot de passe actuel", "password", "", `minlength="10" maxlength="256" autocomplete="current-password" placeholder="`+p.label("10 caractères minimum")+`" required`)
}

func (p *panel) removeSelf(u user) {
	p.WriteString(`<form data-form="deleteAccount" class="stack"><p>` + p.label("La suppression du compte") + " <strong>" + html.EscapeString(u.Name) + "</strong> " + p.label("est définitive. Toutes vos sessions seront fermées.") + "</p>")
	p.paragraph("Vos adresses, favoris, lectures et alertes seront effacés. Les demandes en attente seront annulées. Les livres partagés resteront accessibles. Les demandes et signalements conservés ne porteront plus votre nom.")
	if u.Role == "manager" {
		p.paragraph("Les connexions seront retirées et les lecteurs importés perdront leur accès. Les fichiers distants resteront en place.")
	}
	p.field("current", "Mot de passe actuel", "password", "", `autocomplete="current-password" maxlength="256" required`)
	p.WriteString(`<label class="check"><input type="checkbox" name="confirm" required> ` + p.label("Je confirme la suppression définitive de mon compte.") + `</label><button class="btn" type="submit">`)
	p.glyph("Trash2", 18)
	p.WriteString(" " + p.label("Supprimer définitivement") + "</button>")
	p.button("profile", "Annuler", "", "")
}

func (p *panel) profileFields(name string, prefs profile) {
	p.WriteString(`<form data-form="profile"><div class="identityCard" id="identityPreview">`)
	p.avatar(first(prefs.Display, name), prefs.Color, prefs.Avatar)
	p.WriteString("<div><h3>" + html.EscapeString(first(prefs.Display, name)) + "</h3><small>")
	if prefs.Rename {
		p.WriteString(p.label("Identifiant de connexion") + " · <b>" + html.EscapeString(name) + "</b>")
	} else {
		p.WriteString(p.label("Aperçu de votre profil"))
	}
	p.WriteString("</small></div></div>")
	p.avatarPicker(prefs)
	p.field("displayName", "Nom affiché", "text", prefs.Display, `maxlength="48" autocomplete="nickname" placeholder="`+html.EscapeString(name)+`"`)
	p.note("Par défaut, modifier ce nom ne change pas votre identifiant de connexion.")
	if prefs.Rename {
		p.WriteString(`<div class="profileLogin"`)
		if prefs.Display == "" || prefs.Display == name {
			p.WriteString(" hidden")
		}
		p.WriteString(">")
		p.check("useDisplayForLogin", "Utiliser aussi ce nom pour me connecter", false)
		p.WriteString(`<div data-login-confirm hidden>`)
		p.note("Votre ancien identifiant sera remplacé et vos autres sessions seront fermées.")
		p.field("current", "Mot de passe actuel", "password", "", `required disabled maxlength="256" autocomplete="current-password"`)
		p.WriteString("</div></div>")
	}
}

var interfaceNames = []formOption{{"fr", "Français"}, {"en", "English"}, {"it", "Italiano"}, {"es", "Español"}, {"pt", "Português"}}

func interfaceName(server string) string {
	for _, entry := range interfaceNames {
		if server == entry.value {
			return entry.label
		}
	}
	return "Français"
}

func (p *panel) profileLanguages(selected *string, server string) {
	defaultName := interfaceName(server)
	p.WriteString(`<label class="field">` + p.label("Langue de l’interface") + `<select name="interfaceLanguage">`)
	// Language names should stay in their own language in every locale.
	for _, entry := range append([]formOption{{"", interfaceText(p.lang, "Suivre la langue du serveur") + " · " + defaultName}}, interfaceNames...) {
		p.WriteString(`<option value="` + entry.value + `"`)
		if selected != nil && *selected == entry.value {
			p.WriteString(" selected")
		}
		p.WriteString(">" + html.EscapeString(entry.label) + "</option>")
	}
	p.WriteString("</select></label>")
}

func (p *panel) profileDelivery(mail M) {
	p.WriteString(`<div class="profileDelivery"><h3>`)
	p.glyph("Mail", 18)
	p.WriteString(" " + p.label("Recevoir mes livres par mail") + "</h3>")
	p.addressFields(mail)
	p.WriteString(`<label class="check"><input type="checkbox" name="automatic"`)
	if yes(mail["automatic"]) {
		p.WriteString(" checked")
	}
	if str(mail, "address") == "" && str(mail, "device") == "" {
		p.WriteString(" disabled")
	}
	p.WriteString("> " + p.label("Précocher l’envoi par mail pour mes nouvelles demandes") + "</label>")
	if yes(mail["enabled"]) {
		p.note("Vous pourrez modifier ce choix à chaque demande. Laissez le champ vide pour retirer votre adresse.")
	} else {
		p.note("Vous pouvez enregistrer votre adresse dès maintenant. L’administrateur doit encore activer l’envoi par mail.")
	}
	p.WriteString("</div>")
}

func (p *panel) profileDiscovery(prefs profile, rules M, lang string) {
	p.WriteString(`<div class="fieldGrid">`)
	p.choose("theme", "Apparence", prefs.Theme, formOption{"device", "Suivre le système"}, formOption{"light", "Clair"}, formOption{"dark", "Sombre"})
	allowed := []formOption{{"all", "Tous les formats"}}
	selected := "all"
	for _, f := range []formOption{{"book", "Livre numérique"}, {"audio", "Livre audio"}, {"manga", "Manga"}, {"bd", "Bande dessinée"}} {
		if permission(rules, f.value) != "deny" {
			allowed = append(allowed, f)
			if prefs.Format == f.value {
				selected = f.value
			}
		}
	}
	p.choose("format", "Format à l’ouverture", selected, allowed...)
	p.WriteString("</div>")
	if len(allowed) > 1 {
		p.note("Choisissez le filtre utilisé à l’ouverture de la découverte et des recherches. Seuls les formats que vous pouvez demander sont proposés.")
	} else {
		p.note("Votre compte peut consulter le catalogue. Les demandes sont désactivées pour tous les formats.")
	}
	p.editionLanguage(lang)
	p.note("La langue s’applique aux recherches et à la découverte. Tous les livres de votre bibliothèque restent consultables.")
}

func (p *panel) editionLanguage(lang string) {
	options := []formOption{{"any", "Toutes les langues"}}
	for code := range strings.FieldsSeq("fr en es de it pt nl") {
		options = append(options, formOption{code, langNames[code]})
	}
	p.choose("language", "Langue des éditions", lang, options...)
}
