package core

import (
	"context"
	"html"
	"slices"
	"strings"
)

// Read just the requested configuration. Form defaults and credential
// placeholders use the same sources as snapshot, even after an admin edit.
func (a *App) adminSetup(ctx context.Context, u user, kind string) (M, error) {
	if !among(kind, "oidc", "smtp", "webhook", "mailTemplate", "scheduler") {
		return a.serviceSetup(ctx, u, kind)
	}
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	rows, err := a.query(ctx, "SELECT config,problem,synced FROM services WHERE id=?", kind)
	if err != nil {
		return nil, err
	}
	var c, meta M
	if len(rows) > 0 {
		meta = rows[0]
		c = decode(meta["config"])
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	switch kind {
	case "scheduler":
		p.queueSettings(a.cfg.Defaults.scheduler(c))
	case "mailTemplate":
		p.mailEditor(combine(defaultMailText, c))
		return M{"html": p.String(), "defaults": defaultMailText}, nil
	case "oidc":
		p.oidc(redact(combine(defs.OIDC, c), "secret"))
	case "smtp":
		p.smtp(redact(a.cfg.Defaults.mailForm(c), "password"), str(a.recipient(u.ID), "address"))
	case "webhook":
		hook := redact(combine(defs.Webhook, c), "token", "url")
		p.webhook(hook, str(meta, "problem"), number(meta["synced"]))
	}
	return M{"html": p.String()}, nil
}

func (p *panel) queueSettings(c M) {
	p.WriteString(`<form data-form="scheduler">`)
	p.check("paused", "Suspendre les nouveaux transferts", yes(c["paused"]))
	p.note("Les transferts en cours, les imports et le suivi des clients externes continuent.")
	p.field("parallel", "Transferts Web, IRC et Webshare simultanés", "number", str(c, "parallel"), `required min="1" max="8"`)
	p.save()
	p.WriteString("</form>")
}

func (p *panel) oidc(c M) {
	p.WriteString(`<form data-form="oidc">`)
	p.check("enabled", "Activer OpenID Connect", yes(c["enabled"]))
	p.field("label", "Texte du bouton de connexion", "text", str(c, "label"), `maxlength="48"`)
	base := str(c, "base")
	p.field("base", "Adresse publique de Lectivane", "url", base, "")
	p.WriteString(`<div class="callback"><small>` + p.label("URL de redirection à enregistrer chez le fournisseur") + `</small><code id="callbackUrl">` + html.EscapeString(strings.TrimRight(base, "/")) + "/api/oidc/callback</code></div>")
	p.field("issuer", "Émetteur (issuer)", "url", str(c, "issuer"), `placeholder="https://identite.exemple.fr/realms/lecteurs"`)
	p.WriteString(`<div class="fieldGrid">`)
	p.field("clientId", "Identifiant du client", "text", str(c, "clientId"), "")
	p.choose("method", "Authentification du client", str(c, "method"),
		formOption{"basic", "client_secret_basic"}, formOption{"post", "client_secret_post"}, formOption{"none", "Client public (PKCE)"})
	p.WriteString(`</div><div id="oidcSecret"`)
	if c["method"] == "none" {
		p.WriteString(" hidden")
	}
	p.WriteString(">")
	p.secret("secret", "Secret du client", yes(c["secret"]))
	p.WriteString("</div>")
	p.check("autoCreate", "Créer un compte à la première connexion", yes(c["autoCreate"]))
	p.WriteString("<details")
	if str(c, "requiredGroup") != "" || str(c, "adminGroup") != "" {
		p.WriteString(" open")
	}
	p.WriteString("><summary>" + p.label("Groupes et portées") + "</summary>")
	p.field("scopes", "Portées demandées", "text", str(c, "scopes"), "")
	p.WriteString(`<div class="fieldGrid">`)
	p.field("requiredGroup", "Groupe requis (facultatif)", "text", str(c, "requiredGroup"), "")
	p.field("adminGroup", "Groupe administrateur (facultatif)", "text", str(c, "adminGroup"), "")
	p.WriteString("</div><p>" + p.label("Le fournisseur doit inclure « groups » dans le jeton d’identité. Les comptes créés sont lecteurs par défaut. Les comptes associés manuellement gardent leurs droits locaux.") + "</p></details>")
	p.note("La connexion locale reste disponible. L’enregistrement ferme les sessions OIDC actives. Le test vérifie la découverte du fournisseur.")
	p.connectionTest("Tester la connexion")
	p.WriteString("</form>")
}

func (p *panel) smtp(c M, address string) {
	p.WriteString(`<form data-form="smtp">`)
	p.check("enabled", "Autoriser l’envoi de livres par mail", yes(c["enabled"]))
	p.WriteString(`<div class="fieldGrid">`)
	p.field("host", "Serveur SMTP", "text", str(c, "host"), `placeholder="smtp.exemple.fr" autocomplete="off" aria-describedby="smtpHint"`)
	p.field("port", "Port", "number", str(c, "port"), `min="1" max="65535"`)
	p.WriteString(`</div><small id="smtpHint">` + p.label("Indiquez le nom d’hôte fourni par votre hébergeur, par exemple smtp.exemple.fr.") + "</small>")
	p.choose("security", "Transport", str(c, "security"), formOption{"starttls", "STARTTLS obligatoire (587)"}, formOption{"tls", "TLS dès la connexion (465)"}, formOption{"relay", "Relais privé sans TLS ni identifiants"})
	p.WriteString(`<div id="smtpLogin"`)
	if c["security"] == "relay" {
		p.WriteString(" hidden")
	}
	p.WriteString(`><div class="fieldGrid">`)
	p.field("username", "Identifiant", "text", str(c, "username"), `autocomplete="off"`)
	p.secret("password", "Mot de passe SMTP", yes(c["password"]))
	p.WriteString(`</div><details class="smtpOptions"><summary>` + p.label("Authentification avancée") + "</summary>")
	p.choose("authMethod", "Méthode SMTP", first(str(c, "authMethod"), "auto"), formOption{"auto", "Automatique"}, formOption{"PLAIN", "PLAIN"}, formOption{"LOGIN", "LOGIN"})
	p.note("Gardez le choix automatique, sauf si votre fournisseur recommande une méthode précise. Avec la double authentification, un mot de passe d’application peut être nécessaire.")
	p.WriteString(`</details></div><div class="senderBox"><div class="fieldGrid">`)
	p.field("fromName", "Nom de l’expéditeur (facultatif)", "text", str(c, "fromName"), `placeholder="Exemple TEST" maxlength="80" autocomplete="off"`)
	p.field("from", "Adresse d’expédition", "email", str(c, "from"), `placeholder="exemple@test.fr" maxlength="254" autocomplete="off"`)
	p.WriteString(`</div><small>` + p.label("Expéditeur affiché") + ` <strong id="senderPreview"></strong></small></div><div class="actions">`)
	formats := stringsOf(c["formats"])
	p.check("book", "Livre", slices.Contains(formats, "book"))
	p.check("audio", "Livre audio", slices.Contains(formats, "audio"))
	p.WriteString("</div>")
	p.field("maxMB", "Taille maximale de la pièce jointe en Mio", "number", str(c, "maxMB"), `min="1" max="100"`)
	p.note("Prévoyez environ un tiers de marge pour l’encodage de la pièce jointe.")
	p.field("linkBase", "Adresse HTTPS de Lectivane pour les gros fichiers (facultatif)", "url", str(c, "linkBase"), `placeholder="https://lecture.exemple.fr" maxlength="500" aria-describedby="mailLinkHelp"`)
	p.WriteString(`<small id="mailLinkHelp">` + p.label("Au-delà de la limite, le lecteur reçoit un lien valable 48 h sur son adresse personnelle. Seul son compte peut l’ouvrir. Utilisez l’adresse accessible à vos lecteurs. Laissez vide pour désactiver les liens. Les liseuses reçoivent uniquement des pièces jointes.") + `</small><div class="sampleMail">`)
	if address == "" {
		p.button("sampleMail", "M’envoyer un mail de test", "Mail", "disabled")
		p.note("Ajoutez une adresse d’envoi dans votre profil pour recevoir le mail de test.")
	} else {
		p.button("sampleMail", "M’envoyer un mail de test", "Mail", "")
		p.WriteString("<small>" + p.label("Un message sans pièce jointe sera envoyé à") + " <strong>" + html.EscapeString(address) + "</strong> " + p.label("avec les réglages ci-dessus, sans les enregistrer.") + "</small>")
	}
	p.WriteString("</div>")
	p.connectionTest("Tester sans envoyer")
	p.WriteString("</form>")
}

func (p *panel) webhook(c M, problem string, synced int64) {
	p.WriteString("<p>" + p.label("Le webhook reçoit un message JSON avec le titre, l’auteur, le nom du lecteur et le statut choisi.") + "</p>")
	if problem != "" {
		p.WriteString(`<p class="danger">` + html.EscapeString(problem) + "</p>")
	} else if synced > 0 {
		p.WriteString("<p>" + p.label("Dernier envoi le") + ` <time data-synced="` + text(synced) + `"></time></p>`)
	}
	p.WriteString(`<form data-form="webhook">`)
	p.check("enabled", "Activer les notifications", yes(c["enabled"]))
	hint := "https://…"
	if yes(c["url"]) {
		hint = p.label("Vide pour conserver")
	}
	p.field("url", "URL du webhook", "url", "", `placeholder="`+hint+`"`)
	p.secret("token", "Jeton Bearer (facultatif)", yes(c["token"]))
	if yes(c["token"]) {
		p.check("clearToken", "Retirer le jeton", false)
	}
	p.WriteString(`<div class="fieldGrid">`)
	events := stringsOf(c["events"])
	for _, e := range []formOption{{"pending", "Demande reçue"}, {"rejected", "Refus"}, {"waiting", "Approbation"}, {"queued", "Mise en file"}, {"cancelled", "Annulation"}, {"done", "Téléchargement terminé"}, {"failed", "Échec du transfert"}, {"imported", "Import traité"}, {"import_failed", "Échec de l’import"}, {"mailed", "Mail envoyé"}, {"mail_failed", "Échec du mail"}} {
		p.check(e.value, e.label, slices.Contains(events, e.value))
	}
	p.WriteString("</div>")
	p.save()
	p.WriteString("</form>")
}
