package core

import (
	"context"
	"encoding/json"
	"html"
	"slices"
	"strings"
)

const managerHelp = "Chaque administrateur gère ses serveurs, ses lecteurs importés et les lecteurs locaux qu’il accepte."

func (p *panel) managerPermissions(quota int64, direct, disabled bool, used int64) {
	extra := ""
	if disabled {
		extra = " disabled"
	}
	p.field("quota", "Nombre maximal de serveurs", "number", text(quota), `min="0" max="50" required`+extra)
	if used >= 0 {
		p.WriteString("<small>" + p.label("Connexions utilisées") + " · " + text(used) + "</small>")
	}
	if direct {
		extra += " checked"
	}
	p.WriteString(`<div class="cmPermission"><label class="check"><input type="checkbox" name="directLibraryAdd"` + extra + "> " + p.label("Ajouter des bibliothèques sans ma validation") + "</label>")
	p.note("Par défaut, vous validez chaque nouveau serveur. Ce choix ne modifie ni les demandes en attente ni les droits d’import.")
	p.WriteString("</div>")
}

func (a *App) newAccountForm(ctx context.Context, u user) (M, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	community := a.ownerID.Load() > 0
	p.WriteString(`<form data-form="users"><div class="fieldGrid">`)
	p.field("name", "Identifiant", "text", "", `autocomplete="username" minlength="2" maxlength="50" required autofocus`)
	p.field("password", "Mot de passe", "password", "", `minlength="10" maxlength="256" autocomplete="new-password" placeholder="`+p.label("10 caractères minimum")+`" required`)
	p.WriteString(`</div><div class="approvalFields"><fieldset class="accountRole"><legend>` + p.label("Rôle du compte") + `</legend><div><label><input type="radio" name="accountRole" value="reader" checked><span>`)
	p.glyph("UserRound", 16)
	p.WriteString(" " + p.label("Lecteur") + `</span></label><label><input type="radio" name="accountRole" value="manager"><span>`)
	p.glyph("ShieldCheck", 16)
	p.WriteString(" " + p.label("Administrateur") + "</span></label></div>")
	help := "Un administrateur peut gérer tous les comptes et les réglages de cette instance."
	if community {
		help = managerHelp
	}
	p.WriteString("<small data-reader-help>" + p.label("Le lecteur consulte le catalogue et fait des demandes selon les autorisations ci-dessous.") + "</small><small data-manager-help hidden>" + p.label(help) + "</small></fieldset></div>")
	if community {
		p.WriteString("<div data-manager-quota hidden>")
		p.managerPermissions(3, false, true, -1)
		p.WriteString("</div>")
	}
	p.approvals(nil, community, true)
	p.button("", "Créer le compte", "Check", "")
	p.WriteString("</form>")
	return M{"html": p.String()}, nil
}

// Add owner-only panels on demand. A scoped reader may have the very same
// account ID as a user in the owner's directory but never gets these settings.
func (a *App) accountOwnerFields(ctx context.Context, u user, id int64, name, lang string, out M) error {
	if !a.depositOwner(u) || u.ID == id {
		return nil
	}
	person, err := a.one(ctx, `SELECT u.enabled, g.extensions, c.quota, c.local_issues AS localIssues, c.direct_library_add AS direct,
 (SELECT count(*) FROM community_servers s WHERE s.manager=u.id AND retired=0) AS used
 FROM users u LEFT JOIN deposit_grants g ON g.user_id=u.id LEFT JOIN community_managers c ON c.user_id=u.id WHERE u.id=?`, id)
	if err != nil {
		return err
	}
	var grants []string
	if raw := str(person, "extensions"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &grants); err != nil {
			return err
		}
	}
	d := panel{lang: lang}
	d.grantFields(id, grants)
	out["deposit"] = d.String()
	// Initial format compatibility is shared with the upload path.
	// The preview can then apply unsaved policy changes without a round trip.
	kinds := make(map[string][]string, len(depositExtensions))
	for _, ext := range depositExtensions {
		kinds[ext] = depositKinds(ext, nil)
	}
	out["depositKinds"] = kinds
	if person["quota"] == nil {
		return nil
	}
	p := panel{lang: lang}
	if !yes(person["enabled"]) {
		p.paragraph("Réactivez ce compte pour modifier ses droits d’administration.")
		p.WriteString(`<button type="button" class="btn link" data-open="profile">` + p.label("Compte et rôle"))
		p.glyph("ArrowRight", 16)
		p.WriteString("</button>")
	} else {
		p.WriteString(`<form data-form="account-admin">`)
		p.managerPermissions(number(person["quota"]), yes(person["direct"]), false, number(person["used"]))
		p.check("localIssues", "Gérer aussi les signalements des comptes locaux", yes(person["localIssues"]))
		p.WriteString("</form>")
	}
	out["administration"] = p.String()
	return a.accountLibraries(ctx, id, name, lang, out)
}

