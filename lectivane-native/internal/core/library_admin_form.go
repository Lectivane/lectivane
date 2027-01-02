package core

import (
	"context"
	"html"
	"slices"
	"strconv"
	"strings"
)

func (a *App) libraryAdminForm(ctx context.Context, u user, op, id string, p *panel) (M, error) {
	owner := u.ID == a.ownerID.Load()
	switch op {
	case "new":
		return a.registerForm(ctx, u, p)
	case "local":
		if !owner {
			return nil, forbidden
		}
		p.spaceStart("local", "", 0)
		p.check("shareFiles", "Partager les fichiers conservés dans Lectivane", yes(a.config("communityLocal")["shareFiles"]))
		p.paragraph("Les lecteurs pourront récupérer les fichiers déjà présents et les prochains téléchargements, dans la limite des formats autorisés pour leur compte. Les fichiers des serveurs connectés gardent leurs propres règles.")
		p.note("Désactiver ce partage suspend aussi les téléchargements des autres serveurs Lectivane. Leurs clés restent valides pour consulter les fiches.")
		return p.spaceEnd(interfaceText(p.lang, "Accès de mes lecteurs"), "Enregistrer"), nil
	case "reception":
		return a.receptionForm(ctx, u, id, p)
	}
	if !namedServer(id) || !slices.Contains(defs.Libraries, connector(id)) {
		return nil, forbidden
	}
	s, err := a.one(ctx, `SELECT s.*,dest.config AS destination,json_extract(c.config,'$.allowLogin') AS allowLogin,json_extract(c.config,'$.onlyImported') AS onlyImported
 FROM community_servers s LEFT JOIN services c ON c.id=s.id LEFT JOIN services dest ON s.manager=? AND dest.id=('send' || s.id) WHERE s.id=? AND s.retired=0 AND (s.manager=? OR ?)`, u.ID, id, u.ID, owner)
	if err != nil {
		return nil, forbidden
	}
	if op == "access" {
		return p.accessForm(s, owner, u.ID), nil
	}
	if !yes(s["approved"]) || !yes(s["receive"]) || number(s["manager"]) != u.ID || !slices.Contains(defs.Targets, connector(id)) {
		return nil, forbidden
	}
	cfg := decode(s["destination"])
	mode, _, err := a.receptionChoice(ctx, id, u.ID)
	if err != nil {
		return nil, err
	}
	if !yes(cfg["enabled"]) {
		mode = "inherit"
	}
	return p.receiveForm(s, cfg, mode), nil
}

