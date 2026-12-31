package core

import "testing"

func TestAccountRightsTransaction(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	sponsorReader(t, a, 4)
	const op = "account-rights"
	policy := M{"daily": 8, "shelf": false, "bd": "deny", "delivery": "none"}
	call(t, a, "Local", op, M{"user": 4, "policy": policy}, 403)
	call(t, a, "Alice", op, M{"user": 5, "policy": policy}, 403)
	call(t, a, "Bob", op, M{"user": 4, "enabled": false}, 403)
	call(t, a, "Admin", op, M{"user": 1, "enabled": false}, 403)
	for _, key := range []string{"extensions", "recipient", "administration", "libraries"} {
		extra := M{"extensions": []string{"pdf"}, "recipient": M{"address": "test@example.org"}, "administration": M{"quota": 3}, "libraries": []M{{"id": "kavita-0123456789ab", "revision": 1, "receive": true}}}
		call(t, a, "Alice", op, M{"user": 4, "policy": policy, key: extra[key]}, 403)
	}
	call(t, a, "Admin", op, M{"user": 2, "recipient": M{"address": "private@example.org"}}, 403)
	call(t, a, "Admin", op, M{"user": 4, "role": "manager"}, 400)
	call(t, a, "Admin", op, M{"user": 5, "policy": M{"book": "deny"}}, 200)
	if rules := obj(a.policy(5)["rules"]); permission(rules, "bd") != "request" || permission(rules, "manga") != "request" {
		t.Fatal("editing books also changed inherited categories")
	}
	before := encoded(a.policy(4))
	call(t, a, "Admin", op, M{"user": 4, "policy": policy, "extensions": []string{"epub", "pdf"}, "recipient": M{"address": "incorrect"}}, 400)
	var grants int
	if err := a.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM deposit_grants WHERE user_id=4").Scan(&grants); err != nil || grants != 0 || encoded(a.policy(4)) != before {
		t.Fatal("partial changes after invalid recipient", err)
	}
	call(t, a, "Admin", op, M{"user": 4, "policy": policy, "extensions": []string{"epub", "pdf"}, "recipient": M{"address": "test@example.org", "automatic": true}}, 200)
	if p := a.policy(4); number(p["daily"]) != 8 || obj(p["rules"])["shelf"] != false || str(a.recipient(4), "address") != "test@example.org" {
		t.Fatal("owner changes not saved")
	}
	call(t, a, "Alice", op, M{"user": 4, "policy": M{"daily": 12}, "enabled": false}, 200)
	var enabled bool
	if err := a.db.QueryRowContext(ctx, "SELECT enabled FROM users WHERE id=4").Scan(&enabled); err != nil || enabled || number(a.policy(4)["daily"]) != 12 || str(obj(a.policy(4)["rules"]), "bd") != "deny" {
		t.Fatal("scoped reader changes", err)
	}
	call(t, a, "Alice", op, M{"user": 4, "enabled": true}, 200)
}

func TestAccountRightsLibraries(t *testing.T) {
	a := communityApp(t)
	sponsorReader(t, a, 4)
	const op = "account-rights"
	lib := str(call(t, a, "Alice", "community/server", M{"provider": "kavita", "label": "Chez Alice", "url": "https://kavita.test"}, 200), "id")
	change := M{"id": lib, "revision": 1, "receive": true}
	admin := M{"quota": 4, "directLibraryAdd": true, "localIssues": true}
	call(t, a, "Admin", op, M{"user": 2, "libraries": []M{change}}, 403)
	call(t, a, "Admin", "community/access", M{"id": lib, "revision": 1, "manager": 2, "receive": true}, 200)
	call(t, a, "Admin", op, M{"user": 2, "administration": admin, "libraries": []M{change}}, 409)
	var quota int
	if e := a.db.QueryRow("SELECT quota FROM community_managers WHERE user_id=2").Scan(&quota); e != nil || quota != 2 {
		t.Fatal("stale server revision must also roll back manager settings", e)
	}
	change["revision"], change["receive"] = 2, false
	call(t, a, "Admin", op, M{"user": 3, "libraries": []M{change}}, 403)
	call(t, a, "Admin", op, M{"user": 2, "administration": admin, "libraries": []M{change}}, 200)
	var ok bool
	if e := a.db.QueryRow("SELECT quota=4 AND local_issues=1 AND direct_library_add=1 AND receive=0 FROM community_managers JOIN community_servers ON user_id=manager WHERE id=?", lib).Scan(&ok); e != nil || !ok {
		t.Fatal("library or manager settings missing", e)
	}
	call(t, a, "Alice", op, M{"user": 4, "policy": M{"delivery": lib}}, 403)
}
