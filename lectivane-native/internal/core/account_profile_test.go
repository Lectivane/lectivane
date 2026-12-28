package core

import (
	"strings"
	"testing"
)

func TestAccountFormPrivacy(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	sponsorReader(t, a, 4)
	if err := a.exec(ctx, `INSERT OR REPLACE INTO recipients(user_id,address,device,automatic) VALUES(2,'private@example.invalid','private@kindle.com',1),(4,'shared@example.invalid','',0)`); err != nil {
		t.Fatal(err)
	}
	get := func(who, id string) string { return str(call(t, a, who, "forms/account/"+id, nil, 200), "profile") }
	private := get("Admin", "2")
	if strings.Contains(private, "private@") || strings.Contains(private, "editUser") || !strings.Contains(private, "cm-demote") {
		t.Fatal("private account")
	}
	reader := get("Alice", "4")
	if strings.Contains(reader, "shared@") || strings.Contains(reader, "recipient") || strings.Contains(reader, "editUser") || strings.Contains(reader, "cm-promote") || !strings.Contains(reader, `name="enabled"`) {
		t.Fatal("scoped reader")
	}
	local := get("Admin", "4")
	if !strings.Contains(local, "shared@example.invalid") || !strings.Contains(local, "editUser") || !strings.Contains(local, "cm-promote") {
		t.Fatal("local reader")
	}
	self := get("Admin", "1")
	if strings.Contains(self, "editUser") || strings.Contains(self, `name="enabled"`) || !strings.Contains(self, `data-action="profile"`) {
		t.Fatal("self")
	}
}

func TestAccountLibraryFields(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(a.exec(ctx, `UPDATE users SET name='Pat & Lou' WHERE id=2`))
	must(a.exec(ctx, `INSERT INTO community_servers(id,provider,label,manager,url,approved,receive) VALUES
 ('bookorbit-000000000001','bookorbit','Mon <club>',2,'https://library.invalid',1,1),
 ('opds-000000000002','opds','Archives',2,'https://archives.invalid',1,0),
 ('komga-000000000003','komga','En attente',2,'https://other.invalid',0,0),
 ('kavita-000000000004','kavita','Voisins',3,'https://else.invalid',1,1)`))
	result := call(t, a, "Admin", "forms/account/2", nil, 200)
	view := str(result, "libraries")
	for _, want := range []string{"Autoriser Pat &amp; Lou à copier des livres de Lectivane dans Mon &lt;club&gt;", `name="receive-bookorbit-000000000001" checked`, `data-open="deposit"`, "À importer", "Les livres déjà copiés resteront en place", "Import indisponible", "En attente de validation"} {
		if !strings.Contains(view, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, bad := range []string{"receive-opds", "receive-komga", "Voisins", "<club>", "https://"} {
		if strings.Contains(view, bad) {
			t.Fatal("invalid library control", bad)
		}
	}
	if len(asList(result["libraryRows"])) != 3 {
		t.Fatal("expected scoped revisions")
	}
}
