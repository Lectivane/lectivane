package core

import "context"

// Return the fields used for the heading and for detecting changes of
// authority while a dialog is open. Mail fields only belong in its form.
func accountSummary(row M) M {
	return onlyFields(row, "id", "name", "libraryLogin", "avatar", "enabled", "directoryRole", "requestOnly", "privateMail", "roleAction")
}

// A form in use needs only its current authority after a live refresh.
func deferDirectory(root M, active int64) {
	if active > 0 {
		for _, row := range viewRows(root, "users") {
			if number(row["id"]) == active {
				root["activeAccount"] = accountSummary(row)
				break
			}
		}
	}
	delete(root, "users")
	delete(root, "directoryOrigins")
}

// Both the list and the policy editor must use the same effective rules.
// This projection never overwrites the stored automatic permissions.
func displayPermission(rules M, kind string, manual bool) string {
	switch permission(rules, kind) {
	case "deny":
		return "deny"
	case "auto":
		if !manual {
			return "auto"
		}
	}
	return "request"
}

func (a *App) usersForm(ctx context.Context, u user, known string) (M, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	rows, err := a.query(ctx, `SELECT entry.*, c.user_id AS manager,c.private_downloads AS delegated FROM (`+directoryUsers+`) entry LEFT JOIN community_managers c ON c.user_id=entry.id ORDER BY entry.id`, u.ID)
	if err != nil {
		return nil, err
	}
	owner := u.ID == a.ownerID.Load() && u.Role == "owner"
	for i, row := range rows {
		if u.ID == a.ownerID.Load() && yes(row["privateMail"]) {
			hidePrivateMail(row)
		}
		assignAccountActions(u, row, owner, row["manager"] != nil, yes(row["delegated"]))
		card := onlyFields(row, "id", "name", "libraryLogin", "avatar", "enabled", "directoryRole", "daily", "address", "automatic", "libraryProvider", "origin", "oidcManaged")
		rules := decode(row["rules"])
		modes := M{}
		for _, kind := range []string{"book", "audio", "manga", "bd"} {
			modes[kind] = displayPermission(rules, kind, yes(row["requestOnly"]))
		}
		card["rules"] = modes
		rows[i] = card
	}
	result := M{"users": rows}
	lang := a.interfaceLanguage(ctx, u)
	addDirectorySources(result, lang)
	for _, row := range rows {
		delete(row, "origin")
	}
	// Scope the fingerprint to an actor and their freshly authorised, redacted
	// list. A client cannot reuse it to skip the permission or database checks.
	version := digest(encoded([]any{u.ID, lang, result}))
	if version == known {
		return M{"version": version}, nil
	}
	result["version"] = version
	return result, nil
}
