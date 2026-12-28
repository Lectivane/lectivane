package core

import (
	"strings"
	"testing"
)

func TestRoutingFormAccess(t *testing.T) {
	a := communityApp(t)
	for _, op := range []string{"forms/classification", "forms/destination/grimmory", "forms/simulate"} {
		call(t, a, "", op, nil, 401)
		for _, who := range []string{"Alice", "Bob", "Lecteur"} {
			call(t, a, who, op, nil, 403)
		}
	}
	call(t, a, "Admin", "forms/destination/opds", nil, 404)
	call(t, a, "Admin", "forms/destination/kavita-0123456789ab", nil, 404)
	doc := str(call(t, a, "Admin", "forms/classification", nil, 200), "html")
	if strings.Contains(doc, `name="autoClassify" checked`) || !strings.Contains(doc, `name="cbz"`) {
		t.Fatal("classification defaults")
	}
}

func TestRoutingFormDestinations(t *testing.T) {
	a := testApp(t)
	credential := random()
	for _, id := range defs.Targets {
		if err := a.put(t.Context(), id, M{"enabled": true, "url": "https://test.invalid", "username": "Alice", "key": credential, "shelfTypes": M{"1": M{"name": "<Test>"}}}); err != nil {
			t.Fatal(err)
		}
		if err := a.put(t.Context(), "send"+id, M{"password": credential, "username": "<Alice>", "template": "<title>"}); err != nil {
			t.Fatal(err)
		}
		r := call(t, a, "Admin", "forms/destination/"+id, nil, 200)
		doc := str(r, "html")
		if strings.Contains(encoded(r), credential) || strings.Count(doc, "<form ") != 1 || strings.Count(doc, `type="submit"`) != 1 {
			t.Fatalf("invalid destination %s", id)
		}
		for _, name := range []string{"Classer automatiquement", "Importer les téléchargements", "Simuler avant d’enregistrer", `id="importRoutes"`, "&lt;title&gt;"} {
			if !strings.Contains(doc, name) {
				t.Error(id, "missing", name)
			}
		}
		folderOnly := among(id, "kavita", "komga", "audiobookshelf", "jellyfin")
		if strings.Contains(doc, `name="password"`) == folderOnly || strings.Contains(doc, `name="username"`) != (id == "grimmory" || id == "calibre") {
			t.Error(id, "credentials")
		}
		if id == "grimmory" && (!strings.Contains(doc, "Adresse de Grimmory pour les imports") || !strings.Contains(doc, "adresse directe") || !strings.Contains(doc, "&lt;Alice&gt;")) {
			t.Error("Grimmory hints")
		}
		if strings.Contains(doc, "Classement des titres déjà en bibliothèque") != among(id, "grimmory", "bookorbit", "komga", "kavita", "jellyfin") {
			t.Error("shelves", id)
		}
	}
}

func TestRoutingFormSimulation(t *testing.T) {
	a := testApp(t)
	doc := str(call(t, a, "Admin", "forms/simulate", nil, 200), "html")
	if strings.Count(doc, `data-action="simulateExample"`) != 5 || !strings.Contains(doc, `name="user"`) || !strings.Contains(doc, `name="source"`) {
		t.Fatal("simulation controls")
	}
	in := M{"user": 2, "filename": "Roman.epub", "genre": "Roman", "source": "web"}
	plain := call(t, a, "Admin", "routing/preview", in, 200)
	if plain["html"] != nil || plain["kind"] == nil {
		t.Fatal("legacy preview")
	}
	in["render"] = true
	preview := call(t, a, "Admin", "routing/preview", in, 200)
	if !strings.Contains(str(preview, "html"), "Simulation locale.") || len(preview) != 1 {
		t.Fatal("view only")
	}
	p := panel{lang: "fr"}
	p.simulationResult(M{"kind": "review", "mode": "request", "reason": "cbz"}, 1, false)
	if !strings.Contains(p.String(), "confirmer par un administrateur") || strings.Contains(p.String(), "Après téléchargement") {
		t.Fatal("review requires classification")
	}
	draft := panel{lang: "fr"}
	draft.simulationResult(M{"kind": "bd", "mode": "auto", "reason": "label", "targets": []M{{"label": "<admin>", "path": "</h4>", "approval": true}}}, 1, true)
	if !strings.Contains(draft.String(), "&lt;admin&gt;") || strings.Contains(draft.String(), "<admin>") || !strings.Contains(draft.String(), "sur accord") || strings.Contains(draft.String(), "data-action=") {
		t.Fatal("unsafe or unexpected draft controls")
	}
}
