package core

import (
	"strings"
)

// Only the owner sees the global connectors. The client can filter the
// resulting cards without fetching server settings on every keystroke.
func addConnectorCards(root M, u user, lang, known string) error {
	services, ok := root["services"].([]M)
	if !ok || u.ID == 0 || u.Admin != 1 {
		return nil
	}
	bundle, err := guidesFor(u, lang)
	if err != nil {
		return err
	}
	dir := bundle.guides.Directory
	extra := accessCards(root, dir, lang)
	warning := str(obj(root["requestTotals"]), "grimmoryWarning")
	// Fields have already been filtered by deferFormFields. Exclude unrelated
	// activity and personal email addresses from the fingerprint.
	version := digest(encoded([]any{u.ID, lang, bundle.compactVersion, services, root["destinations"], extra, warning}))
	root["connectorVersion"] = version
	if version == known {
		delete(root, "services")
		delete(root, "destinations")
		return nil
	}
	targets := viewRows(root, "destinations")
	imports := make(map[string]bool, len(targets))
	for i, d := range targets {
		row := destinationSummary(d, lang)
		id := str(d, "id")
		imports[id] = yes(row["enabled"])
		if id == "grimmory" && warning != "" {
			row["problem"] = warning
		}
		targets[i] = row
	}
	cards := make([]M, 0, len(services)+len(extra))
	for _, svc := range services {
		row := serviceCard(svc, dir, lang)
		id := str(svc, "id")
		if on, ok := imports[id]; ok {
			row["importOn"] = on
		}
		if id == "grimmory" && warning != "" && str(row, "problem") == "" {
			row["problem"] = warning
		}
		cards = append(cards, row)
	}
	root["services"] = append(cards, extra...)
	return nil
}

func serviceCard(s M, dir *serviceDirectory, lang string) M {
	id, c := str(s, "id"), obj(s["config"])
	on := yes(c["enabled"])
	sections := serviceSections(s)
	row := M{"id": id, "name": s["name"], "sections": sections, "group": sections[0], "on": on, "action": "service"}
	if problem := str(s, "problem"); problem != "" && !yes(s["syncing"]) {
		row["problem"] = interfaceText(lang, problem)
	}
	if id == "torrent" {
		if c["client"] == "transmission" {
			row["logo"] = "transmission"
		}
		if on {
			row["detail"] = torrentDetail(c, lang)
		}
	}
	if dir.Purpose[id] == "" {
		row["detail"] = interfaceText(lang, str(s, "help"))
	}
	if sections[0] != "libraries" {
		return row
	}
	if server := str(s, "directoryServer"); server != "" {
		row["directoryServer"] = server
		label := "Tous les comptes du serveur"
		if yes(c["onlyImported"]) {
			label = "Lecteurs déjà ajoutés uniquement"
		}
		row["access"] = interfaceText(lang, "Connexion") + " · " + interfaceText(lang, label)
	}
	if n := number(s["skipped"]); on && n > 0 {
		label := "notice sans titre ignorée"
		if n > 1 {
			label = "notices sans titre ignorées"
		}
		row["note"] = text(n) + " " + interfaceText(lang, label)
	}
	if on {
		row["schedule"] = syncCard(s, c, lang)
	}
	return row
}

func torrentDetail(c M, lang string) string {
	client := "qBittorrent"
	if c["client"] == "transmission" {
		client = "Transmission"
	}
	parts := []string{client}
	auth := map[string]string{"token": "Clé API", "password": "Identifiants", "none": "Sans authentification"}
	mode := map[string]string{"auto": "Récupération automatique", "api": "Récupération directe", "folder": "Dossier partagé"}
	for _, s := range []string{auth[str(c, "auth")], mode[first(str(c, "retrieval"), "auto")]} {
		if s != "" {
			parts = append(parts, interfaceText(lang, s))
		}
	}
	return strings.Join(parts, " · ")
}

func accessCards(root M, d *serviceDirectory, lang string) []M {
	rows := make([]M, 0, 4)
	if community, ok := root["community"].(M); ok {
		authorized := false
		for _, id := range viewRows(community, "identities") {
			if yes(id["approved"]) {
				authorized = true
				break
			}
		}
		rows = append(rows, M{"id": "plex", "name": "Plex", "group": "access", "action": "cm-tab", "on": authorized, "detail": interfaceText(lang, "Connexion des lecteurs uniquement")})
	}
	mail := obj(root["mail"])
	smtp := M{"id": "smtp", "name": interfaceText(lang, "Envoi par mail"), "group": "access", "action": "smtp", "on": yes(mail["enabled"]), "detail": d.Purpose["smtp"]}
	if yes(mail["enabled"]) {
		parts := []string{"SMTP"}
		for _, f := range stringsOf(mail["formats"]) {
			if label := map[string]string{"book": "Livre", "audio": "Livre audio", "bd": "Bande dessinée", "manga": "Manga"}[f]; label != "" {
				parts = append(parts, interfaceText(lang, label))
			}
		}
		smtp["detail"] = strings.Join(append(parts, str(mail, "maxMB")+" "+interfaceText(lang, "Mio max.")), " · ")
	}
	hook, email := obj(root["webhook"]), obj(root["notificationEmail"])
	channels := []string{}
	if yes(email["enabled"]) {
		channels = append(channels, interfaceText(lang, "E-mail"))
	}
	if yes(hook["enabled"]) {
		channels = append(channels, interfaceText(lang, "Webhook"))
	}
	return append(rows, smtp,
		M{"id": "oidc", "name": "OpenID Connect", "group": "access", "action": "oidc", "on": yes(obj(root["oidc"])["enabled"])},
		M{"id": "webhook", "name": interfaceText(lang, "Notifications"), "group": "access", "action": "webhook", "on": len(channels) > 0,
			"detail": first(strings.Join(channels, " · "), interfaceText(lang, "E-mail et webhook")), "problem": first(str(hook, "problem"), str(email, "problem"))})
}

func syncCard(s, c M, lang string) M {
	minutes := first(str(c, "syncMinutes"), "60")
	active, failed := yes(s["syncing"]), str(s, "problem") != ""
	row := M{"busy": active}
	if synced := number(s["synced"]); synced > 0 {
		row["synced"] = synced
		row["inventory"] = number(s["inventory"])
	}
	if minutes != "0" {
		row["interval"] = strings.Replace(interfaceText(lang, "Toutes les 15 minutes"), "15", minutes, 1)
		for _, v := range syncIntervals {
			if v.value == minutes {
				row["interval"] = interfaceText(lang, v.label)
				break
			}
		}
	}
	next := "Prochaine synchro"
	switch {
	case active:
		next = "Synchronisation en cours…"
		if failed {
			next = "Nouvelle tentative en cours…"
		}
	case minutes == "0":
		next = "Synchronisation manuelle"
	case yes(s["syncOffline"]):
		next = "Planification suspendue · mode hors ligne"
	default:
		if failed {
			next = "Prochaine tentative"
		}
		row["due"] = number(s["nextSync"])
	}
	row["next"] = interfaceText(lang, next)
	if when := number(s["failedAt"]); failed && when > 0 {
		row["failedAt"] = when
	}
	return row
}
