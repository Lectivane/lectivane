package core

import "html"

// This projection is opt-in. Older clients still open editors directly
// from the full state. The embedded UI loads them through /api/forms/.
func deferFormFields(root M) {
	delete(root, "mailTemplate")
	delete(root, "scheduler")
	if oidc, ok := root["oidc"].(M); ok {
		root["oidc"] = onlyFields(oidc, "label", "enabled")
	}
	if mail, ok := root["mail"].(M); ok {
		root["mail"] = onlyFields(mail, "enabled", "formats", "maxMB", "address", "automatic", "device", "devicePolicy", "links", "mailLink", "sender")
	}
	if webhook, ok := root["webhook"].(M); ok {
		root["webhook"] = onlyFields(webhook, "enabled", "problem", "synced")
	}
	if list, ok := root["services"].([]M); ok {
		for _, s := range list {
			delete(s, "fields")
			c := obj(s["config"])
			switch {
			case s["id"] == "torrent":
				s["config"] = onlyFields(c, "enabled", "client", "retrieval", "auth")
				if other, ok := s["alternative"].(M); ok {
					s["alternative"] = onlyFields(other, "client", "retrieval")
				}
			case libraryID(str(s, "id")):
				s["config"] = onlyFields(c, "url", "enabled", "syncMinutes", "shareFiles", "allowLogin", "onlyImported")
			default:
				s["config"] = onlyFields(c, "enabled")
			}
		}
	}
	if list, ok := root["destinations"].([]M); ok {
		for i, d := range list {
			list[i] = onlyFields(d, "id", "enabled", "mode", "folder", "pathLabel", "formats", "routes")
		}
	}
	community := obj(root["community"])
	admins, _ := community["admins"].([]M)
	for _, admin := range admins {
		delete(admin, "removalImpact")
	}
	links, _ := community["links"].([]M)
	for _, link := range links {
		delete(link, "login")
	}
	if users, ok := community["successors"].([]M); ok {
		community["hasSuccessors"] = len(users) > 0
		delete(community, "successors")
	}
	groups, _ := community["resources"].([]M)
	for _, g := range groups {
		g["prowlarr"] = onlyFields(obj(g["prowlarr"]), "url")
		g["torrent"] = onlyFields(obj(g["torrent"]), "url", "client", "retrieval")
		for _, k := range []string{"revision", "maxDaily", "maxMB", "readerMB"} {
			delete(g, k)
		}
	}
	apps, _ := community["applications"].([]M)
	for _, app := range apps {
		delete(app, "fields")
		delete(app, "help")
	}
	servers, _ := community["servers"].([]M)
	for _, s := range servers {
		if d, ok := s["destination"].(M); ok {
			s["destination"] = onlyFields(d, "decisions")
		}
		s["config"] = onlyFields(obj(s["config"]), "enabled", "allowLogin", "onlyImported", "shareFiles", "shareMail", "askFiles", "syncMinutes")
	}
}

func onlyFields(m M, keys ...string) M {
	result := make(M, len(keys))
	for _, k := range keys {
		if v, ok := m[k]; ok {
			result[k] = v
		}
	}
	return result
}

func (p *panel) mailEditor(c M) {
	p.WriteString(`<form data-form="mailTemplate"><div class="mailColumns"><div class="mailFields">`)
	p.field("subject", "Objet du mail", "text", str(c, "subject"), `maxlength="160" required`)
	p.WriteString(`<label class="field">` + p.label("Message") + `<textarea name="body" rows="6" maxlength="900">` + html.EscapeString(str(c, "body")) + `</textarea></label>`)
	p.WriteString(`<label class="field">` + p.label("Signature") + `<textarea name="signature" rows="2" maxlength="160">` + html.EscapeString(str(c, "signature")) + `</textarea></label>`)
	p.WriteString(`<div class="mailTokens"><strong>` + p.label("Insérer une information") + "</strong><div>")
	for _, key := range []string{"lecteur", "titre", "auteur", "format"} {
		p.WriteString(`<button type="button" data-variable="{` + key + `}" aria-label="` + p.label("Insérer") + " " + key + `">{` + key + `}</button>`)
	}
	p.WriteString("</div>")
	p.note("Placez le curseur dans un champ, puis choisissez une information. Elle sera remplacée pour chaque envoi.")
	p.WriteString(`</div></div><div class="mailProof"><div class="proofTools"><strong><svg class="icon" width="18" height="18" aria-hidden="true"><use href="/assets/icons.svg#Eye"/></svg>` + p.label("Aperçu") + "</strong>")
	p.choose("media", "", "book", formOption{"book", "Livre"}, formOption{"audio", "Livre audio"})
	p.WriteString(`</div><div class="proofSubject"></div><div class="mailPaper" role="region" aria-label="` + p.label("Aperçu du mail Lectivane") + `"></div><small role="status">` + p.label("Exemple fictif, aucun mail envoyé.") + `</small></div></div><div class="actions">`)
	p.button("restoreMail", "Réinitialiser", "RotateCcw", "")
	p.button("", "Enregistrer le modèle", "Check", "")
	p.WriteString("</div></form>")
}
