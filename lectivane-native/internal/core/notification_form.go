package core

import (
	"context"
	"html"
	"slices"
)

func (a *App) notificationForm(ctx context.Context, u user, kind string) (M, error) {
	if u.ID <= 0 {
		return nil, forbidden
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	admin := a.noticeAdmin(u)
	rows, err := a.query(ctx, "SELECT channel,config,synced,problem FROM notification_channels WHERE user_id=?", u.ID)
	if err != nil {
		return nil, err
	}
	configs := map[string]M{}
	for _, r := range rows {
		configs[str(r, "channel")] = combine(decode(r["config"]), onlyFields(r, "problem", "synced"))
	}
	if a.canManageInstance(u) {
		rows, err = a.query(ctx, "SELECT config,problem,synced FROM services WHERE id='webhook'")
		if err != nil {
			return nil, err
		}
		if len(rows) > 0 {
			configs["webhook"] = combine(decode(rows[0]["config"]), onlyFields(rows[0], "problem", "synced"))
		}
	}
	addr := str(a.recipient(u.ID), "address")
	smtp := a.on("smtp")
	available := smtp && email(addr)
	p.WriteString(`<form class="noticeForm" data-form="` + kind + `">`)
	p.WriteString(`<section class="noticeWatch"><div>`)
	var paused bool
	if err := a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM notification_watch_pauses WHERE user_id=?)", u.ID).Scan(&paused); err != nil {
		return nil, err
	}
	p.check("watches", "Disponibilité des livres suivis", !paused)
	p.note("Choisissez « Me prévenir dès disponibilité » sur la fiche d’un livre. Décochez ici pour suspendre ces e-mails sans perdre votre sélection.")
	p.WriteString(`</div>`)
	p.button("noticeBooks", "Mes alertes", "BookOpen", "")
	p.WriteString(`</section>`)
	if admin {
		p.WriteString("<h3>" + p.label("Demandes et transferts") + "</h3>")
		if u.Role == "manager" {
			p.note("Vos demandes et celles que vous gérez. Votre webhook reste privé et indépendant de celui du propriétaire.")
		} else {
			p.note("Ces notifications concernent les demandes traitées par vos services.")
		}
	} else {
		p.WriteString("<h3>" + p.label("Mes demandes") + "</h3>")
	}
	var channels []noticeChannel
	p.WriteString(`<div class="noticeChannels">`)
	for _, ch := range noticeChannels {
		if ch.private && !admin {
			continue
		}
		channels = append(channels, ch)
		c := configs[ch.id]
		if ch.id == "webhook" {
			c = combine(defs.Webhook, c)
		}
		p.WriteString(`<div class="noticeCard" data-channel="` + ch.id + `">`)
		if admin {
			p.check(ch.id+"Enabled", ch.label, yes(c["enabled"]))
		} else {
			p.WriteString("<strong>" + p.label(ch.label) + "</strong>")
		}
		switch ch.id {
		case "email":
			if !smtp {
				if a.canManageInstance(u) {
					p.button("smtp", "Configurer le serveur SMTP", "Mail", "")
				} else {
					p.note("Le propriétaire doit activer l’envoi par e-mail.")
				}
			} else if !available {
				p.button("personalMail", "Ajouter mon adresse", "Mail", "")
			} else {
				p.WriteString(`<small>` + html.EscapeString(addr) + `</small><input type="hidden" name="recipient" value="` + recipientRef(u.ID, "alerts", addr) + `">`)
			}
		case "webhook":
			hint := "https://…"
			if str(c, "url") != "" {
				hint = p.label("Vide pour conserver")
			}
			p.WriteString(`<details class="noticeSetup"`)
			if str(c, "url") != "" {
				p.WriteString(" data-configured")
			} else if yes(c["enabled"]) {
				p.WriteString(" open")
			}
			p.WriteString(`><summary>` + p.label("Configurer le webhook") + `</summary>`)
			if u.Role == "manager" {
				p.note("Utilisez une adresse HTTPS publique pour votre webhook.")
			}
			p.note("Le webhook reçoit un message JSON avec le titre, l’auteur, le nom du lecteur et le statut choisi.")
			if among(u.Role, "owner", "manager") {
				p.note("Pour les confirmations, seuls le type de demande et la date sont envoyés au webhook.")
			}
			p.field("url", "URL du webhook", "url", "", `autocomplete="off" maxlength="2048" placeholder="`+hint+`"`)
			p.secret("token", "Jeton Bearer (facultatif)", str(c, "token") != "")
			if str(c, "token") != "" {
				p.check("clearToken", "Retirer le jeton", false)
			}
			p.WriteString("</details>")
		}
		if problem := str(c, "problem"); problem != "" {
			p.WriteString(`<small class="danger">` + html.EscapeString(interfaceText(p.lang, problem)) + "</small>")
		} else if synced := number(c["synced"]); synced > 0 {
			p.WriteString("<small>" + p.label("Dernier envoi le") + ` <time data-synced="` + text(synced) + `"></time></small>`)
		}
		p.WriteString("</div>")
	}
	p.WriteString(`</div><table class="noticeGrid"><thead><tr><th scope="col">` + p.label("Événement") + "</th>")
	for _, ch := range channels {
		p.WriteString(`<th scope="col">` + p.label(ch.label) + "</th>")
	}
	p.WriteString("</tr></thead><tbody>")
	confirmations := false
	for _, e := range noticeEvents {
		if !e.available(u, admin) {
			continue
		}
		if e.tab != "" && !confirmations {
			confirmations = true
			p.WriteString(`<tr class="noticeSection"><th colspan="` + text(1+len(channels)) + `">` + p.label("Confirmations à traiter") + `</th></tr>`)
		}
		label := p.label(e.title(admin))
		p.WriteString(`<tr><th scope="row">` + label + "</th>")
		for _, ch := range channels {
			c := configs[ch.id]
			name := ch.id + "." + e.key
			if ch.id == "webhook" {
				c = combine(defs.Webhook, c)
				name = e.key
			}
			p.WriteString(`<td><label><input type="checkbox" name="` + name + `"`)
			if slices.Contains(stringsOf(c["events"]), e.key) {
				p.WriteString(" checked")
			}
			p.WriteString(` data-event="` + e.key + `" data-via="` + ch.id + `" aria-label="` + label + " · " + p.label(ch.label) + `"></label></td>`)
		}
		p.WriteString("</tr>")
	}
	p.WriteString("</tbody></table>")
	p.save()
	p.WriteString("</form>")
	return M{"html": p.String()}, nil
}
