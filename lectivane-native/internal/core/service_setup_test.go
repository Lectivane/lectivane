package core

import (
	"strings"
	"testing"
)

func TestServiceSetupRoles(t *testing.T) {
	a := communityApp(t)
	for _, item := range defs.Services {
		id := str(item, "id")
		if id == "torrent" {
			continue
		}
		path := "forms/" + id
		call(t, a, "Alice", path, nil, 403)
		result := call(t, a, "Admin", path, nil, 200)
		doc := str(result, "html")
		if strings.Contains(doc, `name="allowLogin"`) != supportsLogin(id) || strings.Contains(doc, `name="syncMinutes"`) != libraryID(id) || !strings.Contains(doc, `data-form="service"`) {
			t.Fatal(id, "wrong configuration")
		}
		if supportsLogin(id) && (!strings.Contains(doc, "Utilisateurs → Importer des utilisateurs") || !strings.Contains(doc, `name="loginURL"`)) {
			t.Fatal(id, "login controls")
		}
		if id == "komga" && !strings.Contains(doc, "adresse e-mail") {
			t.Fatal("Komga login")
		}
		if id == "kavita" && !strings.Contains(doc, "data-library-picker") {
			t.Fatal("Kavita library restriction")
		}
	}
}

func TestServiceSetupSharing(t *testing.T) {
	a := communityApp(t)
	id := str(call(t, a, "Alice", "community/server", M{"provider": "grimmory", "label": "Maison", "url": "https://maison.example.org"}, 200), "id")
	path := "forms/" + id
	call(t, a, "Alice", path, nil, 403)
	call(t, a, "Admin", "community/access", M{"id": id, "manager": 2, "receive": true, "revision": 1}, 200)
	for _, who := range []string{"Admin", "Bob", "Lecteur"} {
		call(t, a, who, path, nil, 403)
	}
	sent := random()
	c := M{"password": sent, "username": "<abc>", "enabled": true, "allowLogin": true, "onlyImported": false}
	if err := a.put(t.Context(), id, c); err != nil {
		t.Fatal(err)
	}
	if err := a.exec(t.Context(), "UPDATE services SET sync_minutes=47 WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	doc := str(call(t, a, "Alice", path, nil, 200), "html")
	for _, want := range []string{"&lt;abc&gt;", "tous les lecteurs, locaux et importés", `name="scope" value="catalog" checked`, "Identifiant OPDS<input", "Mot de passe OPDS<input", `Télécharger directement <span class="cmRecommended">Recommandé</span>`, "Tous les comptes du serveur", "cliquez sur « Importer les lecteurs »", "n’importe aucun compte", `value="custom" selected`, `value="47" required`} {
		if !strings.Contains(doc, want) {
			t.Errorf("delegated panel missing %s", want)
		}
	}
	for _, bad := range []string{sent, "<abc>", `name="onlyImported"`, `name="loginURL"`} {
		if strings.Contains(doc, bad) {
			t.Fatal("unavailable field")
		}
	}
	if err := a.exec(t.Context(), "UPDATE community_servers SET retired=1 WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Alice", path, nil, 403)
}

func TestServiceSetupLogin(t *testing.T) {
	for _, id := range defs.Libraries {
		for _, invited := range []any{true, false, nil} {
			for _, owner := range []bool{true, false} {
				p := panel{lang: "fr"}
				c := M{"allowLogin": true, "onlyImported": invited, "loginURL": "https://autre.example.org", "enabled": true}
				p.sharedLibrary(id, c, owner)
				doc := p.String()
				if strings.Contains(doc, "loginURL") != (owner && supportsLogin(id)) {
					t.Fatalf("loginURL %s owner=%v", id, owner)
				}
				if !supportsLogin(id) {
					if strings.Contains(doc, "allowLogin") || strings.Contains(doc, `name="public"`) {
						t.Fatal(id, "catalogue only")
					}
					continue
				}
				if !strings.Contains(doc, "tous les lecteurs, locaux et importés") || !strings.Contains(doc, `name="scope" value="catalog" checked`) {
					t.Fatal(id, "sharing scope")
				}
				expected := "invited"
				if invited == false {
					expected = "all"
				}
				if owner {
					if strings.Count(doc, `name="onlyImported"`) != 2 || !strings.Contains(doc, `name="onlyImported" value="`+expected+`" checked`) || !strings.Contains(doc, "https://autre.example.org") || strings.Count(doc, `name="loginURL"`) != 1 {
						t.Fatal(id, expected)
					}
				} else if strings.Contains(doc, `name="onlyImported"`) || strings.Contains(doc, "autre.example.org") || strings.Contains(doc, "Tous les comptes du serveur") != (invited == false) {
					t.Fatal(id, "delegated login policy")
				}
				if strings.Contains(doc, "Identifiant OPDS<input") != among(id, "grimmory", "bookorbit") {
					t.Fatal(id, "OPDS")
				}
			}
		}
	}
}

func TestServiceSetupSchedule(t *testing.T) {
	a := testApp(t)
	for _, minutes := range []int{0, 47, 120} {
		if err := a.put(t.Context(), "kavita", M{}); err != nil {
			t.Fatal(err)
		}
		if err := a.exec(t.Context(), "UPDATE services SET sync_minutes=? WHERE id='kavita'", minutes); err != nil {
			t.Fatal(err)
		}
		doc := str(call(t, a, "Admin", "forms/kavita", nil, 200), "html")
		if !strings.Contains(doc, `value="`+text(minutes)+`" required`) && !strings.Contains(doc, `value="`+text(minutes)+`" selected`) {
			t.Fatal("missing saved interval", minutes)
		}
	}
	for _, test := range []struct {
		minutes any
		chosen  string
	}{{nil, "60"}, {0, "0"}, {15, "15"}, {47, "custom"}, {10080, "10080"}} {
		p := panel{lang: "fr"}
		p.syncOptions(M{"syncMinutes": test.minutes})
		if !strings.Contains(p.String(), `value="`+test.chosen+`" selected`) || strings.Count(p.String(), " selected") != 1 {
			t.Fatal(test.minutes)
		}
	}
}
