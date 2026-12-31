package core

import (
	"strings"
	"testing"
)

func TestAdminOverviewVersion(t *testing.T) {
	a := communityApp(t)
	const path = "state?forms=lazy&homeVersion=&menuVersion=&overviewVersion="
	for _, who := range []string{"Alice", "Lecteur"} {
		if got := call(t, a, who, path, nil, 200); got["overviewHTML"] != nil || got["overviewVersion"] != nil {
			t.Error("owner overview", who)
		}
	}
	if got := call(t, a, "Admin", "state", nil, 200); got["overviewHTML"] != nil || got["overviewVersion"] != nil {
		t.Error("unexpected version for old client")
	}
	got := call(t, a, "Admin", path, nil, 200)
	version := str(got, "overviewVersion")
	doc := str(got, "overviewHTML")
	engine := "SQLite"
	if postgresTesting() {
		engine = "PostgreSQL"
	}
	if !strings.Contains(doc, "Base de données · "+engine) {
		t.Error("missing database engine")
	}
	if version == "" || strings.Count(doc, `data-action="adminTab"`) != 6 {
		t.Fatal("missing configuration path")
	}
	for _, want := range []string{"Simuler un parcours", "Du catalogue au lecteur", `data-action="defaultDiscovery"`, `data-action="interfaceDefault"`, `data-id="users"`, `data-id="services"`} {
		if !strings.Contains(doc, want) {
			t.Error("missing", want)
		}
	}
	cached := "state?forms=lazy&homeVersion=" + str(got, "homeVersion") + "&menuVersion=" + str(got, "menuVersion") + "&overviewVersion=" + version
	same := call(t, a, "Admin", cached, nil, 200)
	if same["discovery"] != nil || same["menu"] != nil || got["menuVersion"] != same["menuVersion"] {
		t.Error("acknowledging the home selection must not change the settings menu")
	}
	if str(same, "overviewVersion") != version || same["overviewHTML"] != nil {
		t.Error("unchanged overview sent twice")
	}
}

func TestAdminOverviewLiveCommands(t *testing.T) {
	srv := M{"group": "Bibliothèques", "id": "grimmory", "name": "Grimmory <privé>", "problem": "Délai dépassé <script>", "nextSync": 42, "config": M{"enabled": true}}
	services := []M{srv}
	dest := []M{{"id": "grimmory", "enabled": true}}
	root := M{"services": services, "requestTotals": M{"pending": 7, "failed": 1, "review": 2}, "navigationTotals": M{"issues": 3}, "mail": M{"enabled": true}, "paused": true}
	owner := user{ID: 1, Admin: 1}
	render := func(who user, lang string) string {
		root["dashboard"] = adminOverview(services, 0, dest)
		delete(root, "overviewHTML")
		addOwnerOverview(root, who, lang, str(root, "overviewVersion"))
		return str(root, "overviewHTML")
	}
	doc := render(owner, "fr")
	for _, want := range []string{"Délai dépassé &lt;script&gt;", "Grimmory &lt;privé&gt;", `data-next="42"`, "7 en attente", "1 à vérifier", "2 en attente", "3 à traiter", "Envoi activé", "Grimmory</small>", "scheduler", "adminQueue", "failedDeliveries"} {
		if !strings.Contains(doc, want) {
			t.Error(want)
		}
	}
	if strings.Contains(doc, "<script>") || strings.Contains(doc, "interfaceDefault") || strings.Contains(doc, "defaultDiscovery") {
		t.Error("escaped and conditional actions")
	}
	if render(owner, "fr") != "" {
		t.Error("unstable overview")
	}
	srv["syncing"] = true
	if retry := render(owner, "fr"); retry == "" || strings.Contains(retry, "Délai dépassé") {
		t.Error("stale error")
	}
	if render(owner, "en") == "" || render(user{ID: 2, Admin: 1}, "en") == "" {
		t.Error("cache crossed language or account")
	}
	root["requestTotals"], root["navigationTotals"], root["paused"] = M{}, M{}, false
	delete(srv, "nextSync")
	if clear := render(owner, "fr"); !strings.Contains(clear, "adminClear") || !strings.Contains(clear, "Aucun inventaire planifié") {
		t.Error("clear state")
	}
	obj(srv["config"])["enabled"] = false
	if !strings.Contains(render(owner, "fr"), "Aucune bibliothèque connectée") {
		t.Error("empty state")
	}
}
