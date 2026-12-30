package core

import (
	"context"
	"encoding/json"
	"html"
	"sync"
)

var directoryNotes = sync.OnceValues(func() (map[string]string, error) {
	var catalog connectionGuides
	if err := json.Unmarshal(connectionGuideSource, &catalog); err != nil {
		return nil, err
	}
	notes := map[string]string{}
	for key, guide := range catalog.Libraries {
		notes[key] = guide.Directory
	}
	return notes, nil
})

func (a *App) directoryForm(ctx context.Context, u user, id string) (M, error) {
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	if id == "list" {
		if u.Admin != 1 && u.Role != "manager" {
			return nil, forbidden
		}
		return a.directorySources(ctx, u, &p)
	}
	if a.cfg.Offline || !a.managesDirectory(ctx, u, id) {
		return nil, forbidden
	}
	cfg := a.config(id)
	if !libraryProvider(id, cfg) {
		return nil, bad("Activez la connexion des lecteurs dans la bibliothèque.")
	}
	notes, err := directoryNotes()
	if err != nil {
		return nil, err
	}
	note := notes[connector(id)]
	if note == "" {
		return nil, forbidden
	}
	p.directoryLogin(id, libraryName(id, cfg), loginServer(cfg), note)
	return M{"html": p.String()}, nil
}

// Fetch the set of connections once. Only the person who operates a
// delegated server may see that server as a source of reader accounts.
func (a *App) directorySources(ctx context.Context, u user, p *panel) (M, error) {
	rows, err := a.query(ctx, `SELECT c.id,c.config FROM services c
 LEFT JOIN community_servers s ON s.id=c.id
 WHERE (? AND c.id IN (SELECT value FROM json_each(?))) OR (s.approved=1 AND s.retired=0 AND s.manager=?)`, u.Admin == 1, encoded(defs.Libraries), u.ID)
	if err != nil {
		return nil, err
	}
	configs := map[string]M{}
	for _, row := range rows {
		configs[str(row, "id")] = decode(row["config"])
	}
	p.paragraph("Choisissez un service pour consulter ses utilisateurs. Les profils locaux et ceux de chaque application restent séparés.")
	p.WriteString(`<div class="importSources">`)
	count := 0
	for _, id := range libraryKeys(configs) {
		cfg := configs[id]
		if cfg == nil || !supportsLogin(connector(id)) {
			continue
		}
		directory := !a.cfg.Offline && libraryProvider(id, cfg)
		if !directory && (namedServer(id) || !enabled(cfg, id)) {
			continue
		}
		action, hint := "service", "Configurer la connexion des lecteurs"
		if directory {
			action, hint = "loadReaders", "Tous les comptes du serveur"
			if yes(cfg["onlyImported"]) {
				hint = "Lecteurs déjà ajoutés uniquement"
			}
		}
		count++
		p.WriteString(`<button type="button" class="directorySource" data-action="` + action + `" data-id="` + html.EscapeString(id) + `">`)
		p.directoryHeader(id, libraryName(id, cfg), interfaceText(p.lang, hint))
		p.glyph("ChevronRight", 18)
		p.WriteString("</button>")
	}
	p.WriteString("</div>")
	if count == 0 {
		p.note("Connectez d’abord une bibliothèque dans Connexions.")
	}
	if u.Admin == 1 {
		p.button("librariesForReaders", "Gérer les bibliothèques", "Settings2", "")
	}
	return M{"html": p.String()}, nil
}

func (p *panel) directoryHeader(id, name, summary string) {
	p.WriteString(`<span data-provider-logo="` + html.EscapeString(connector(id)) + `"></span><span><b>` + html.EscapeString(name) + "</b><small>" + html.EscapeString(summary) + "</small></span>")
}

func (p *panel) directoryLogin(id, name, base, note string) {
	p.WriteString(`<form data-form="previewReaders" data-id="` + html.EscapeString(id) + `" data-server="` + html.EscapeString(base) + `" autocomplete="off"><div class="directorySource">`)
	p.directoryHeader(id, name, base)
	p.WriteString("</div>")
	p.paragraph(note)
	p.WriteString(`<div class="fieldGrid">`)
	label, kind := "Identifiant Web", "text"
	if connector(id) == "komga" {
		label, kind = "Adresse e-mail", "email"
	}
	p.field("username", label, kind, "", `autofocus required maxlength="254" autocomplete="off"`)
	p.field("password", "Mot de passe Web", "password", "", `required maxlength="1024" autocomplete="off"`)
	p.WriteString("</div>")
	p.note("Ce mot de passe sert uniquement à afficher la liste. Aucun compte n’est importé à cette étape.")
	p.directoryAdvice(namedServer(id))
	p.WriteString(`<div class="actions">`)
	p.button("importReaders", "Retour", "ArrowLeft", "")
	p.button("", "Afficher les utilisateurs", "Users", "")
	p.WriteString("</div></form>")
}

