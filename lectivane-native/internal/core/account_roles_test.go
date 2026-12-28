package core

import (
	"strings"
	"testing"
)

func TestAccountCreationFields(t *testing.T) {
	for _, community := range []bool{false, true} {
		a := testApp(t)
		if community {
			a = communityApp(t)
		}
		res := call(t, a, "Admin", "forms/account/new", nil, 200)
		html := str(res, "html")
		if !strings.Contains(html, `value="reader" checked`) || !strings.Contains(html, `name="accountRole" value="manager"`) {
			t.Fatal("role selection")
		}
		for _, kind := range []string{"book", "audio", "manga", "bd"} {
			if !strings.Contains(html, `name="`+kind+`Rule" value="request" checked`) {
				t.Fatal(kind)
			}
		}
		if strings.Contains(html, "mode-auto") == community || strings.Contains(html, "data-manager-quota") != community {
			t.Fatal("community mode")
		}
		call(t, a, "Alice", "forms/account/new", nil, 403)
	}
}

func TestAccountGrantFields(t *testing.T) {
	a := communityApp(t)
	sponsorReader(t, a, 4)
	if err := a.exec(t.Context(), `INSERT INTO deposit_grants(user_id,extensions) VALUES(4,'["epub"]')`); err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{"Admin", "Alice"} {
		form := call(t, a, who, "forms/account/4", nil, 200)
		if form["administration"] != nil {
			t.Fatal("reader has administration")
		}
		if who == "Alice" {
			if form["deposit"] != nil {
				t.Fatal("manager cannot grant")
			}
			continue
		}
		html := str(form, "deposit")
		if !strings.Contains(html, `value="epub" checked`) || strings.Contains(html, `value="pdf" checked`) || !strings.Contains(html, "Livres audio</legend>") || !strings.Contains(html, `value="m4b"`) {
			t.Fatal("wrong formats")
		}
	}
	if call(t, a, "Admin", "forms/account/1", nil, 200)["deposit"] != nil {
		t.Fatal("no grant to owner")
	}
	role := call(t, a, "Admin", "forms/account/2", nil, 200)
	if strings.Contains(str(role, "deposit"), " checked") || !strings.Contains(str(role, "administration"), "directLibraryAdd") {
		t.Fatal("new manager rights")
	}
}

func TestAccountChangeRoleForms(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	const path = "forms/role/"
	for _, who := range []string{"Alice", "Lecteur"} {
		call(t, a, who, path+"demote/2", nil, 403)
		call(t, a, who, path+"promote/4", nil, 403)
	}
	call(t, a, "Admin", path+"demote/1", nil, 403)
	call(t, a, "Admin", path+"promote/2", nil, 403)
	picker := call(t, a, "Admin", path+"promote/all", nil, 200)
	if strings.Contains(str(picker, "html"), "Alice") || !strings.Contains(str(picker, "html"), "Local") {
		t.Fatal("ineligible account")
	}
	single := call(t, a, "Admin", path+"promote/4", nil, 200)
	if !strings.Contains(str(single, "title"), "Local") || strings.Contains(str(single, "html"), `name="user"`) {
		t.Fatal("single user")
	}
	get := func() string { return str(call(t, a, "Admin", path+"demote/2", nil, 200), "html") }
	if strings.Contains(get(), "confirmRemoval") {
		t.Fatal("empty manager")
	}
	if err := a.exec(ctx, `INSERT INTO community_servers(id,provider,label,manager,url,approved) VALUES('kavita-000000000001','kavita','<Club>',2,'https://library.invalid',1),('komga-000000000002','komga','Autre serveur',3,'https://other.invalid',1)`); err != nil {
		t.Fatal(err)
	}
	html := get()
	if !strings.Contains(html, "1 bibliothèque déconnectée") || !strings.Contains(html, "&lt;Club&gt;") || strings.Contains(html, "Autre serveur") || !strings.Contains(html, `name="confirmRemoval" required`) {
		t.Fatal("wrong role impact")
	}
	p := panel{lang: "fr"}
	p.roleImpact([]string{"Club"}, 3)
	if !strings.Contains(p.String(), `name="readers" value="3"`) || !strings.Contains(p.String(), "3 lecteurs importés") {
		t.Fatal("reader count")
	}
}
