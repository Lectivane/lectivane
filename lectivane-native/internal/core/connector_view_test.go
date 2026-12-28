package core

import (
	"strings"
	"testing"
)

func TestConnectorViewRefresh(t *testing.T) {
	a := communityApp(t)
	const path = "state?forms=lazy&connectorVersion="
	for _, who := range []string{"Alice", "Lecteur"} {
		if got := call(t, a, who, path, nil, 200); got["connectorVersion"] != nil || got["services"] != nil {
			t.Error("wrong role", who)
		}
	}
	old := call(t, a, "Admin", "state?connectorVersion=", nil, 200)
	if old["connectorVersion"] != nil || old["services"] == nil {
		t.Fatal("compatibility")
	}
	snap := call(t, a, "Admin", path, nil, 200)
	version := str(snap, "connectorVersion")
	if version == "" || len(asList(snap["destinations"])) != len(defs.Destinations) || len(asList(snap["services"])) != len(defs.Services) {
		t.Fatal("initial snapshot")
	}
	for _, value := range asList(snap["destinations"]) {
		d := obj(value)
		if str(d, "detail") == "" || len(asList(d["kinds"])) == 0 || d["routes"] != nil || d["password"] != nil {
			t.Error("invalid destination summary", d["id"])
		}
	}
	cached := call(t, a, "Admin", path+version, nil, 200)
	if cached["connectorVersion"] != version || cached["services"] != nil || cached["destinations"] != nil || cached["dashboard"] == nil {
		t.Fatal("connector cache miss")
	}
}

func TestConnectorViewChanges(t *testing.T) {
	u := user{ID: 1, Admin: 1}
	service := M{"id": "calibre", "inventory": 3}
	destination := M{"id": "calibre", "enabled": true, "mode": "upload", "password": "private", "formats": []string{"book"}}
	get := func(who user, lang, version string) M {
		root := M{"services": []M{service}, "destinations": []M{destination}}
		addConnectorView(root, who, lang, version)
		return root
	}
	current := get(u, "fr", "")
	if strings.Contains(encoded(current), "private") {
		t.Fatal("leaked credential")
	}
	stamp := str(current, "connectorVersion")
	destination["password"] = "changed"
	if get(u, "fr", stamp)["services"] != nil {
		t.Fatal("credential affects public signature")
	}
	if get(u, "en", stamp)["services"] == nil || get(user{ID: 2, Admin: 1}, "fr", stamp)["services"] == nil {
		t.Fatal("reused across session scope")
	}
	destination["mode"] = "folder"
	updated := get(u, "fr", stamp)
	if !strings.Contains(encoded(updated), "Calibre-Web Automated") {
		t.Fatal("changed route")
	}
	service["inventory"] = 4
	if get(u, "fr", str(updated, "connectorVersion"))["services"] == nil {
		t.Fatal("stale inventory")
	}
}

func TestDestinationSummary(t *testing.T) {
	for _, d := range defs.Destinations {
		id := str(d, "id")
		if destinationHints[id] == "" {
			t.Error("missing hint", id)
		}
		for _, mode := range []string{"upload", "folder"} {
			if destinationMode(id, mode, "fr") == "" {
				t.Error("missing mode", id)
			}
		}
		kinds := destinationKinds(id)
		expected := 4
		if id == "audiobookshelf" {
			expected = 1
		} else if among(id, "kavita", "komga") {
			expected = 3
		}
		if len(kinds) != expected {
			t.Error("media choices", id)
		}
	}
	d := M{"id": "grimmory", "enabled": true, "mode": "upload", "pathLabel": "Livres", "formats": []string{"manga", "bd", "audio", "book"}}
	routes := M{"manga": M{"mode": "library", "pathLabel": "Manga <test>", "pathId": "77"}, "bd": M{"mode": "folder", "folder": "Bande dessinée"}, "audio": M{"mode": "library", "libraryId": "5"}}
	d["routes"] = routes
	paths := destinationSummary(d, "fr")["paths"].(map[string]string)
	for kind, want := range map[string]string{"book": "Livres", "bd": "Bande dessinée", "audio": "Bibliothèque 5", "manga": "Manga <test>"} {
		if paths[kind] != want {
			t.Error(kind, paths[kind])
		}
	}
	delete(obj(routes["audio"]), "libraryId")
	if routeLabel(d, "audio", "fr") != "Destination à choisir" {
		t.Error("missing path")
	}
	d["formats"] = []string{"book"}
	if strings.Contains(encoded(destinationSummary(d, "fr")), "test") {
		t.Error("disabled route visible")
	}
}
