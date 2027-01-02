package core

import (
	"context"
	"html"
	"slices"
	"strings"
)

// An account belongs to a particular server, even when several servers use
// the same application. Only use known logo keys and public display names.
type accountSource struct {
	key, logo, name, detail string
}

type directorySource struct {
	accountSource
	count int
}

// Count the visible accounts by server, not by application. A locally
// managed account linked to OpenID Connect is reachable through both filters.
func (p *panel) directorySources(rows []M) []directorySource {
	index := make(map[string]int)
	var sources []directorySource
	add := func(src accountSource) {
		i, found := index[src.key]
		if !found {
			i = len(sources)
			index[src.key] = i
			sources = append(sources, directorySource{accountSource: src})
		}
		sources[i].count++
	}
	for _, row := range rows {
		add(p.accountSource(row))
		if row["oidcManaged"] != nil && !yes(row["oidcManaged"]) {
			add(p.accountSource(M{"oidcManaged": true}))
		}
	}
	slices.SortStableFunc(sources, func(a, b directorySource) int { return strings.Compare(a.name, b.name) })
	return sources
}

// Send each label and logo once. The authorised directory is already
// scoped and contains the corresponding server keys.
func addDirectorySources(root M, lang string) {
	rows := viewRows(root, "users")
	if len(rows) == 0 {
		return
	}
	p := panel{lang: lang}
	var origins []M
	for _, s := range p.directorySources(rows) {
		origins = append(origins, M{"key": s.key, "logo": s.logo, "name": s.name, "detail": s.detail, "count": s.count})
	}
	root["directoryOrigins"] = origins
}

func (p *panel) accountSource(row M) accountSource {
	id := str(row, "libraryProvider")
	if id == "" {
		if yes(row["oidcManaged"]) {
			return accountSource{"oidc", "oidc", "OpenID Connect", interfaceText(p.lang, "Connexion")}
		}
		return accountSource{"local", "local", "Lectivane", interfaceText(p.lang, "Compte local")}
	}
	logo := connector(id)
	app := str(definitionsByID[logo], "name")
	switch {
	case id == "plex" || strings.HasPrefix(id, "plex-") && instanceCode.MatchString(strings.TrimPrefix(id, "plex-")):
		logo, app = "plex", "Plex"
	case !slices.Contains(defs.Libraries, logo):
		logo, app = "", ""
	}
	name := first(str(row, "origin"), app, interfaceText(p.lang, "Origine"))
	detail := interfaceText(p.lang, "Compte importé")
	if app != "" && !strings.EqualFold(name, app) {
		detail += " · " + app
	}
	return accountSource{id, logo, name, detail}
}

func (p *panel) sourceBadge(src accountSource) {
	p.WriteString(`<span class="accountSource">`)
	if src.logo != "" {
		p.WriteString(`<span data-provider-logo="` + html.EscapeString(src.logo) + `"></span>`)
	} else {
		p.glyph("Users", 20)
	}
	p.WriteString(`<span><strong>` + html.EscapeString(src.name) + `</strong><small>` + html.EscapeString(src.detail) + `</small></span></span>`)
}

func (p *panel) accountProfile(row M, self, scoped bool) {
	id := text(number(row["id"]))
	role := "Lecteur"
	switch row["directoryRole"] {
	case "owner":
		role = "Propriétaire"
	case "manager":
		role = "Administrateur"
	}
	p.WriteString(`<dl class="acInfo"><dt>` + p.label("Rôle") + "</dt><dd>" + p.label(role) + "</dd><dt>" + p.label("Origine du compte") + "</dt><dd>")
	p.sourceBadge(p.accountSource(row))
	p.WriteString("</dd></dl>")
	if !self {
		p.check("enabled", "Compte actif", yes(row["enabled"]))
	}
	p.WriteString("<div data-shelf></div>")
	external := !localIdentity(row)
	private := yes(row["privateMail"])
	if external {
		p.note("Le mot de passe est géré par le fournisseur de connexion.")
	} else if private {
		p.note("Le titulaire gère son mot de passe.")
	}
	mail := !self && !scoped && !private
	if mail {
		p.WriteString(`<details class="acMail"><summary>` + p.label("Adresse d’envoi") + `</summary><form data-form="recipient" data-id="` + id + `">`)
		p.addressFields(row)
		p.check("automatic", "Précocher l’envoi par mail pour chaque nouvelle demande", yes(row["automatic"]))
		p.note("Le lecteur pourra envoyer ses titres terminés à cette adresse. Pour retirer ce destinataire, videz le champ et enregistrez.")
		p.WriteString("</form></details>")
	}
	change := str(row, "roleAction")
	if !self && (!mail || external) && change == "" {
		return
	}
	p.WriteString(`<div class="acSeparate"><div class="actions">`)
	attrs := `data-id="` + id + `"`
	if self {
		p.button("profile", "Mon profil", "UserRound", "")
	} else if mail && !external {
		p.button("editUser", "Mot de passe", "Lock", attrs)
	}
	switch change {
	case "promote":
		p.button("cm-promote", "Nommer administrateur", "ShieldCheck", attrs)
	case "demote":
		p.button("cm-demote", "Repasser en lecteur", "ShieldCheck", attrs)
	}
	p.WriteString("</div><small hidden>" + p.label("Enregistrez ou annulez vos modifications avant de continuer.") + "</small></div>")
}

