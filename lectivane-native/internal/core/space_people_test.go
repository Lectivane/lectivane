package core

import (
	"strings"
	"testing"
)

func TestSpaceSponsorshipForms(t *testing.T) {
	a := communityApp(t)
	const path = "forms/space/"
	call(t, a, "Alice", path+"assign/4", nil, 403)
	call(t, a, "Admin", path+"assign/2", nil, 404)
	call(t, a, "Alice", path+"accept-reader/4", nil, 404)
	r := call(t, a, "Admin", path+"assign/4", nil, 200)
	if r["title"] != "Local" || !strings.Contains(str(r, "html"), "Alice") || strings.Contains(str(r, "html"), "Lecteur") {
		t.Fatal("unexpected recipient list")
	}
	call(t, a, "Admin", "community/sponsor", M{"action": "assign", "manager": 2, "user": 4}, 200)
	call(t, a, "Alice", path+"accept-reader/4", nil, 200)
	call(t, a, "Admin", "forms/space/accept-reader/4", nil, 403)
	call(t, a, "Alice", "community/sponsor", M{"action": "accept", "user": 4}, 200)
	call(t, a, "Alice", path+"accept-reader/4", nil, 403)
	call(t, a, "Alice", path+"decline-reader/4", nil, 200)
}

func TestSpaceServerForms(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	const id = "komga-abcdef123456"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(a.exec(ctx, `INSERT INTO community_servers(id,provider,label,manager,url,approved) VALUES(?,'komga','Club <BD>',2,'https://library.invalid',1)`, id))
	must(a.put(ctx, id, M{"enabled": true, "url": "https://library.invalid", "allowLogin": true}))
	get := func(who, op string, status int) string {
		t.Helper()
		return str(call(t, a, who, "forms/space/"+op+"/"+id, nil, status), "html")
	}
	for _, who := range []string{"Admin", "Lecteur"} {
		get(who, "personal", 403)
		get(who, "handoff", 403)
	}
	html := get("Alice", "personal", 200)
	for _, want := range []string{"Lectivane · Alice", "Club &lt;BD&gt;", "Identifiant Komga", "Mot de passe Komga", "https://library.invalid", "cmPersonalHint"} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(html, "cm-receive") {
		t.Fatal("no copy authorization")
	}
	must(a.exec(ctx, "UPDATE community_servers SET receive=1 WHERE id=?", id))
	if !strings.Contains(get("Alice", "personal", 200), "cm-receive") {
		t.Fatal("missing destination")
	}
	must(a.exec(ctx, "INSERT INTO manager_links(server,manager,base,subject,login) VALUES(?,2,'https://library.invalid','10','Lou <A>')", id))
	html = get("Alice", "personal", 200)
	if !strings.Contains(html, "cm-unlink") || !strings.Contains(html, "Lou &lt;A&gt;") || strings.Contains(html, `type="password"`) {
		t.Fatal("unlink fields")
	}
	links := asList(obj(call(t, a, "Alice", "state?forms=lazy", nil, 200)["community"])["links"])
	if len(links) != 1 || obj(links[0])["server"] != id || obj(links[0])["login"] != nil {
		t.Fatal("link disclosed in list")
	}
	recipients := get("Alice", "handoff", 200)
	if !strings.Contains(recipients, "Admin") || strings.Contains(recipients, "Alice") {
		t.Fatal("successors")
	}
	get("Admin", "take", 403)
	must(a.exec(ctx, "INSERT INTO manager_handoffs(server,recipient,revision) SELECT id,1,revision FROM community_servers WHERE id=?", id))
	get("Admin", "take", 200)
	get("Alice", "take", 403)
	get("Alice", "undo-transfer", 200)
	must(a.exec(ctx, "UPDATE community_servers SET revision=revision+1 WHERE id=?", id))
	get("Admin", "take", 403)
	get("Alice", "undo-transfer", 403)
	must(a.exec(ctx, "UPDATE community_servers SET retired=1 WHERE id=?", id))
	get("Alice", "personal", 403)
}
