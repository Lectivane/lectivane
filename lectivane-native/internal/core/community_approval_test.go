package core

import "testing"

func TestCommunityLibraryApprovalIsPerManager(t *testing.T) {
	a := communityApp(t)
	set := M{"user": 2, "role": "manager", "expectedRole": "manager", "quota": 4, "directLibraryAdd": true}
	call(t, a, "Alice", "community/role", set, 403)
	call(t, a, "Admin", "community/role", combine(set, M{"directLibraryAdd": "true"}), 400)
	add := func(who, label string, expected bool) string {
		t.Helper()
		res := call(t, a, who, "community/server", M{"provider": "kavita", "label": label, "url": "https://" + label + ".test", "manager": 1, "receive": true, "approved": true, "directLibraryAdd": true}, 200)
		if res["approved"] != expected {
			t.Fatal(label, res)
		}
		return str(res, "id")
	}
	pending := add("Alice", "pending", false)
	call(t, a, "Admin", "community/role", set, 200)
	call(t, a, "Alice", "community/connection", M{"id": pending, "test": true}, 403)
	// Saving the quota from an older client must not reset authorization.
	delete(set, "directLibraryAdd")
	call(t, a, "Admin", "community/role", set, 200)
	admins := asList(obj(call(t, a, "Alice", "state", nil, 200)["community"])["admins"])
	if len(admins) != 1 || !yes(obj(admins[0])["directLibraryAdd"]) {
		t.Fatal(admins)
	}
	direct := add("Alice", "direct", true)
	add("Bob", "other", false)
	call(t, a, "Alice", "community/access", M{"id": direct, "receive": true}, 403)
	set["directLibraryAdd"] = false
	call(t, a, "Admin", "community/role", set, 200)
	add("Alice", "again", false)
	for id, approved := range map[string]bool{pending: false, direct: true} {
		var manager int
		var ok, receive bool
		if err := a.db.QueryRow("SELECT manager,approved,receive FROM community_servers WHERE id=?", id).Scan(&manager, &ok, &receive); err != nil || manager != 2 || ok != approved || receive {
			t.Fatal(err, manager, ok, receive)
		}
	}
}

func TestCommunityDirectoryFollowsCurrentManager(t *testing.T) {
	a := communityApp(t)
	srv := mockReadingServer(t, "a")
	id := registerMock(t, a, "Alice", srv.URL, "a", 2, false)
	a.cfg.Offline = false
	preview := M{"provider": id, "username": "manager", "password": "mock", "server": srv.URL}
	call(t, a, "Admin", "account-import/preview", preview, 403)
	p := call(t, a, "Alice", "account-import/preview", preview, 200)
	confirm := M{"token": p["token"], "keys": []int{0}}
	call(t, a, "Admin", "community/access", M{"id": id, "manager": 3, "revision": 2}, 403)
	call(t, a, "Alice", "community/space", M{"id": id, "action": "offer", "recipient": 3, "revision": 2}, 200)
	call(t, a, "Admin", "community/space", M{"id": id, "action": "accept", "revision": 2}, 403)
	call(t, a, "Bob", "community/space", M{"id": id, "action": "accept", "revision": 2}, 200)
	if a.on(id) || str(a.config(id), "password") != "" {
		t.Fatal("old secrets transferred")
	}
	call(t, a, "Bob", "community/connection", M{"id": id, "config": M{"enabled": true, "shareFiles": false, "allowLogin": true, "username": "reader", "password": "secreta", "syncMinutes": 0}}, 200)
	call(t, a, "Alice", "account-import/confirm", confirm, 403)
	call(t, a, "Alice", "account-import/preview", preview, 403)
	call(t, a, "Admin", "account-import/preview", preview, 403)
	var count int
	if err := a.db.QueryRow("SELECT count(*) FROM library_accounts WHERE provider=?", id).Scan(&count); err != nil || count != 0 {
		t.Fatal(err, count)
	}
	p = call(t, a, "Bob", "account-import/preview", preview, 200)
	call(t, a, "Bob", "account-import/confirm", M{"token": p["token"], "keys": []int{0}}, 200)
}

func TestCommunityLibraryApprovalAtCreation(t *testing.T) {
	a := communityApp(t)
	b := M{"name": "Bibliothecaire", "password": "Fixture-password-102", "admin": true, "managerQuota": 3, "directLibraryAdd": true}
	call(t, a, "Alice", "users", b, 403)
	call(t, a, "Admin", "users", b, 200)
	var id int
	if err := a.db.QueryRow("SELECT user_id FROM community_managers WHERE direct_library_add=1").Scan(&id); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Admin", "community/role", M{"user": id, "role": "reader", "expectedRole": "manager"}, 200)
	call(t, a, "Admin", "community/role", M{"user": id, "role": "manager", "quota": 1, "expectedRole": "reader"}, 200)
	if yes(call(t, a, "Bibliothecaire", "community/server", M{"provider": "komga", "label": "Komga", "url": "https://komga.test"}, 200)["approved"]) {
		t.Fatal("old grant survived demotion")
	}
}