func (p *panel) addressFields(mail M) {
	p.field("address", "Adresse e-mail personnelle", "email", str(mail, "address"), `autocomplete="email" maxlength="254" placeholder="lecteur@exemple.fr"`)
	p.WriteString(`<div class="deviceField">`)
	p.field("device", "Adresse de la liseuse (facultative)", "email", str(mail, "device"), `autocomplete="off" maxlength="254" placeholder="ma-liseuse@kindle.com"`)
	p.WriteString(`<details class="deviceHelp"><summary>`)
	p.glyph("CircleHelp", 14)
	p.WriteString(" " + p.label("Configurer ma Kindle") + "</summary><div>")
	p.note("Sur la liseuse, seul le livre est joint à un message simple. Les messages du compte restent sur l’adresse personnelle.")
	p.paragraph("Dans les préférences Amazon, ouvrez les paramètres des documents personnels et copiez l’adresse Envoyer vers Kindle.")
	sender := p.label("l’adresse d’expédition de Lectivane")
	if name := str(mail, "sender"); name != "" {
		sender = "<strong>" + html.EscapeString(name) + "</strong>"
	}
	p.WriteString("<p>" + p.label("Ajoutez") + " " + sender + " " + p.label("à la liste des expéditeurs autorisés.") + "</p>")
	p.WriteString("<small>" + p.label("EPUB, PDF ou TXT sans protection. Limite de 50 Mo, sous réserve de la limite du serveur de messagerie.") + ` <a target="_blank" rel="noopener noreferrer" href="https://www.amazon.fr/mycd">` + p.label("Préférences Amazon") + "</a></small></div></details></div>")
}

// Keep revisions from the same rows as the checkboxes, not the previous
// directory refresh. A concurrent transfer must not silently change a target.
func (a *App) accountLibraries(ctx context.Context, id int64, name, lang string, out M) error {
	rows, err := a.query(ctx, `SELECT id,label,provider,revision,approved,receive FROM community_servers
 WHERE manager=? AND retired=0 AND provider<>'plex' ORDER BY approved,label`, id)
	if err != nil {
		return err
	}
	p := panel{lang: lang}
	p.libraryControls(rows, name)
	out["libraries"], out["libraryRows"] = p.String(), rows
	return nil
}

