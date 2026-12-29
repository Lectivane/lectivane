package core

import "testing"

func TestMenuProjectionAndReuse(t *testing.T) {
	a := testApp(t)
	const path = "state?forms=lazy&policy=display&menuVersion="
	admin := call(t, a, "Admin", path, nil, 200)
	menu := obj(admin["menu"])
	version := str(admin, "menuVersion")
	assertTaskOutput(t, str(menu, "side"), `data-id="users"`, `data-id="queue"`, "/licence?lang=fr", "Mon étagère")
	assertTaskOutput(t, str(menu, "settings"), "Connexions", "Utilisateurs")
	if version == "" || call(t, a, "Admin", path+version, nil, 200)["menu"] != nil {
		t.Fatal("menu unnecessarily transferred again")
	}
	alice := call(t, a, "Alice", path+version, nil, 200)
	assertTaskOutput(t, str(obj(alice["menu"]), "side"), `!data-id="users"`, `!data-id="queue"`, "Mes demandes", "Mon étagère")
	assertTaskOutput(t, str(obj(alice["menu"]), "profile"), "Alice", "Connexion par proxy", "!changePass", "!Admin")
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	if call(t, a, "Alice", path+str(alice, "menuVersion"), nil, 200)["menu"] != nil {
		t.Fatal("live activity invalidated navigation")
	}
}

func TestMenuProfileSourcesAndRemoval(t *testing.T) {
	local := 0
	identity := user{ID: 5, Name: "<Alba>", Managed: &local}
	menu := func(u user, lang string) M {
		m := M{"kobo": M{"linked": true}, "accountRemoval": M{"allowed": false, "reason": "Compte <géré>"}, "loginProviders": []M{{"id": "kavita", "name": "Roman & BD"}}}
		if u.Role == "manager" {
			m["community"] = M{}
		}
		addNavigationMenu(m, u, profile{Display: "A & B"}, lang, "")
		return obj(m["menu"])
	}
	for _, lang := range []string{"fr", "en", "es", "it", "pt"} {
		result := menu(identity, lang)
		assertTaskOutput(t, str(result, "profile"), "Compte &lt;géré&gt;", "!closeAccount", "!<Alba>", "&lt;Alba&gt;", "A &amp; B", "linkAccount", "kobo-settings")
		assertTaskOutput(t, str(result, "side"), "/licence?lang="+lang)
	}
	identity.Role = "manager"
	identity.Library = "kavita"
	imported := menu(identity, "fr")
	assertTaskOutput(t, str(imported, "profile"), "Roman &amp; BD", "!changePass", "!linkAccount")
	assertTaskOutput(t, str(imported, "side"), `data-id="imports"`, `!data-id="admin"`)
	identity.Library = ""
	identity.OIDC = 1
	assertTaskOutput(t, str(menu(identity, "fr"), "profile"), "Session OpenID Connect", "!linkAccount", "!changePass")
	identity.Proxy = true
	assertTaskOutput(t, str(menu(identity, "fr"), "profile"), "Connexion par proxy", "!logout", "!changePass", "!security", "personalMail")
	m := M{"accountRemoval": M{"allowed": true}}
	addNavigationMenu(m, user{ID: 2, Name: "Lou"}, profile{}, "fr", "")
	assertTaskOutput(t, str(obj(m["menu"]), "profile"), `data-action="closeAccount"`, "Modifier le mot de passe", "Double authentification")
	guest := M{"setup": true}
	addNavigationMenu(guest, user{}, profile{}, "fr", "")
	if obj(guest["menu"])["profile"] != nil {
		t.Fatal("guest has a profile")
	}
	assertTaskOutput(t, str(obj(guest["menu"]), "settings"), "Créer le premier compte", "!Utilisateurs")
}