func (a *App) registerForm(ctx context.Context, u user, p *panel) (M, error) {
	owner := u.ID == a.ownerID.Load()
	direct := owner
	if !owner {
		var remaining int
		if err := a.db.QueryRowContext(ctx, `SELECT direct_library_add,quota-(SELECT count(*) FROM community_servers WHERE manager=?1 AND retired=0) FROM community_managers WHERE user_id=?1`, u.ID).Scan(&direct, &remaining); err != nil {
			return nil, forbidden
		}
		if remaining <= 0 {
			return nil, conflict("Limite de connexions atteinte. Le propriétaire peut l’augmenter.")
		}
	}
	p.spaceStart("server", "", 0)
	p.WriteString(`<fieldset class="cmApps"><legend>` + p.label("Application") + "</legend><div>")
	apps := slices.Clone(defs.Libraries)
	slices.SortFunc(apps, func(a, b string) int {
		return strings.Compare(strings.ToLower(str(definitionsByID[a], "name")), strings.ToLower(str(definitionsByID[b], "name")))
	})
	for _, provider := range apps {
		name := html.EscapeString(str(definitionsByID[provider], "name"))
		p.WriteString(`<label><input type="radio" name="provider" value="` + provider + `" data-name="` + name + `" data-imports="` + strconv.FormatBool(slices.Contains(defs.Targets, provider)) + `" required`)
		if provider == "grimmory" {
			p.WriteString(" checked")
		}
		p.WriteString(`><span data-provider-logo="` + provider + `"></span><span>` + name + "</span>")
		p.glyph("Check", 15)
		p.WriteString("</label>")
	}
	p.WriteString(`</div></fieldset><div data-connection-advice aria-live="polite"></div><div class="cmPair">`)
	p.field("label", "Nom affiché", "text", "", `required minlength="2" maxlength="64" placeholder="Grimmory · `+p.label("Maison")+`"`)
	p.field("url", "Adresse du serveur", "url", "", `required maxlength="500" placeholder="https://livres.exemple.fr"`)
	p.WriteString("</div>")
	switch {
	case owner:
		rows, err := a.query(ctx, `SELECT id,name FROM users WHERE enabled=1 AND (id=? OR id IN (SELECT user_id FROM community_managers)) ORDER BY id`, u.ID)
		if err != nil {
			return nil, err
		}
		p.WriteString(`<label class="field">` + p.label("Responsable") + `<select name="manager">`)
		for _, row := range rows {
			p.WriteString(`<option value="` + str(row, "id") + `"`)
			if number(row["id"]) == u.ID {
				p.WriteString(" selected")
			}
			p.WriteString(">" + html.EscapeString(str(row, "name")) + "</option>")
		}
		p.WriteString("</select></label>")
		p.check("receive", copyGrant, false)
	case direct:
		p.note("Vous pourrez configurer le partage dès l’ajout. Les copies vers ce serveur nécessitent l’accord du propriétaire.")
	default:
		p.note("Le propriétaire doit accepter cette adresse avant que vous puissiez connecter la bibliothèque.")
	}
	if direct {
		return p.spaceEnd(interfaceText(p.lang, "Ajouter un serveur"), "Ajouter le serveur"), nil
	}
	return p.spaceEnd(interfaceText(p.lang, "Proposer un serveur"), "Envoyer la proposition"), nil
}

const copyGrant = "Autoriser les copies de Lectivane vers cette bibliothèque"

func (p *panel) accessForm(s M, owner bool, uid int64) M {
	id, label := str(s, "id"), str(s, "label")
	rev, manager := number(s["revision"]), number(s["manager"])
	p.WriteString(`<p class="cmAddress">` + html.EscapeString(str(s, "url")) + "</p>")
	if owner {
		if manager != uid && yes(s["allowLogin"]) {
			p.spaceStart("admission", id, rev)
			mode := "all"
			if yes(s["onlyImported"]) {
				mode = "invite"
			}
			p.choose("access", "Qui peut se connecter ?", mode, formOption{"invite", "Sur invitation"}, formOption{"all", "Tous les comptes du serveur"})
			p.save()
			p.WriteString("</form>")
		}
		p.spaceStart("access", id, rev)
		p.WriteString(`<input type="hidden" name="manager" value="` + text(manager) + `">`)
		if slices.Contains(defs.Targets, str(s, "provider")) {
			p.check("receive", copyGrant, yes(s["receive"]))
		}
		p.note("Vérifiez que le serveur est de confiance. Modifier l’accès annule les imports en attente.")
		submit := "Autoriser ce serveur"
		if yes(s["approved"]) {
			submit = "Enregistrer les accès"
		}
		p.button("", submit, "Check", "")
		p.WriteString("</form>")
	}
	p.WriteString("<details><summary>" + p.label("Retirer cette connexion") + "</summary>")
	p.spaceStart("retire", id, rev)
	p.paragraph("Les titres partagés seront retirés du catalogue et les lecteurs de ce serveur seront déconnectés. Les fichiers d’origine seront conservés.")
	p.WriteString(`<label class="check"><input name="confirm" type="checkbox" required> ` + p.label("Je confirme le retrait") + "</label>")
	p.button("", "Retirer le serveur", "Check", "")
	p.WriteString("</form></details>")
	return M{"title": label, "html": p.String()}
}