func (p *panel) directoryAdvice(canLink bool) {
	p.WriteString(`<div class="directoryAdvice">`)
	p.glyph("Users", 18)
	p.WriteString("<div><strong>" + p.label("Qui choisir dans la liste ?") + "</strong>")
	p.paragraph("Cochez uniquement les personnes à ajouter. Un compte réservé à la synchronisation des livres n’a pas besoin de profil lecteur.")
	if canLink {
		p.paragraph("Si votre compte personnel apparaît, laissez-le décoché. Pour l’exclure des prochains imports, choisissez « Lier mon compte personnel » sur la carte de la bibliothèque.")
	}
	p.WriteString("</div></div>")
}

// Keep long directories compact. Send each login only once and keep
// filtering in the browser, without another call to the external provider.
func (p *panel) directorySelection(id string, c M, token string, entries []M, skipped int) M {
	available, linked := 0, false
	rows := make([][3]string, 0, len(entries))
	states := map[string]string{"linked": "Déjà présent", "inactive": "Inactif ou en attente", "namesake": "Homonyme · profil séparé", "new": "Nouveau lecteur"}
	for _, entry := range entries {
		status := states[str(entry, "status")]
		if yes(entry["personal"]) {
			linked = true
			status = "Compte personnel lié"
		}
		key := str(entry, "key")
		if key != "" {
			available++
		}
		rows = append(rows, [3]string{str(entry, "login"), key, interfaceText(p.lang, status)})
	}
	name := libraryName(id, c)
	count := "compte"
	if available > 1 {
		count = "comptes"
	}
	p.WriteString(`<form data-form="confirmReaders" class="accountSelection" data-id="` + html.EscapeString(id) + `" data-token="` + html.EscapeString(token) + `"><div class="directorySource">`)
	p.directoryHeader(id, name, text(available)+" "+interfaceText(p.lang, count)+" "+interfaceText(p.lang, "à importer · Aperçu valable 5 minutes"))
	p.WriteString("</div>")
	if yes(c["plex"]) {
		if yes(c["unavailable"]) {
			p.paragraph("Plex n’a pas fourni la liste. Réessayez plus tard ou invitez une personne en privé.")
		} else if len(entries) > 0 {
			p.paragraph("Seuls les comptes Plex sélectionnés auront accès à Lectivane. Les profils gérés du foyer sont exclus.")
			p.note("Vous pourrez suspendre un accès depuis la gestion des lecteurs.")
		} else {
			p.paragraph("Aucun compte Plex personnel avec un partage actif sur ce serveur.")
		}
		if yes(c["allowInvite"]) {
			p.note("Le lien est valable une seule fois pendant 24 h. Il remplace le précédent. Vérifiez le pseudo reçu avant d’importer ce lecteur.")
			p.button("cm-plex-invite", "Créer un lien d’invitation", "Link2", "")
		}
	} else {
		p.WriteString("<p>" + p.label("Les personnes cochées se connecteront avec leur compte") + " " + html.EscapeString(name) + p.label(". Elles auront le rôle Lecteur et leurs demandes seront à valider.") + "</p>")
		if available > 0 {
			p.directoryAdvice(namedServer(id) && !linked)
		}
		p.WriteString("<small>" + p.label("Les mots de passe, les droits et les adresses de livraison restent séparés. Les profils existants sont conservés."))
		if !yes(c["onlyImported"]) {
			p.WriteString(p.label(" Tous les comptes de ce serveur peuvent se connecter, même sans import."))
		}
		p.WriteString("</small>")
		if skipped > 0 {
			p.WriteString("<small>" + text(skipped) + " " + p.label("entrée(s) en double ou sans identifiant exploitable.") + "</small>")
		}
	}
	if len(entries) > 0 {
		p.WriteString(`<input class="directorySearch" name="queryReaders" type="search" aria-label="` + p.label("Filtrer la liste") + `" placeholder="` + p.label("Rechercher un utilisateur…") + `" autocomplete="off">`)
		if available > 0 {
			p.check("allReaders", "Sélectionner les comptes visibles", false)
		}
		p.WriteString(`<div class="directoryRows"><small hidden data-no-match>` + p.label("Aucun utilisateur trouvé.") + "</small></div>")
	} else if !yes(c["plex"]) {
		p.paragraph("Aucun utilisateur disponible.")
	}
	if available > 0 {
		p.profileChoices(obj(c["readerProfile"]), true)
	}
	p.WriteString(`<div class="directoryFooter">`)
	if !yes(c["plex"]) {
		p.button("loadReaders", "Retour", "ArrowLeft", `data-id="`+html.EscapeString(id)+`"`)
	}
	p.WriteString(`<small role="status" data-amount></small>`)
	if available > 0 {
		p.WriteString(`<button type="submit" class="btn primary" disabled>` + p.label("Importer la sélection") + "</button>")
	} else {
		p.button("close", "Fermer", "Check", "")
	}
	p.WriteString("</div></form>")
	return M{"html": p.String(), "rows": rows}
}
