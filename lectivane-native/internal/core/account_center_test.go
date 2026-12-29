package core

import (
	"strings"
	"testing"
)

func TestAccountCenterNavigationAndScenarios(t *testing.T) {
	a := communityApp(t)
	sponsorReader(t, a, 4)
	if err := a.exec(t.Context(), `INSERT INTO community_servers(id,provider,label,manager,url,approved,receive) VALUES
 ('bookorbit-000000000001','bookorbit','Mon <club>',2,'https://library.invalid',1,1),
 ('opds-000000000002','opds','Archives',2,'https://archives.invalid',1,0),
 ('komga-000000000003','komga','En attente',2,'https://other.invalid',0,0),
 ('kavita-000000000004','kavita','Voisins',3,'https://else.invalid',1,1)`); err != nil {
		t.Fatal(err)
	}
	get := func(who, id string) string {
		t.Helper()
		fields := call(t, a, who, "forms/account/"+id+"?view=center", nil, 200)
		if fields["profile"] != nil || fields["libraries"] != nil {
			t.Fatal("duplicate profile or server payload")
		}
		return str(fields, "html")
	}
	owner := get("Admin", "2")
	for _, tab := range []string{"home", "profile", "requests", "deposit", "libraries", "admin"} {
		if strings.Count(owner, `aria-controls="ac-`+tab+`"`) != 1 || strings.Count(owner, `id="ac-`+tab+`"`) != 1 {
			t.Fatal("missing or duplicate panel", tab)
		}
	}
	for _, want := range []string{`data-action="simulate"`, `value="lib-bookorbit-000000000001"`, "Mon &lt;club&gt;", `value="ext-epub"`, `role="status"`} {
		if !strings.Contains(owner, want) {
			t.Error("missing", want)
		}
	}
	for _, deny := range []string{"Mon <club>", "lib-kavita-", "lib-opds-", "lib-komga-"} {
		if strings.Contains(owner, deny) {
			t.Error("unexpected", deny)
		}
	}
	scoped := get("Alice", "4")
	if !strings.Contains(scoped, `data-pane="test"`) || !strings.Contains(scoped, `value="shelf"`) {
		t.Fatal("missing reader scenarios")
	}
	for _, deny := range []string{`data-pane="admin"`, `data-action="simulate"`, `data-pane="libraries"`, `value="ext-`, `value="lib-`, `data-pane="deposit"`} {
		if strings.Contains(scoped, deny) {
			t.Error("manager received", deny)
		}
	}
	call(t, a, "Alice", "forms/account/3?view=center", nil, 403)
}
