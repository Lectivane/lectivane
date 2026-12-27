package core

import (
	"context"
	"slices"
	"time"
)

const requestsInWindow = `SELECT (SELECT count(*) FROM requests WHERE user_id=?1 AND created>?2 AND source IS NOT 'deposit')
 + (SELECT count(*) FROM removed_request_times WHERE user_id=?1 AND created>?2)`

// A dry run uses the same local gates and destination resolver as the worker.
// No provider calls, queue entries, tickets, credentials or email addresses.
func (a *App) previewRouting(ctx context.Context, b M) (M, error) {
	uid, source := number(b["user"]), str(b, "source")
	filename, genre := limit(b["filename"], 300), limit(b["genre"], 100)
	declared := str(b, "category")
	if uid <= 0 || defs.SourceNames[source] == nil || filename == "" || !among(declared, "", "book", "manga", "bd") {
		return nil, invalid
	}
	ext := extension(filename)
	format := "book"
	if compatible("audio", ext) && !compatible("book", ext) {
		format = "audio"
	} else if !compatible("book", ext) {
		return nil, bad("Précisez le format dans le nom du fichier, par exemple .epub, .cbz ou .m4b.")
	}
	var active bool
	if err := a.db.QueryRowContext(ctx, "SELECT enabled FROM users WHERE id=?", uid).Scan(&active); err != nil {
		return nil, missing
	}
	policy := a.policy(uid)
	rules := obj(policy["rules"])
	cfg := classificationSettings(a.config("classification"))
	var draftID string
	var draftConfig M
	if raw, ok := b["draft"]; ok {
		draft := obj(raw)
		draftID = str(draft, "id")
		if !slices.Contains(defs.Targets, draftID) {
			return nil, invalid
		}
		var err error
		cfg, err = importClassification(draft)
		if err != nil {
			return nil, err
		}
		if _, ok := draft["enabled"].(bool); !ok {
			return nil, invalid
		}
		draftConfig, err = importPlan(draftID, draft, false)
		if err != nil {
			return nil, err
		}
	}
	kind, why := "audio", "audio"
	if format == "book" {
		kind, why = classify(M{"genre": genre}, M{"ext": ext, "releaseTitle": filename}, cfg, rules, declared, filename)
	}
	mode := permission(rules, kind)
	daily := number(policy["daily"])
	var count int64
	if daily > 0 {
		if err := a.db.QueryRowContext(ctx, requestsInWindow, uid, time.Now().Add(-24*time.Hour).UnixMilli()).Scan(&count); err != nil {
			return nil, err
		}
	}
	issues := []string{}
	if !active {
		issues = append(issues, "Compte désactivé.")
	}
	if mode == "deny" {
		issues = append(issues, "Ce format est interdit pour ce compte.")
	}
	if daily > 0 && count >= daily {
		issues = append(issues, "Limite de demandes atteinte sur les dernières 24 heures.")
	}
	if rules[source] == "deny" {
		issues = append(issues, "Source interdite pour ce compte.")
	}
	if source != "web" && !a.on(source) {
		issues = append(issues, "Client désactivé · "+str(defs.SourceNames, source))
	}
	if source == "torrent" && !a.on("prowlarr") && !a.on("jackett") || source == "usenet" && !a.on("prowlarr") && !a.on("newznab") {
		issues = append(issues, "Aucun moteur actif pour rechercher automatiquement ce fichier.")
	}
	if yes(a.config("scheduler")["paused"]) {
		issues = append(issues, "La file de téléchargement est en pause.")
	}
	row := M{"user_id": uid, "format": format, "category": kind}
	destinations := []M{}
	skipped := []string{}
	keys, e := a.targetKeys(ctx)
	if e != nil {
		return nil, e
	}
	for _, id := range keys {
		c := a.config("send" + id)
		if id == draftID {
			c = draftConfig
		}
		if !yes(c["enabled"]) {
			continue
		}
		route, _, err := a.routeWithConfig(ctx, row, id, true, c)
		if err != nil {
			if kind != "review" && mode != "deny" && active {
				reason := "destination à vérifier"
				if !slices.Contains(stringsOf(c["formats"]), kind) {
					reason = "type non activé"
				} else if !among(str(rules, "delivery"), "", "all", id) {
					reason = "exclue pour ce lecteur"
				}
				skipped = append(skipped, libraryName(id, a.config(id))+" · "+reason)
			}
			continue
		}
		path := first(str(route, "pathLabel"), "Bibliothèque par défaut")
		if route["mode"] == "folder" {
			path = importDir(id, route)
		}
		destinations = append(destinations, M{"id": id, "label": libraryName(id, a.config(id)), "approval": obj(c["decisions"])[kind] == "ask", "path": path, "sync": a.on(id)})
	}
	_, _, mailErr := a.route(ctx, row, "email", true)
	_, _, possibleErr := a.route(ctx, row, "email", false)
	row["sendToDevice"] = true
	_, _, deviceErr := a.route(ctx, row, "email", false)
	return M{"kind": kind, "reason": why, "mode": mode, "daily": daily, "used": count, "issues": issues, "targets": destinations, "skipped": skipped, "mail": mailErr == nil, "personal": possibleErr == nil, "device": deviceErr == nil, "automatic": cfg["enabled"]}, nil
}
