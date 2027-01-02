package core

// Project the actions after the directory has been scoped to the viewer.
// The write paths recheck identity, role and dependencies under a transaction.
func (a *App) accountActions(u user, state M) {
	users, _ := state["users"].([]M)
	reason := a.removalReason(u, users)
	state["accountRemoval"] = M{"allowed": reason == "", "reason": reason}
	community := obj(state["community"])
	if u.Role == "manager" {
		readers, _ := community["readers"].([]M)
		for _, reader := range readers {
			reader["requestOnly"] = true
		}
		return
	}
	if len(users) == 0 {
		return
	}

	owner := a.ownerID.Load() > 0 && u.ID == a.ownerID.Load() && u.Role == "owner"
	managers := map[int64]M{}
	delegated := map[int64]bool{}
	if owner {
		admins, _ := community["admins"].([]M)
		for _, admin := range admins {
			if id := number(admin["id"]); id != u.ID {
				managers[id] = admin
			}
		}
		resources, _ := community["resources"].([]M)
		for _, group := range resources {
			delegated[number(group["id"])] = yes(group["delegated"])
		}
		managerImpact(managers, community)
	}
	for _, entry := range users {
		id := number(entry["id"])
		assignAccountActions(u, entry, owner, managers[id] != nil, delegated[id])
	}
}

func assignAccountActions(u user, entry M, owner, manager, delegated bool) {
	id := number(entry["id"])
	if owner && id != u.ID && !delegated {
		entry["requestOnly"] = true
	}
	switch {
	case owner && id == u.ID:
		entry["directoryRole"] = "owner"
	case yes(entry["admin"]) || manager:
		entry["directoryRole"] = "manager"
	}
	if !owner || id <= 0 || id == u.ID || yes(entry["admin"]) || !localIdentity(entry) {
		return
	}
	if manager {
		entry["roleAction"] = "demote"
	} else if yes(entry["enabled"]) {
		entry["roleAction"] = "promote"
	}
}

// A linked OIDC identity does not turn a local login into a managed one.
func localIdentity(entry M) bool {
	return str(entry, "libraryProvider") == "" && !yes(entry["oidcManaged"])
}

func (a *App) removalReason(u user, users []M) string {
	switch {
	case u.Library != "" || u.Proxy || u.Managed != nil && *u.Managed == 1:
		return "Ce compte est géré par votre administrateur. Contactez-le pour demander le retrait de votre accès à Lectivane."
	case u.ID == a.ownerID.Load():
		return "Le compte propriétaire est lié à cette instance. Il ne peut pas être supprimé depuis le profil."
	case u.OIDC != 0:
		return "Pour supprimer votre compte local, reconnectez-vous avec votre mot de passe Lectivane."
	case u.Admin == 1:
		for _, candidate := range users {
			if number(candidate["id"]) != u.ID && yes(candidate["admin"]) && yes(candidate["enabled"]) && localIdentity(candidate) {
				return ""
			}
		}
		return "Vous êtes le dernier administrateur local actif. Ajoutez un autre administrateur avant de supprimer votre compte."
	}
	return ""
}

// Count both library and sign-in connections, as manageRoleTx does. The
// preview needs their public labels and the number of affected logins only.
func managerImpact(managers map[int64]M, community M) {
	for _, key := range []string{"servers", "identities"} {
		servers, _ := community[key].([]M)
		for _, server := range servers {
			admin := managers[number(server["manager"])]
			if admin == nil {
				continue
			}
			impact, ok := admin["removalImpact"].(M)
			if !ok {
				impact = M{}
				admin["removalImpact"] = impact
			}
			labels, _ := impact["labels"].([]string)
			impact["labels"] = append(labels, str(server, "label"))
			impact["readers"] = number(impact["readers"]) + number(server["readers"])
		}
	}
}
