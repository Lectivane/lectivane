package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

// Only account names, origins and the effective sharing summary leave Go.
// Rebuild the preview under the write lock before applying a group change.
func (a *App) readerGroup(ctx context.Context, u user, b M) (M, error) {
	owner := a.canManageInstance(u)
	if !owner && (u.ID < 1 || u.Role != "manager" || a.ownerID.Load() == 0) {
		return nil, forbidden
	}
	action := str(b, "action")
	if !among(action, "list", "preview", "apply") {
		return nil, invalid
	}
	var next M
	var keep bool
	ids := asList(b["users"])
	if action != "list" {
		if len(ids) < 1 || len(ids) > 500 {
			return nil, invalid
		}
		for _, id := range ids {
			if number(id) <= 0 || text(id) != text(number(id)) {
				return nil, invalid
			}
		}
		var ok bool
		if keep, ok = b["preserve"].(bool); !ok {
			return nil, invalid
		}
		profile := obj(b["profile"])
		var err error
		next, err = importProfile(str(profile, "mode"), obj(profile["kinds"]))
		if err != nil {
			return nil, err
		}
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	var response M
	a.communityMu.Lock()
	defer a.communityMu.Unlock()
	err := a.write(ctx, func(tx *sql.Tx) error {
		var actor int64
		if err := tx.QueryRow(`SELECT id FROM users WHERE id=? AND enabled=1 AND ((? AND admin=1) OR (NOT ? AND id IN(SELECT user_id FROM community_managers)))`, u.ID, owner, owner).Scan(&actor); err != nil {
			return forbidden
		}
		scope := allReaders
		var args []any
		if !owner {
			scope = scopedReaders
			args = append(args, u.ID)
		}
		if action != "list" {
			scope += " AND u.id IN(SELECT value FROM json_each(?))"
			args = append(args, encoded(ids))
		}
		rows, err := tx.Query(`SELECT u.id,u.name,coalesce(l.provider,'local'),coalesce(s.label,''),u.enabled,
    coalesce((SELECT rules FROM policies WHERE user_id=u.id),'{}'),
    coalesce((SELECT sponsor FROM acquisition_access WHERE uid=u.id),0)`+scope+" ORDER BY u.name COLLATE NOCASE,u.id LIMIT 5001", args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		entries := []M{}
		var checks []any
		var changes []int64
		for rows.Next() {
			var id, sponsor int64
			var name, origin, label, raw string
			var active bool
			if err = rows.Scan(&id, &name, &origin, &label, &active, &raw, &sponsor); err != nil {
				return err
			}
			if len(entries) >= 5000 {
				return bad("Trop de comptes pour cette sélection.")
			}
			if label == "" {
				label = libraryName(origin, nil)
			}
			if origin == "local" {
				label = "Lectivane"
			}
			item := M{"id": id, "name": name, "provider": connector(origin), "origin": origin, "label": label}
			entries = append(entries, item)
			if action == "list" {
				continue
			}
			var rules M
			if json.Unmarshal([]byte(raw), &rules) != nil {
				return invalid
			}
			checks = append(checks, []any{id, sponsor, active, name, origin, raw})
			after := combine(rules, next)
			item["before"] = p.accessSummary(rules)
			if keep && sharedException(rules) {
				item["kept"] = true
				after = rules
			}
			item["after"] = p.accessSummary(after)
			if !yes(item["kept"]) && !sameSharedPolicy(rules, after) {
				changes = append(changes, id)
			}
		}
		if err = rows.Err(); err != nil {
			return err
		}
		if action == "list" {
			p.readerGroupForm()
			response = M{"entries": entries, "html": p.String()}
			return nil
		}
		if len(entries) != len(ids) {
			return forbidden
		}
		token := digest(encoded([]any{u.ID, checks, next, keep}))
		response = M{"entries": entries, "count": len(changes), "preview": token}
		if action == "preview" {
			return nil
		}
		if !equal(token, str(b, "preview")) {
			return staleRoute
		}
		for _, id := range changes {
			if err = a.savePolicyTx(tx, id, next, true); err != nil {
				return err
			}
		}
		if len(changes) > 0 && a.ownerID.Load() != 0 {
			return logEvent(tx, u.ID, "Accès aux livres · "+text(len(changes)), str(next, "sharing"))
		}
		return nil
	})
	return response, err
}

func sameSharedPolicy(a, b M) bool {
	if (a["sharing"] == "catalog") != (b["sharing"] == "catalog") {
		return false
	}
	for _, k := range sharedKinds {
		if (a[sharedKey(k.value)] == false) != (b[sharedKey(k.value)] == false) {
			return false
		}
	}
	return true
}

func (p *panel) accessSummary(rules M) string {
	var labels []string
	effective := sharedRules(rules)
	for _, k := range sharedKinds {
		if permission(effective, k.value) != "deny" {
			labels = append(labels, interfaceText(p.lang, k.label))
		}
	}
	if len(labels) == 0 {
		return interfaceText(p.lang, "Fiches seules")
	}
	if len(labels) == len(sharedKinds) {
		return interfaceText(p.lang, "Selon la bibliothèque")
	}
	return strings.Join(labels, ", ")
}