func (p *panel) grantFields(id int64, grants []string) {
	p.WriteString(`<form data-form="deposit-grant" data-id="` + text(id) + `">`)
	p.note("Cochez les formats que ce compte peut ajouter à Lectivane. Laissez tout décoché pour retirer ce droit. Les catégories bloquées restent interdites.")
	for i, title := range []string{"Livres, BD et mangas", "Livres audio"} {
		p.WriteString(`<fieldset class="depositGrants"><legend>` + p.label(title) + "</legend>")
		for _, ext := range depositExtensions {
			if among(ext, "mp3", "m4a", "m4b", "flac", "ogg", "opus", "wav") != (i == 1) {
				continue
			}
			p.WriteString(`<label class="check"><input type="checkbox" name="extension" value="` + ext + `"`)
			if slices.Contains(grants, ext) {
				p.WriteString(" checked")
			}
			p.WriteString("> " + strings.ToUpper(ext) + "</label>")
		}
		p.WriteString("</fieldset>")
	}
	if len(grants) > 0 {
		p.note("Les dépôts en attente pour les formats retirés seront supprimés. Les livres publiés restent disponibles.")
	}
	p.WriteString("</form>")
}

func (a *App) roleForm(ctx context.Context, u user, op, id string) (M, error) {
	if !a.depositOwner(u) || u.Role != "owner" || id == text(u.ID) {
		return nil, forbidden
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	switch op {
	case "promote":
		rows, err := a.query(ctx, `SELECT id,name FROM users u WHERE `+localReader+` AND u.enabled=1 AND (u.id=? OR ?) ORDER BY u.id`, number(id), id == "all")
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return nil, forbidden
		}
		title := interfaceText(p.lang, "Nommer un administrateur")
		if id == "all" {
			p.spaceStart("promote", "", 0)
			p.managers("user", "Compte local", rows, 0, false)
		} else {
			p.spaceStart("promote", text(number(rows[0]["id"])), 0)
			title += " · " + str(rows[0], "name")
		}
		p.paragraph(managerHelp)
		p.managerPermissions(3, false, false, -1)
		p.note("Le compte est conservé. Ses sessions seront fermées et une nouvelle connexion sera nécessaire.")
		p.WriteString(`<div class="actions">`)
		p.button("close", "Annuler", "", "")
		p.button("", "Confirmer la nomination", "Check", "")
		p.WriteString("</div></form>")
		return M{"title": title, "html": p.String()}, nil
	case "demote":
		rows, err := a.query(ctx, `SELECT u.name,s.label,(SELECT count(*) FROM library_accounts l WHERE l.provider=s.id) AS readers
 FROM community_managers c JOIN users u ON u.id=c.user_id
 LEFT JOIN community_servers s ON s.manager=u.id AND s.retired=0 WHERE c.user_id=? ORDER BY s.label`, id)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return nil, forbidden
		}
		var labels []string
		var readers int64
		for _, s := range rows {
			if s["label"] != nil {
				labels = append(labels, str(s, "label"))
				readers += number(s["readers"])
			}
		}
		p.WriteString(`<form class="cmForm cmRoleChange" data-form="cm-demote" data-id="` + html.EscapeString(id) + `"><div class="cmRoleUser"><div><strong>` + html.EscapeString(str(rows[0], "name")) + "</strong><div>" + p.label("Administrateur") + " ")
		p.glyph("ArrowRight", 16)
		p.WriteString(" <b>" + p.label("Lecteur") + "</b></div></div></div>")
		p.paragraph("Ce compte conservera ses droits de lecture et devra se reconnecter.")
		p.roleImpact(labels, readers)
		p.WriteString(`<div class="cmRoleNotice">`)
		p.glyph("CircleAlert", 18)
		p.WriteString("<span>" + p.label("Les demandes de téléchargement encore confiées à ce compte seront annulées.") + "</span></div>")
		if len(labels) > 0 {
			p.WriteString(`<label class="check"><input type="checkbox" name="confirmRemoval" required aria-describedby="cmRoleEffects"> ` + p.label("Je confirme le retrait des accès indiqués") + "</label>")
		}
		p.WriteString(`<div class="actions">`)
		p.button("close", "Annuler", "", "")
		p.button("", "Repasser en lecteur", "UserRound", "")
		p.WriteString("</div></form>")
		return M{"title": interfaceText(p.lang, "Repasser en lecteur"), "html": p.String()}, nil
	default:
		return nil, missing
	}
}

func (p *panel) roleImpact(labels []string, readers int64) {
	if len(labels) == 0 {
		return
	}
	row := func(icon string, n int64, singular, plural, list, hint string) {
		if n == 1 {
			plural = singular
		}
		p.WriteString("<div>")
		p.glyph(icon, 19)
		p.WriteString("<div><strong>" + text(n) + " " + p.label(plural) + "</strong>")
		if list != "" {
			p.WriteString("<span>" + html.EscapeString(list) + "</span>")
		}
		p.note(hint)
		p.WriteString("</div></div>")
	}
	p.WriteString(`<div class="cmRoleImpact" id="cmRoleEffects">`)
	row("Library", int64(len(labels)), "bibliothèque déconnectée", "bibliothèques déconnectées", strings.Join(labels, " · "), "Les fichiers restent sur les serveurs d’origine.")
	if readers > 0 {
		row("Users", readers, "lecteur importé", "lecteurs importés", "", "Les comptes importés depuis ces bibliothèques perdront leur accès à Lectivane.")
	}
	p.WriteString(`<input type="hidden" name="servers" value="` + text(len(labels)) + `"><input type="hidden" name="readers" value="` + text(readers) + `"></div>`)
}
