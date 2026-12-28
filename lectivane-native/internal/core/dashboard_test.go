package core

import (
	"slices"
	"testing"
)

func TestDashboardScopeAndInventory(t *testing.T) {
	a := communityApp(t)
	if err := a.exec(t.Context(), `INSERT INTO library(origin,book_id,format) VALUES
 ('grimmory','dune','book'),('grimmory','dune','audio'),('local','dune','book')`); err != nil {
		t.Fatal(err)
	}
	state := call(t, a, "Admin", "state", nil, 200)
	if state["dashboard"] == nil || state["navigationTotals"] == nil {
		t.Fatal("missing counters")
	}
	seen := 0
	for _, row := range asList(state["services"]) {
		s := obj(row)
		if len(asList(s["sections"])) == 0 {
			t.Fatal(s["id"])
		}
		if libraryID(str(s, "id")) {
			seen++
			want := int64(0)
			if s["id"] == "grimmory" {
				want = 1
			}
			if s["inventory"] == nil || number(s["inventory"]) != want {
				t.Fatal(s["id"], s["inventory"])
			}
		}
	}
	if seen != len(defs.Libraries) {
		t.Fatal(seen)
	}
	for _, name := range []string{"Lecteur", "Alice", "Bob"} {
		view := call(t, a, name, "state", nil, 200)
		if view["dashboard"] != nil || view["services"] != nil || obj(view["requestTotals"])["failed"] != nil {
			t.Fatal(name)
		}
		if (obj(view["navigationTotals"])["imports"] != nil) != (name != "Lecteur") {
			t.Fatal(name)
		}
		if obj(call(t, a, name, "activity", nil, 200)["requestTotals"])["deliveryFailures"] != nil {
			t.Fatal(name)
		}
	}
}

func TestDashboardCounters(t *testing.T) {
	c := M{
		"servers":    []M{{"approved": 1}, {"approved": 0}},
		"identities": []M{{"approved": false}},
		"reviews":    []M{{}}, "plexRequests": []M{{}},
		"deliveries":  []M{{"status": "offered"}, {"status": "accepted"}},
		"fileReviews": []M{{"state": "pending"}, {"state": "approved"}},
	}
	for role, want := range map[string]int{"owner": 5, "manager": 3, "reader": 0} {
		got := navigationTotals(user{Role: role}, []M{{"status": "open"}, {"status": "working"}, {"status": "resolved"}, {"status": "resolved", "purgeAt": 99}}, c)
		if got["issues"] != 2 || obj(got["issueTabs"])["open"] != 1 || obj(got["issueTabs"])["archived"] != 1 || (role == "reader" && len(got) != 2) || (role != "reader" && (got["imports"] != 1 || got["community"] != want)) {
			t.Fatal(role, got)
		}
	}
	rows := []M{{"status": "waiting", "selection": "searching"}, {"status": "waiting"},
		{"status": "failed", "imports": []M{{"target": "grimmory", "status": "failed", "warning": "first"}, {"target": "email", "status": "failed"}}},
		{"status": "done", "imports": []M{{"target": "grimmory", "warning": "later", "status": "failed"}}}, {"status": "failed"}}
	counts := requestTotals(rows, true)
	if counts["review"] != 1 || counts["failed"] != 3 || counts["deliveryFailures"] != 2 || counts["grimmoryWarning"] != "first" {
		t.Fatal(counts)
	}
	if len(requestTotals(rows, false)) != 3 {
		t.Fatal("unexpected administrator fields")
	}
}

func TestDashboardServices(t *testing.T) {
	svc := func(id string, when int, problem string, busy bool) M {
		return combine(definitionsByID[id], M{"config": M{"enabled": true}, "nextSync": when, "problem": problem, "syncing": busy})
	}
	services := []M{svc("grimmory", 42, "", false), svc("kavita", 20, "retry", true), svc("komga", 20, "offline", false), svc("webshare", 1, "", false), svc("prowlarr", 0, "", false), svc("torrent", 0, "", false)}
	got := adminOverview(services, []M{{"enabled": 1}, {"enabled": 0}}, []M{{"id": "komga", "enabled": true}, {"id": "grimmory"}})
	if got["next"] != "kavita" || got["enabled"] != 6 || got["accounts"] != 1 || !slices.Equal(stringsOf(got["problems"]), []string{"komga"}) {
		t.Fatal(got)
	}
	active := got["active"].(map[string][]string)
	if len(active["sources"]) != 2 || len(active["clients"]) != 2 || !slices.Equal(active["imports"], []string{"komga"}) {
		t.Fatal(active)
	}
}
