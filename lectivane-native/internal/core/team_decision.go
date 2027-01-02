package core

import (
	"context"
	"html"
)

const teamReviewSQL = `SELECT r.id,u.name,json_extract(b.data,'$.title') AS title,r.format,p.label,json_extract(p.data,'$.distant') AS distant
 FROM requests r JOIN users u ON u.id=r.user_id JOIN books b ON b.id=r.book_id
 LEFT JOIN proposals p ON p.request_id=r.id AND p.expires>?
 WHERE r.status='pending' AND r.responsible=? AND u.id IN(SELECT u.id` + scopedReaders + ")"

// Recheck the assignment at opening time, even if an old page still has
// a button for the former manager. No book, server name or user is supplied
// by the browser. The write operation has its own check within a transaction.
func (a *App) teamDecision(ctx context.Context, u user, op, id string, p *panel) (M, error) {
	if a.ownerID.Load() == 0 || u.ID < 1 {
		return nil, forbidden
	}
	if op == "plex-remove" {
		var exists bool
		err := a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM community_servers WHERE id=? AND provider='plex' AND retired=0 AND (manager=? OR ?))", id, u.ID, u.ID == a.ownerID.Load()).Scan(&exists)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, missing
		}
		p.spaceStart(op, id, 0)
		p.WriteString(`<label class="check"><input type="checkbox" name="confirm" required> ` + p.label("Désactiver les lecteurs liés et fermer leurs sessions Lectivane") + "</label>")
		return p.spaceEnd("Plex", "Retirer"), nil
	}
	if number(id) < 1 || text(number(id)) != id {
		return nil, invalid
	}
	if op == "review" {
		if u.Role != "manager" {
			return nil, forbidden
		}
		rows, err := a.query(ctx, teamReviewSQL+" AND r.id=?", now(), u.ID, u.ID, number(id))
		if err != nil {
			return nil, err
		}
		if len(rows) != 1 {
			return nil, missing
		}
		r := rows[0]
		p.spaceStart(op, id, 0)
		approval, detail := "Approuver", str(r, "label")
		if detail == "" {
			detail = interfaceText(p.lang, "Vous pouvez approuver la recherche ou refuser la demande.")
		} else {
			approval = "Approuver le fichier proposé"
		}
		p.WriteString("<p>" + html.EscapeString(cmLabels(str(r, "name"), detail)) + "</p>")
		p.choose("decision", "Décision", "approve", formOption{"approve", approval}, formOption{"reject", "Refuser"})
		if yes(r["distant"]) {
			p.check("acknowledge", "J’ai vérifié cette correspondance incertaine", false)
		}
		p.field("reason", "Motif du refus (facultatif)", "text", "", "")
		return p.spaceEnd(str(r, "title"), "Confirmer"), nil
	}
	rows, err := a.query(ctx, teamFileReviewSQL+" AND f.id=?", now(), u.ID == a.ownerID.Load(), u.ID, number(id))
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, missing
	}
	r := rows[0]
	p.WriteString(`<form class="cmForm" data-form="cm-grant" ` + cmData(str(r, "origin")) + ` data-ticket="` + id + `"><p>` + html.EscapeString(cmLabels(str(r, "name"), str(r, "label"), str(r, "author"))) + "</p>")
	label := "Confirmer"
	if r["state"] == "allowed" {
		label = "Retirer l’accès"
		p.paragraph("Ce lecteur perdra son accès à cet exemplaire.")
	} else {
		p.choose("answer", "Accès à cet exemplaire", "allowed", formOption{"allowed", "Autoriser pendant 7 jours"}, formOption{"denied", "Refuser"})
	}
	return p.spaceEnd(str(r, "title"), label), nil
}

func (p *panel) plexServers(u user, state string, choices []M) M {
	p.spaceStart("plex-add", state, 0)
	p.WriteString(`<label class="field">` + p.label("Serveur Plex") + `<select required name="ref">`)
	for _, choice := range choices {
		p.layoutOption(str(choice, "ref"), html.EscapeString(str(choice, "name")), false, true)
	}
	p.WriteString("</select></label>")
	p.field("label", "Nom du serveur", "text", "", `required minlength="2" maxlength="64"`)
	if u.Role == "owner" {
		p.note("Après l’ajout, choisissez les lecteurs autorisés sur ce serveur.")
	} else {
		p.note("Le propriétaire de Lectivane doit autoriser ce serveur dans Communauté → Connexions des lecteurs → Plex.")
	}
	return M{"setup": p.spaceEnd("Plex", "Enregistrer")["html"]}
}