func (p *panel) libraryControls(rows []M, name string) {
	if len(rows) == 0 {
		p.paragraph("Aucune bibliothèque connectée")
		return
	}
	line := func(key string) string {
		return html.EscapeString(strings.ReplaceAll(interfaceText(p.lang, key), "{nom}", name))
	}
	p.WriteString("<p>" + line("Choisissez les bibliothèques où {nom} pourra conserver une copie des livres de Lectivane.") + "</p>")
	help := false
	for _, s := range rows {
		provider, label := str(s, "provider"), str(s, "label")
		p.WriteString(`<div class="acLibrary"><div class="acPath"><div><span class="serviceLogo"><img src="/assets/mark.svg" alt="" width="24" height="24"></span><div><strong>Lectivane</strong><small>` + p.label("Catalogue partagé") + `</small></div></div><span class="acPathArrow" aria-hidden="true">`)
		p.glyph("ArrowRight", 20)
		p.WriteString(`</span><div><span data-provider-logo="` + html.EscapeString(provider) + `"></span><div><strong>` + html.EscapeString(label) + "</strong><small>" + line("Bibliothèque de {nom}") + "</small></div></div></div>")
		switch {
		case !yes(s["approved"]):
			p.note("En attente de validation")
		case !slices.Contains(defs.Targets, provider):
			p.note("Import indisponible")
		default:
			help = true
			text := strings.NewReplacer("{nom}", name, "{bibliotheque}", label).Replace(interfaceText(p.lang, "Autoriser {nom} à copier des livres de Lectivane dans {bibliotheque}"))
			p.check("receive-"+html.EscapeString(str(s, "id")), text, yes(s["receive"]))
			if yes(s["receive"]) {
				p.WriteString(`<small class="acRevoke">` + p.label("Si vous retirez cette autorisation, les réglages de copie seront effacés et les imports en attente annulés. Les livres déjà copiés resteront en place.") + "</small>")
			}
		}
		p.WriteString("</div>")
	}
	if help {
		p.WriteString(`<div class="acCopyHelp"><strong>` + p.label("Que se passe-t-il après votre accord ?") + "</strong>")
		p.paragraph("Cocher cette case ne lance aucun transfert.")
		p.WriteString("<p>" + line("Dans son espace, {nom} ouvre « Bibliothèques » puis « Configurer les imports » pour choisir les catégories de livres, les dossiers et le mode d’import.") + "</p>")
		p.paragraph("Par exemple, avec « Me demander » pour les BD, chaque nouvelle BD proposée apparaît dans « À importer ». L’administrateur peut l’importer ou l’ignorer. Avec « Automatique », Lectivane la copie directement.")
		p.WriteString("</div>")
	}
	p.WriteString(`<div class="acReverse">`)
	p.note("Pour ajouter des fichiers dans l’autre sens, depuis son ordinateur vers Lectivane, ce compte a besoin d’un droit de dépôt.")
	p.WriteString(`<button type="button" class="btn link" data-open="deposit">` + p.label("Dépôt dans Lectivane") + " ")
	p.glyph("ArrowRight", 16)
	p.WriteString("</button></div>")
}

const directoryUsers = `SELECT u.id,u.name,u.admin,u.enabled,i.managed AS oidcManaged,
 (SELECT avatar FROM profile_avatars WHERE user_id=u.id) AS avatar,
 l.provider AS libraryProvider,l.login_name AS libraryLogin,s.label AS origin,
 (EXISTS(SELECT 1 FROM community_servers s WHERE s.id=l.provider AND s.manager<>?) OR EXISTS(SELECT 1 FROM community_managers WHERE user_id=u.id)) AS privateMail,
 p.rules,coalesce(p.daily,0) AS daily,coalesce(r.address,'') AS address,
 coalesce(r.device,'') AS device,coalesce(r.automatic,0) AS automatic
 FROM users u LEFT JOIN oidc_identities i ON i.user_id=u.id
 LEFT JOIN library_accounts l ON l.user_id=u.id LEFT JOIN community_servers s ON s.id=l.provider AND s.retired=0
 LEFT JOIN policies p ON p.user_id=u.id
 LEFT JOIN recipients r ON r.user_id=u.id WHERE u.id>0`

func hidePrivateMail(v M) {
	for _, k := range []string{"name", "libraryLogin", "address", "device"} {
		if value := str(v, k); strings.Contains(value, "@") {
			v[k] = maskedAddress(value)
		}
	}
}

func (a *App) editableUser(ctx context.Context, u user, id int64, owner bool) (M, error) {
	if !owner {
		rows, err := a.query(ctx, `SELECT reader.*,p.rules,coalesce(p.daily,0) AS daily FROM (SELECT u.id,u.enabled,l.provider AS libraryProvider,s.label AS origin`+scopedReaders+` AND u.id=?) reader LEFT JOIN policies p ON p.user_id=reader.id`, u.ID, id)
		if err != nil {
			return nil, err
		}
		if len(rows) != 1 {
			return nil, forbidden
		}
		rows[0]["requestOnly"] = true
		return rows[0], nil
	}
	r, err := a.one(ctx, `SELECT entry.*, c.user_id AS manager,c.private_downloads AS delegated FROM (`+directoryUsers+` AND u.id=?) entry LEFT JOIN community_managers c ON c.user_id=entry.id`, u.ID, id)
	if err != nil {
		return nil, err
	}
	if u.ID == a.ownerID.Load() && yes(r["privateMail"]) {
		hidePrivateMail(r)
	}
	assignAccountActions(u, r, u.ID == a.ownerID.Load() && u.Role == "owner", r["manager"] != nil, yes(r["delegated"]))
	return r, nil
}
