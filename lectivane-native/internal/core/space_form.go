package core

import (
	"context"
	"html"
	"os"
	"slices"
)

const maxGroupDaily = 500
const maxGroupMB = 1 << 20

// Used both when offering a command and when opening it. Writes still verify
// role, revision, service state and pending downloads in the transaction.
func resourceCommands(owner, delegated bool, state string) []string {
	if !owner {
		if state == "suspended" {
			return nil
		}
		var ops []string
		if delegated {
			ops = append(ops, "resource")
		}
		if state != "off" {
			ops = append(ops, "off")
		}
		return ops
	}
	if !delegated {
		return []string{"delegate"}
	}
	var ops []string
	switch state {
	case "pending":
		ops = append(ops, "approve", "suspend")
	case "active":
		ops = append(ops, "suspend")
	case "suspended":
		ops = append(ops, "resume")
	}
	return append(ops, "limits", "centralize")
}

func (a *App) spaceForm(ctx context.Context, u user, op, id string) (M, error) {
	if !among(u.Role, "owner", "manager") {
		return nil, forbidden
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	switch op {
	case "review", "grant", "plex-remove":
		return a.teamDecision(ctx, u, op, id, &p)
	case "access", "new", "local", "receive", "reception":
		return a.libraryAdminForm(ctx, u, op, id, &p)
	case "resource", "limits", "delegate", "centralize", "approve", "suspend", "resume", "off":
		return a.resourceForm(ctx, u, op, id, &p)
	case "handoff", "take", "undo-transfer":
		return a.transferForm(ctx, u, op, id, &p)
	case "assign", "accept-reader", "decline-reader":
		return a.sponsorForm(ctx, u, op, id, &p)
	case "personal":
		return a.personalForm(ctx, u, id, &p)
	default:
		return nil, missing
	}
}

// Read only one group's settings here. Do not query or expose activity or
// the private credentials of another manager in this response.
func (a *App) resourceForm(ctx context.Context, u user, op, id string, p *panel) (M, error) {
	owner := u.ID == a.ownerID.Load()
	uid := number(id)
	if uid <= 0 || text(uid) != id || (!owner && u.ID != uid) {
		return nil, forbidden
	}
	g, err := a.one(ctx, `SELECT u.name, `+resourceFields+` FROM community_managers c JOIN users u ON u.id=c.user_id
 LEFT JOIN manager_resources m ON m.manager=c.user_id WHERE c.user_id=?`, uid)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(resourceCommands(owner, yes(g["delegated"]), str(g, "state")), op) {
		return nil, forbidden
	}
	p.spaceStart(op, id, number(g["revision"]))
	title, submit := "", ""
	switch op {
	case "resource":
		title, submit = "Mes services privés", "Enregistrer"
		p.resourceSettings(uid, g)
	case "limits":
		title, submit = "Plafonds sur 24 heures", "Enregistrer les plafonds"
		p.WriteString(`<div class="cmIdentity cmCapOwner"><div><strong>` + html.EscapeString(str(g, "name")) + "</strong><small>" + p.label("Cet administrateur et ses lecteurs partagent ces plafonds.") + "</small></div></div>")
		p.WriteString(`<div class="cmQuotas">`)
		p.requestCap(g, "maxDaily", maxGroupDaily)
		p.volumeCap(g, "maxMB", maxGroupMB)
		p.WriteString("</div>")
		p.paragraph("Les limites portent sur les 24 dernières heures. Une baisse réduit aussi les réglages du groupe. Une hausse permet à l’administrateur de les augmenter.")
		if yes(g["delegated"]) && g["state"] == "active" {
			p.servicePair(decode(g["torrent"]))
			p.check("readerAuto", "Autoriser cet administrateur à activer les téléchargements automatiques", yes(g["readerAuto"]))
			p.note("Chaque lecteur doit ensuite être autorisé individuellement. Retirer cet accord rétablit la validation manuelle.")
		}
	case "delegate", "centralize":
		p.WriteString("<h3>" + html.EscapeString(str(g, "name")) + "</h3>")
		if op == "delegate" {
			title = "Autoriser le mode avancé"
			p.paragraph("Les demandes sans fichier choisi passent à cet administrateur. Elles attendront la validation de son Prowlarr et de son client torrent.")
		} else {
			title = "Revenir au mode centralisé"
			p.paragraph("Vous reprendrez les demandes sans fichier choisi. Les services privés seront désactivés et nécessiteront une nouvelle validation.")
		}
	default:
		switch op {
		case "off":
			title = "Déconnecter"
			p.paragraph("Les accès actuels seront retirés. Les livres déjà partagés resteront disponibles.")
		case "suspend":
			title = "Suspendre"
			p.paragraph("Les envois sont bloqués. Les torrents déjà lancés restent dans le client.")
		default:
			title = "Autoriser ces services"
			if op == "resume" {
				title = "Réactiver"
			}
			p.paragraph("Autorisez uniquement des serveurs de confiance.")
		}
		for _, key := range []string{"prowlarr", "torrent"} {
			if url := str(decode(g[key]), "url"); url != "" {
				p.WriteString("<p>" + html.EscapeString(url) + "</p>")
			}
		}
	}
	return p.spaceEnd(interfaceText(p.lang, title), first(submit, title)), nil
}

func (p *panel) spaceStart(op, id string, revision int64) {
	p.WriteString(`<form class="cmForm" data-form="cm-` + op + `" data-id="` + html.EscapeString(id) + `" data-revision="` + text(revision) + `">`)
}

func (p *panel) spaceEnd(title, submit string) M {
	p.button("", submit, "Check", "")
	p.WriteString("</form>")
	return M{"title": title, "html": p.String()}
}

func (p *panel) paragraph(label string) { p.WriteString("<p>" + p.label(label) + "</p>") }

func (p *panel) resourceSettings(id int64, g M) {
	index, client := decode(g["prowlarr"]), decode(g["torrent"])
	p.paragraph("Le propriétaire valide les adresses. Vos clés restent masquées. Un changement de client exige une nouvelle validation.")
	p.WriteString("<h3>Prowlarr</h3>")
	p.field("indexer", "Adresse de Prowlarr", "url", str(index, "url"), `required placeholder="https://index.example.org"`)
	p.secret("key", "Clé API", str(index, "key") != "")
	p.check("distantResults", "Afficher les résultats écartés", yes(index["distantResults"]))
	p.WriteString("<h3>" + p.label("Client torrent") + "</h3>")
	p.choose("client", "Application", str(client, "client"), formOption{"qbittorrent", "qBittorrent"}, formOption{"transmission", "Transmission"})
	p.field("tag", "Étiquette", "text", first(str(client, "tag"), "lectivane"), `maxlength="64" pattern="[^,]+" required`)
	p.note("Tous les nouveaux torrents portent cette seule étiquette. La catégorie reste indépendante.")
	p.field("url", "Adresse du client", "url", str(client, "url"), `required placeholder="https://client.example.org"`)
	p.choose("auth", "Authentification", str(client, "auth"), formOption{"password", "Identifiant et mot de passe"}, formOption{"token", "Clé API qBittorrent"})
	p.WriteString(`<div class="fieldGrid" data-credentials>`)
	p.field("username", "Identifiant", "text", str(client, "username"), `autocomplete="off"`)
	p.secret("password", "Mot de passe", str(client, "password") != "")
	p.WriteString(`</div><div data-token>`)
	p.secret("token", "Clé API qBittorrent", str(client, "token") != "")
	p.WriteString("</div>")
	p.choose("retrieval", "Récupération du fichier", str(client, "retrieval"), formOption{"api", "API qBittorrent 5.3 ou ultérieur"}, formOption{"folder", "Dossier partagé"})
	p.WriteString("<div data-mount>")
	p.field("prefix", "Chemin vu par le client", "text", str(client, "prefix"), `placeholder="/downloads"`)
	env := incomingEnv(id)
	status := "à monter sur le serveur"
	if os.Getenv(env) != "" {
		status = "configuré"
	}
	p.WriteString("<small>" + html.EscapeString(env) + " · " + p.label(status) + "</small></div><h3>" + p.label("Plafonds sur 24 heures") + "</h3>")
	p.paragraph("Ces limites s’appliquent à vous et à vos lecteurs sur les 24 dernières heures. Le propriétaire fixe les maximums.")
	p.WriteString(`<div class="cmQuotas">`)
	p.requestCap(g, "daily", number(g["maxDaily"]))
	p.volumeCap(g, "volumeMB", number(g["maxMB"]))
	p.groupCap(g, "readerMB", number(g["maxMB"]), "Volume par lecteur", "Chaque lecteur peut utiliser cette part du volume total, dans la limite du solde du groupe.", true)
	p.WriteString("</div>")
}

func (p *panel) requestCap(g M, key string, limit int64) {
	p.groupCap(g, key, limit, "Demandes du groupe", "Nombre de demandes autorisées, hors refus et annulations.", false)
}

func (p *panel) volumeCap(g M, key string, limit int64) {
	p.groupCap(g, key, limit, "Volume total du groupe", "Taille cumulée des fichiers téléchargés et des transferts prévus dont la taille est connue.", true)
}

func (p *panel) groupCap(g M, key string, limit int64, label, hint string, size bool) {
	unit, low := "demandes", "1"
	if size {
		unit = "Mio"
		low += " " + p.label(unit)
	}
	p.WriteString(`<div class="cmCap"><label for="cap-` + key + `">` + p.label(label) + `</label><div><input id="cap-` + key + `" name="` + key + `" type="number" inputmode="numeric" min="1" max="` + text(limit) + `" value="` + text(number(g[key])) + `" required aria-describedby="hint-` + key + ` unit-` + key + `"><span id="unit-` + key + `">` + p.label(unit) + "</span></div>")
	p.WriteString(`<small id="hint-` + key + `">` + p.label(hint) + `</small><small class="cmCapRange">` + low + ` – <span data-maximum="` + key + `">` + text(limit) + " " + p.label(unit) + "</span>")
	if size {
		p.WriteString(`<output for="cap-` + key + `" data-size="` + key + `"></output>`)
	}
	p.WriteString("</small></div>")
}
