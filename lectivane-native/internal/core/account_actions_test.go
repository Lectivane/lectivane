package core

import (
	"strings"
	"testing"
)

func TestAccountSelfRemovalHints(t *testing.T) {
	a := &App{}
	a.ownerID.Store(1)
	linked, managed := 0, 1
	for _, tc := range []struct {
		account user
		reason  string
	}{
		{user{ID: 1, Admin: 1}, "propriétaire"},
		{user{ID: 2, Role: "manager"}, ""},
		{user{ID: 3, Proxy: true}, "administrateur"},
		{user{ID: 4, Library: "grimmory"}, "administrateur"},
		{user{ID: 5, Managed: &managed}, "administrateur"},
		{user{ID: 6, Managed: &linked, OIDC: 1}, "reconnectez-vous"},
		{user{ID: 7, Managed: &linked}, ""},
	} {
		result := M{}
		a.accountActions(tc.account, result)
		hint := obj(result["accountRemoval"])
		if !strings.Contains(str(hint, "reason"), tc.reason) || yes(hint["allowed"]) != (tc.reason == "") {
			t.Fatal("account", tc.account.ID, hint)
		}
	}
	a.ownerID.Store(0)
	admin := user{ID: 1, Admin: 1}
	users := []M{{"id": 1, "admin": 1, "enabled": 1}, {"id": 2, "admin": 1}, {"id": 3, "admin": 1, "enabled": 1, "oidcManaged": 1},
		{"id": 4, "admin": 1, "enabled": 1, "libraryProvider": "kavita"}}
	if !strings.Contains(a.removalReason(admin, users), "dernier administrateur") {
		t.Fatal("last local administrator")
	}
	users[1]["enabled"] = 1
	if a.removalReason(admin, users) != "" {
		t.Fatal("second local administrator not recognized")
	}
}

func TestAccountDirectoryEligibility(t *testing.T) {
	a := &App{}
	a.ownerID.Store(1)
	users := []M{{"id": 1}, {"id": 2, "enabled": 0}, {"id": 3, "enabled": 1, "oidcManaged": 0}, {"id": 4, "enabled": 1, "oidcManaged": 1}, {"id": 5, "enabled": 0}}
	admin := M{"id": 2}
	state := M{"users": users, "community": M{"admins": []M{admin}, "resources": []M{{"id": 2, "delegated": 1}},
		"servers":    []M{{"manager": 2, "label": "Kavita", "readers": 3}, {"manager": 1, "label": "Autre", "readers": 9}},
		"identities": []M{{"manager": 2, "label": "Plex", "readers": 1}}}}
	a.accountActions(user{ID: 1, Admin: 1, Role: "owner"}, state)
	for i, action := range []string{"", "demote", "promote", "", ""} {
		if str(users[i], "roleAction") != action {
			t.Fatal("wrong role change", i)
		}
	}
	impact := obj(admin["removalImpact"])
	if encoded(impact["labels"]) != `["Kavita","Plex"]` || number(impact["readers"]) != 4 || yes(users[1]["requestOnly"]) {
		t.Fatal("incorrect impact or delegated service")
	}
}

func TestAccountActionsInDirectory(t *testing.T) {
	a := communityApp(t)
	id := registerMock(t, a, "Alice", mockReadingServer(t, "a").URL, "a", 2, true)
	if err := a.exec(t.Context(), "INSERT INTO library_accounts VALUES(5,?,'url','u','Lou')", id); err != nil {
		t.Fatal(err)
	}
	users := map[int64]M{}
	state := call(t, a, "Admin", "state", nil, 200)
	for _, item := range asList(state["users"]) {
		row := obj(item)
		users[number(row["id"])] = row
	}
	if len(users) != 5 || users[1]["directoryRole"] != "owner" || users[1]["roleAction"] != nil || users[2]["roleAction"] != "demote" ||
		users[4]["roleAction"] != "promote" || !yes(users[4]["requestOnly"]) || users[5]["roleAction"] != nil {
		t.Fatal("account role or action mismatch")
	}
	admins := asList(obj(state["community"])["admins"])
	impact := obj(obj(admins[1])["removalImpact"])
	if len(asList(impact["labels"])) != 1 || number(impact["readers"]) != 1 {
		t.Fatal("incorrect loss of access")
	}
	manager := call(t, a, "Alice", "state", nil, 200)
	if strings.Contains(encoded(manager), "roleAction") || strings.Contains(encoded(manager), "removalImpact") {
		t.Fatal("owner controls visible to manager")
	}
	readers := asList(obj(manager["community"])["readers"])
	if len(readers) != 1 || !yes(obj(readers[0])["requestOnly"]) {
		t.Fatal("incorrect scope for imported reader")
	}
}
