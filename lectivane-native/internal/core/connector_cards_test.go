package core

import (
	"strings"
	"testing"
)

func TestConnectorCardAccessAndCache(t *testing.T) {
	a := communityApp(t)
	const path = "state?forms=lazy&connectors=cards&connectorVersion="
	for _, name := range []string{"Alice", "Lecteur"} {
		snap := call(t, a, name, path, nil, 200)
		if snap["services"] != nil || snap["connectorVersion"] != nil {
			t.Errorf("global service settings visible to %s", name)
		}
	}
	snap := call(t, a, "Admin", path, nil, 200)
	version := str(snap, "connectorVersion")
	items := asList(snap["services"])
	if version == "" || len(items) <= len(defs.Services) {
		t.Fatal("missing account services")
	}
	for _, v := range items {
		d := obj(v)
		if str(d, "id") == "" || str(d, "group") == "" || d["config"] != nil || d["fields"] != nil || d["alternative"] != nil || d["action"] == nil {
			t.Errorf("wrong card %q", d["id"])
		}
	}
	cached := call(t, a, "Admin", path+version, nil, 200)
	if cached["services"] != nil || cached["destinations"] != nil {
		t.Fatal("unnecessary directory refresh")
	}
	old := call(t, a, "Admin", "state?forms=lazy&connectorVersion="+version, nil, 200)
	if old["services"] == nil || old["connectorVersion"] == version {
		t.Fatal("reused an incompatible client view")
	}
}

func TestConnectorCardsScopesAndWarnings(t *testing.T) {
	owner := user{ID: 1, Admin: 1}
	generate := func(active bool, warn, known string) M {
		root := M{"services": []M{{"id": "grimmory", "group": "Bibliothèques", "config": M{"enabled": true, "onlyImported": true}, "directoryServer": "https://library.invalid"}},
			"destinations": []M{{"id": "grimmory", "enabled": true}}, "community": M{"identities": []M{{"approved": active}}},
			"requestTotals": M{"grimmoryWarning": warn}, "notificationEmail": M{"enabled": active}, "mail": M{"enabled": true, "formats": []string{"audio"}, "maxMB": 20}}
		if err := addConnectorCards(root, owner, "fr", known); err != nil {
			t.Fatal(err)
		}
		return root
	}
	first := generate(false, "", "")
	cards := viewRows(first, "services")
	if !yes(cards[0]["importOn"]) || !strings.Contains(str(cards[0], "access"), "déjà ajoutés") || yes(cards[1]["on"]) {
		t.Fatal(cards)
	}
	if str(cards[2], "detail") != "SMTP · Livre audio · 20 Mio max." {
		t.Fatal(cards[2])
	}
	next := generate(true, "", str(first, "connectorVersion"))
	active := viewRows(next, "services")
	if len(active) != 5 || !yes(active[1]["on"]) || active[4]["detail"] != "E-mail" {
		t.Fatal("stale authorization or channels")
	}
	changed := generate(true, "Erreur", str(next, "connectorVersion"))
	if viewRows(changed, "services")[0]["problem"] != "Erreur" || viewRows(changed, "destinations")[0]["problem"] != "Erreur" {
		t.Fatal("missing alert")
	}
}

func TestConnectorCardSchedules(t *testing.T) {
	bundle, err := guidesFor(user{Admin: 1}, "fr")
	if err != nil {
		t.Fatal(err)
	}
	dir := bundle.guides.Directory
	c := M{"enabled": true, "syncMinutes": 47}
	s := M{"group": "Bibliothèques", "id": "kavita", "config": c, "nextSync": 123, "inventory": 5533, "synced": 10, "skipped": 1}
	card := func() M { return serviceCard(s, dir, "fr") }
	schedule := func() M { return obj(card()["schedule"]) }
	if clock := schedule(); clock["interval"] != "Toutes les 47 minutes" || number(clock["due"]) != 123 || number(clock["inventory"]) != 5533 || card()["note"] != "1 notice sans titre ignorée" {
		t.Fatal(clock)
	}
	s["problem"], s["failedAt"] = "Délai dépassé", 20
	if schedule()["next"] != "Prochaine tentative" || card()["problem"] != s["problem"] {
		t.Fatal(card())
	}
	s["syncing"] = true
	if schedule()["next"] != "Nouvelle tentative en cours…" || schedule()["due"] != nil || card()["problem"] != nil || number(schedule()["failedAt"]) != 20 {
		t.Fatal(card())
	}
	s["syncing"], s["syncOffline"] = false, true
	if schedule()["due"] != nil || !strings.Contains(str(schedule(), "next"), "suspendue") {
		t.Fatal(schedule())
	}
	c["syncMinutes"] = 0
	if schedule()["next"] != "Synchronisation manuelle" || schedule()["interval"] != nil {
		t.Fatal(schedule())
	}
	tx := M{"id": "torrent", "config": M{"enabled": true, "client": "transmission", "retrieval": "folder", "auth": "password"}}
	d := serviceCard(tx, dir, "fr")
	if d["detail"] != "Transmission · Identifiants · Dossier partagé" || d["logo"] != "transmission" || d["group"] != "clients" {
		t.Fatal(d)
	}
	obj(tx["config"])["client"] = "qbittorrent"
	if d = serviceCard(tx, dir, "fr"); d["logo"] != nil || !strings.HasPrefix(str(d, "detail"), "qBittorrent") {
		t.Fatal(d)
	}
}
