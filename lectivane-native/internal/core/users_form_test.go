package core

import (
	"strings"
	"testing"
)

func TestDirectoryOnDemand(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	if err := a.exec(ctx, `INSERT OR REPLACE INTO recipients(user_id,address,device,automatic) VALUES(2,'private@example.invalid','secret@kindle.com',1),(4,'shared@example.invalid','device@kindle.com',0)`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Alice", "Lecteur"} {
		call(t, a, name, "forms/users", nil, 403)
	}
	full := call(t, a, "Admin", "state?forms=lazy", nil, 200)
	small := call(t, a, "Admin", "state?forms=lazy&directory=lazy", nil, 200)
	if full["users"] == nil || small["users"] != nil || small["directoryOrigins"] != nil || small["activeAccount"] != nil {
		t.Fatal("unexpected directory in compact state or missing legacy list")
	}
	if number(obj(full["dashboard"])["accounts"]) != number(obj(small["dashboard"])["accounts"]) || number(obj(small["dashboard"])["accounts"]) == 0 {
		t.Fatal("incorrect active account total")
	}
	legacy := call(t, a, "Admin", "state?forms=lazy&communityVersion=", nil, 200)
	lean := call(t, a, "Admin", "state?forms=lazy&communityVersion=&directory=lazy", nil, 200)
	if str(obj(legacy["communityHTML"]), "team") != str(obj(lean["communityHTML"]), "team") || lean["canPromote"] != nil {
		t.Fatal("promotion changed with a deferred directory")
	}
	list := call(t, a, "Admin", "forms/users", nil, 200)
	if len(asList(list["directoryOrigins"])) == 0 || len(asList(list["users"])) != len(asList(full["users"])) {
		t.Fatal("directory size")
	}
	version := str(list, "version")
	cached := "forms/users?version=" + version
	if version == "" || call(t, a, "Admin", cached, nil, 200)["users"] != nil {
		t.Fatal("unchanged directory not reused")
	}
	call(t, a, "Alice", cached, nil, 403)
	if err := a.exec(ctx, `UPDATE users SET enabled=0 WHERE id=4`); err != nil {
		t.Fatal(err)
	}
	if call(t, a, "Admin", cached, nil, 200)["users"] == nil {
		t.Fatal("stale directory after update")
	}
	if err := a.exec(ctx, `UPDATE users SET enabled=1 WHERE id=4`); err != nil {
		t.Fatal(err)
	}
	for _, item := range asList(list["users"]) {
		row := obj(item)
		if row["device"] != nil || row["privateMail"] != nil || row["roleAction"] != nil || strings.Contains(str(row, "address"), "private@") {
			t.Fatal("unexpected mail or management field")
		}
		if number(row["id"]) == 4 && str(row, "address") != "shared@example.invalid" {
			t.Fatal("missing visible address")
		}
	}
	check := call(t, a, "Admin", "state?forms=lazy&directory=lazy&activeAccount=2", nil, 200)
	active := obj(check["activeAccount"])
	if number(active["id"]) != 2 || active["address"] != nil || active["directoryRole"] != "manager" {
		t.Fatal("active account")
	}
	for _, name := range []string{"Alice", "Lecteur"} {
		scoped := call(t, a, name, "state?forms=lazy&directory=lazy&activeAccount=2", nil, 200)
		if scoped["activeAccount"] != nil {
			t.Fatal("access to another account")
		}
	}
}

func TestDirectoryDeliveryPrivacy(t *testing.T) {
	c := requestControls{viewer: user{ID: 1, Admin: 1}, mail: M{"linkBase": "https://books.example.org", "formats": []string{"book"}, "maxMB": 1, "enabled": true}}
	for _, test := range []struct {
		address       string
		private, link bool
		size          int64
	}{
		{"a@example.org", true, false, 1048577}, {"a@example.org", false, true, 1048577}, {"a@kindle.com", false, false, 1048577}, {"a@example.org", false, false, 1048576},
	} {
		r := M{"recipientAddress": test.address, "privateRecipient": test.private, "hasRecipient": true, "recipientDevice": "d@kindle.com", "canMail": true, "filename": "local.epub", "format": "book", "bytes": test.size, "status": "done"}
		c.mailOptions(r)
		if yes(r["recipientMailLink"]) != test.link || r["privateRecipient"] != nil || r["recipientAddress"] != nil || r["recipientDevice"] != nil {
			t.Fatal("incorrect mail capability")
		}
	}
}

func TestDirectoryEffectivePermissions(t *testing.T) {
	if displayPermission(M{"book": "auto"}, "bd", true) != "request" || displayPermission(M{"book": "auto"}, "manga", false) != "auto" || displayPermission(M{"book": "deny"}, "bd", true) != "deny" {
		t.Fatal("inconsistent fallback permissions")
	}
}

func TestDepositPreviewTypes(t *testing.T) {
	a := communityApp(t)
	sponsorReader(t, a, 4)
	if call(t, a, "Alice", "forms/account/4", nil, 200)["depositKinds"] != nil {
		t.Fatal("unexpected delegated deposit form")
	}
	kinds := obj(call(t, a, "Admin", "forms/account/4", nil, 200)["depositKinds"])
	if len(kinds) != len(depositExtensions) {
		t.Fatal("missing formats")
	}
	for _, ext := range depositExtensions {
		if encoded(kinds[ext]) != encoded(depositKinds(ext, nil)) {
			t.Fatalf("inconsistent format %s", ext)
		}
	}
}
