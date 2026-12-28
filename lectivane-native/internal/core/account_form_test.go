package core

import (
	"strings"
	"testing"
)

func TestAccountFormAccess(t *testing.T) {
	a := communityApp(t)
	const path = "forms/account/"
	call(t, a, "Lecteur", path+"4", nil, 403)
	call(t, a, "Alice", path+"4", nil, 403)
	call(t, a, "Alice", path+"2", nil, 403)
	call(t, a, "Admin", path+"0", nil, 403)
	sponsorReader(t, a, 4)
	for _, who := range []string{"Alice", "Admin"} {
		html := str(call(t, a, who, path+"4", nil, 200), "html")
		for _, want := range []string{`name="shelf" checked`, `name="book" value="request" checked`, `name="delivery"`, `data-source-effect`} {
			if !strings.Contains(html, want) {
				t.Errorf("missing %s", want)
			}
		}
		for _, bad := range []string{"mode-auto", "distantResults"} {
			if strings.Contains(html, bad) {
				t.Errorf("unexpected %s", bad)
			}
		}
	}
	call(t, a, "Alice", "community/sponsor", M{"action": "decline", "user": 4}, 200)
	call(t, a, "Alice", path+"4", nil, 403)
	own := str(call(t, a, "Admin", path+"1", nil, 200), "html")
	if strings.Contains(own, "distantResults") || !strings.Contains(own, "mode-auto") {
		t.Fatal("owner permissions")
	}
	call(t, a, "Admin", "community/resources", M{"action": "delegate", "manager": 2}, 200)
	advanced := str(call(t, a, "Admin", path+"2", nil, 200), "html")
	if !strings.Contains(advanced, "distantResults") || !strings.Contains(advanced, "mode-auto") {
		t.Fatal("advanced permissions")
	}
}

func TestAccountPolicyFields(t *testing.T) {
	for _, mode := range []string{"confirm", "allow"} {
		p := panel{lang: "fr"}
		rules := M{"shelf": false, "book": "deny", "audio": "auto", "manga": "request", "usenet": "deny", "torrent": "deny", "distantResults": mode, "irc": "direct"}
		p.policyFields(M{"id": 2, "daily": 20}, rules, false)
		body := p.String()
		for _, want := range []string{`class="sourceReview" hidden`, `value="` + mode + `" selected`, `name="book" value="deny" checked`, `name="manga" value="request" checked`, `name="bd" value="deny" checked`, `name="audio" value="auto" checked`, `name="irc" value="direct" checked`} {
			if !strings.Contains(body, want) {
				t.Errorf("missing %q", want)
			}
		}
		if strings.Contains(body, `name="shelf" checked`) {
			t.Fatal("disabled shelf")
		}
		rules["usenet"] = "request"
		other := panel{lang: "fr"}
		other.policyFields(M{"id": 2}, rules, false)
		if strings.Contains(other.String(), `class="sourceReview" hidden`) {
			t.Fatal("review hidden despite usenet")
		}
	}
}

func TestAccountFormDestinations(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const id = "kavita-000000000001"
	for i, label := range []string{"Kavita <Nord>", "Sud", "En attente", "Sans réception", "Autre groupe"} {
		manager := 2
		if i == 4 {
			manager = 3
		}
		must(a.exec(ctx, `INSERT INTO community_servers(id,provider,label,manager,url,approved,receive) VALUES(?,'kavita',?,?,?,?,?)`, "kavita-00000000000"+text(i+1), label, manager, "https://library"+text(i)+".invalid", i != 2, i != 3))
	}
	must(a.put(ctx, "send"+id, M{"enabled": true}))
	sponsorReader(t, a, 4)
	show := func(who, selection string) string {
		must(a.exec(ctx, `INSERT OR REPLACE INTO policies(user_id,rules,daily) VALUES(4,?,1)`, encoded(M{"delivery": selection})))
		return str(call(t, a, who, "forms/account/4", nil, 200), "html")
	}
	view := show("Alice", id)
	if !strings.Contains(view, `value="`+id+`" data-mode="single" selected>Kavita &lt;Nord&gt; · Alice`) || !strings.Contains(view, "Sud") {
		t.Fatal("shared choices")
	}
	for _, bad := range []string{"<Nord>", "Autre groupe", "Sans réception", "En attente"} {
		if strings.Contains(view, bad) {
			t.Fatal("unexpected option", bad)
		}
	}
	if !strings.Contains(show("Admin", "kavita"), `value="kavita" data-mode="inactive" selected`) {
		t.Fatal("inactive destination")
	}
	must(a.exec(ctx, "UPDATE community_servers SET receive=0 WHERE id=?", id))
	old := show("Alice", id)
	if !strings.Contains(old, `value="`+id+`" data-mode="missing" selected`) || strings.Contains(old, "&lt;Nord&gt;") {
		t.Fatal("missing destination")
	}
}
