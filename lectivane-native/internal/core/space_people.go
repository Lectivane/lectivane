package core

import (
	"context"
	"html"
	"strings"
)

// Account names come from users and must never be treated as translation keys.
func (p *panel) managers(key, label string, rows []M, current int64, optional bool) {
	p.WriteString(`<label class="field">` + p.label(label) + `<select name="` + key + `" required>`)
	if optional {
		p.WriteString(`<option value="0">` + p.label("Sans responsable") + "</option>")
	}
	for _, row := range rows {
		id := number(row["id"])
		p.WriteString(`<option value="` + text(id) + `"`)
		if id == current {
			p.WriteString(" selected")
		}
		p.WriteString(">" + html.EscapeString(str(row, "name")) + "</option>")
	}
	p.WriteString("</select></label>")
}

func (a *App) sponsorForm(ctx context.Context, u user, op, id string, p *panel) (M, error) {
	owner := u.ID == a.ownerID.Load()
	if owner != (op == "assign") || number(id) <= 0 || text(number(id)) != id {
		return nil, forbidden
	}
	row, err := a.one(ctx, `SELECT u.name,s.manager,s.accepted FROM users u LEFT JOIN sponsorship s ON s.user_id=u.id WHERE u.id=? AND `+localReader+` AND (? OR s.manager=?)`, id, owner, u.ID)
	if err != nil {
		return nil, err
	}
	p.spaceStart(op, id, 0)
	title := str(row, "name")
	if owner {
		rows, err := a.query(ctx, `SELECT id,name FROM users WHERE enabled=1 AND (id=? OR id IN(SELECT user_id FROM community_managers)) ORDER BY id`, a.ownerID.Load())
		if err != nil {
			return nil, err
		}
		p.managers("manager", "Responsable", rows, number(row["manager"]), true)
		p.paragraph("Le responsable peut accepter ou refuser. En attendant, les demandes vont au propriétaire.")
		return p.spaceEnd(title, "Enregistrer"), nil
	}
	if op == "accept-reader" && yes(row["accepted"]) {
		return nil, forbidden
	}
	p.paragraph("Ce choix concerne les demandes de ce lecteur.")
	return p.spaceEnd(title, "Confirmer"), nil
}

const successorsQuery = "SELECT id,name FROM users WHERE enabled=1 AND id<>? AND (id=? OR id IN(SELECT user_id FROM community_managers)) ORDER BY name"

func (a *App) transferForm(ctx context.Context, u user, op, id string, p *panel) (M, error) {
	s, err := a.one(ctx, `SELECT s.label,s.revision,s.manager,h.recipient
 FROM community_servers s LEFT JOIN manager_handoffs h ON h.server=s.id AND h.revision=s.revision
 WHERE s.id=? AND s.approved AND NOT s.retired AND s.provider<>'plex'`, id)
	if err != nil {
		return nil, err
	}
	from, to := number(s["manager"]), number(s["recipient"])
	p.spaceStart(op, id, number(s["revision"]))
	if op == "handoff" {
		if u.ID != from {
			return nil, forbidden
		}
		rows, err := a.query(ctx, successorsQuery, u.ID, a.ownerID.Load())
		if err != nil {
			return nil, err
		}
		p.managers("recipient", "Nouveau responsable", rows, 0, false)
		p.paragraph("Le destinataire doit accepter. Il devra reconfigurer les accès et les imports.")
		return p.spaceEnd(str(s, "label"), "Proposer le transfert"), nil
	}
	if to == 0 || u.ID != to && (op != "undo-transfer" || u.ID != from) {
		return nil, forbidden
	}
	p.paragraph("Le transfert conserve les lecteurs et retire les identifiants du serveur.")
	return p.spaceEnd(str(s, "label"), "Confirmer"), nil
}

// Linking is optional and separate from credentials used to read the catalogue.
// A service account, its secrets and linked logins of other managers never enter the view.
func (a *App) personalForm(ctx context.Context, u user, id string, p *panel) (M, error) {
	if !namedServer(id) {
		return nil, forbidden
	}
	rows, err := a.query(ctx, `SELECT s.label,s.provider,s.receive,l.login,d.config
 FROM community_servers s LEFT JOIN manager_links l ON l.server=s.id AND l.manager=s.manager
 LEFT JOIN services d ON d.id=s.id WHERE s.id=? AND s.manager=? AND s.retired=0 AND s.approved=1`, id, u.ID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, forbidden
	}
	s := rows[0]
	name := str(s, "label")
	app := first(str(definitionsByID[str(s, "provider")], "name"), name)
	key := func(label, value string) string {
		return strings.ReplaceAll(interfaceText(p.lang, label), "{nom}", value)
	}
	purpose := "<p>" + html.EscapeString(key("Une fois lié, votre compte personnel sur {nom} est exclu des imports de lecteurs. Il ne peut pas créer un deuxième profil à la connexion.", name)) + "</p>"
	if login := str(s, "login"); login != "" {
		p.spaceStart("unlink", id, 0)
		p.WriteString("<strong>" + html.EscapeString(u.Name) + " · Lectivane</strong><strong>" + html.EscapeString(login+" · "+name) + "</strong>" + purpose)
		p.paragraph("Après dissociation, ce compte pourra de nouveau être importé comme lecteur.")
		return p.spaceEnd(interfaceText(p.lang, "Compte personnel lié"), "Dissocier"), nil
	}
	config := decode(s["config"])
	if !libraryProvider(id, config) {
		return nil, forbidden
	}
	p.spaceStart("personal", id, 0)
	p.WriteString(`<div class="cmLinkPurpose">` + purpose)
	p.note("Cette étape est facultative. Vous pouvez la passer pour importer des livres.")
	if yes(s["receive"]) {
		p.button("cm-receive", "Configurer les imports", "ArrowDownToLine", `data-id="`+html.EscapeString(id)+`"`)
	}
	p.WriteString("</div><fieldset><legend>Lectivane · " + html.EscapeString(u.Name) + "</legend>")
	p.field("current", "Mot de passe Lectivane", "password", "", `required autocomplete="section-local current-password" aria-describedby="cmKeep"`)
	p.WriteString(`<small id="cmKeep">` + p.label("Vous gardez votre rôle et vous continuez à vous connecter avec votre identifiant Lectivane.") + "</small></fieldset>")
	p.WriteString("<fieldset><legend>" + html.EscapeString(name) + "<small>" + html.EscapeString(loginServer(config)) + "</small></legend>")
	p.WriteString(`<small id="cmPersonalHint">` + p.label("Utilisez votre compte personnel. Le compte de synchronisation reste séparé.") + "</small>")
	p.field("login", key("Identifiant {nom}", app), "text", "", `required autocomplete="off" autocapitalize="none" spellcheck="false" aria-describedby="cmPersonalHint"`)
	p.field("password", key("Mot de passe {nom}", app), "password", "", `required autocomplete="off" aria-describedby="cmPasswordUse"`)
	p.WriteString(`<small id="cmPasswordUse">` + p.label("Lectivane vérifie ce mot de passe auprès du serveur et ne le conserve pas.") + "</small></fieldset>")
	return p.spaceEnd(interfaceText(p.lang, "Lier mon compte personnel"), "Vérifier et lier"), nil
}
