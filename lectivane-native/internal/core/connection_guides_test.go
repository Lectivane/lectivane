package core

import (
	"encoding/json"
	"testing"
)

func TestConnectionGuidesState(t *testing.T) {
	a := communityApp(t)
	const query = "state?guideVersion="
	for _, who := range []string{"", "Lecteur"} {
		state := call(t, a, who, query, nil, 200)
		if state["connectionGuides"] != nil || state["guideVersion"] != nil {
			t.Fatal("unexpected configuration help", who)
		}
	}
	if call(t, a, "Admin", "state", nil, 200)["connectionGuides"] != nil {
		t.Fatal("guides should be opt-in")
	}
	state := call(t, a, "Admin", query, nil, 200)
	version := str(state, "guideVersion")
	guides := obj(state["connectionGuides"])
	if version == "" || obj(guides["services"])["smtp"] == nil {
		t.Fatal("missing instance help")
	}
	next := call(t, a, "Admin", query+version, nil, 200)
	if next["connectionGuides"] != nil || next["guideVersion"] != version {
		t.Fatal("unchanged guides sent twice")
	}

	manager := call(t, a, "Alice", query+version, nil, 200)
	guides = obj(manager["connectionGuides"])
	services := obj(guides["services"])
	if len(services) != 3 || services["torrent"] == nil || services["prowlarr"] == nil || services["transmission"] == nil ||
		obj(guides["libraries"])["kavita"] == nil || obj(guides["imports"])["bookorbit"] == nil {
		t.Fatal("manager guides must follow the role")
	}
	if str(manager, "guideVersion") == version || str(manager, "guideVersion") == "" {
		t.Fatal("shared version across roles")
	}

	call(t, a, "Admin", "interface/default", M{"language": "en"}, 200)
	en := call(t, a, "Admin", query+version, nil, 200)
	if str(en, "guideVersion") == version || en["connectionGuides"] == nil {
		t.Fatal("default language did not invalidate cache")
	}
	call(t, a, "Admin", "profile", M{"displayName": "Admin", "format": "book", "theme": "dark", "color": "ocean", "language": "fr", "interfaceLanguage": "fr"}, 200)
	override := call(t, a, "Admin", query+str(en, "guideVersion"), nil, 200)
	if str(override, "guideVersion") != version || override["connectionGuides"] == nil {
		t.Fatal("profile should take precedence over deployment language")
	}
}

func TestConnectionGuidesCatalogue(t *testing.T) {
	for _, lang := range []string{"fr", "en", "es", "it", "pt"} {
		data, err := buildConnectionGuides(lang, false)
		if err != nil {
			t.Fatal(err)
		}
		var g connectionGuides
		if err = json.Unmarshal(data, &g); err != nil {
			t.Fatal(err)
		}
		if got := g.Libraries["lectivane"].Docs; got != "https://lectivane.org/"+lang+"/documentation.html#service-lectivane" {
			t.Errorf("%s: unexpected Lectivane guide %q", lang, got)
		}
		for _, id := range defs.Libraries {
			if l := g.Libraries[id]; l.Summary == "" || l.Catalogue == "" || l.Credentials == "" || l.Files == "" || !guideLink(l.Docs) {
				t.Fatal(lang, id)
			}
		}
		for _, svc := range defs.Services {
			id := str(svc, "id")
			if g.Libraries[id].Name == "" && len(g.Services[id].Steps) == 0 {
				t.Fatal(lang, id)
			}
		}
		for _, dest := range defs.Destinations {
			id := str(dest, "id")
			if len(g.Imports[id].Steps) == 0 || g.Libraries[id].Directory == "" {
				t.Fatal(lang, id)
			}
		}
		title := "Obtenir une clé qBittorrent"
		if got := g.Services["torrent"].Title; got != interfaceText(lang, title) || lang != "fr" && got == title {
			t.Fatal("guide translation", lang)
		}
	}
}

func TestConnectionGuidesRejectUnsafeMarkup(t *testing.T) {
	for _, part := range []guidePart{{URL: "http://example.org"}, {URL: "https://user@example.org"}, {URL: "https:///"}, {Tag: "script"}, {Tag: "b", URL: "https://example.org"}} {
		g := serviceAdvice{Steps: [][]guidePart{{part}}}
		if err := g.translate("fr"); err == nil {
			t.Fatal(part)
		}
	}
}
