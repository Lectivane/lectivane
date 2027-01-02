package core

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestFileOptionsBatch(t *testing.T) {
	a := communityApp(t)
	left, right := mockReadingServer(t, "a"), mockReadingServer(t, "b")
	first := registerMock(t, a, "Alice", left.URL, "a", 2, true)
	second := registerMock(t, a, "Bob", right.URL, "b", 3, false)
	state := call(t, a, "Local", "state", nil, 200)
	id1 := str(libraryEditionIn(t, state, first), "id")
	id2 := str(libraryEditionIn(t, state, second), "id")
	allowed := M{"origin": first, "id": id1, "url": right.URL, "ref": "unused"}
	blocked := M{"origin": second, "id": id2}
	mixed := M{"origin": second, "id": id1}
	body := M{"format": "book", "copies": []M{blocked, mixed, allowed, allowed}}
	call(t, a, "", "library/files", body, 401)
	legacy := call(t, a, "Local", "library/files?origin="+first+"&format=book&id="+id1, nil, 200)
	ref := obj(asList(legacy["files"])[0])["ref"]
	check := func(who string) M {
		t.Helper()
		got := call(t, a, who, "library/files", body, 200)
		if !yes(got["unavailable"]) || len(asList(got["files"])) != 1 {
			t.Fatalf("valid copy lost or duplicated for %s", who)
		}
		file := obj(asList(got["files"])[0])
		params := obj(file["params"])
		if params["origin"] != first || params["id"] != id1 || params["ref"] != ref || params["format"] != "book" || yes(file["mailAllowed"]) {
			t.Fatal("wrong file grant", who)
		}
		if strings.Contains(encoded(got), left.URL) || strings.Contains(encoded(got), right.URL) || strings.Contains(encoded(got), "unused") {
			t.Fatal("private fields in response")
		}
		if who == "Local" && len(asList(file["importTargets"])) > 0 {
			t.Fatal("reader received import rights")
		}
		return got
	}
	for _, who := range []string{"Local", "Alice", "Bob", "Admin"} {
		check(who)
	}
	// Scope the initial lookup as well as the final ticket. The owner
	// doesn't inherit destinations operated by other administrators.
	ctx := t.Context()
	for uid, target := range map[int64]string{2: first, 3: second} {
		destinations := a.copyDestinations(ctx, user{ID: uid, Role: "manager"})
		if len(destinations) != 1 || destinations[0].id != target || destinations[0].label == "" {
			t.Fatalf("wrong destination list for manager %d", uid)
		}
	}
	owner := a.copyDestinations(ctx, user{ID: a.ownerID.Load(), Role: "owner"})
	if len(owner) != len(defs.Targets) || len(a.copyDestinations(ctx, user{ID: 4, Role: "reader"})) != 0 {
		t.Fatal("foreign destination included in lookup")
	}
	call(t, a, "Bob", "community/connection", M{"id": second, "config": M{"enabled": true, "username": "reader", "askFiles": true, "syncMinutes": 0}}, 200)
	requested := func(who string) string {
		choices := asList(check(who)["choices"])
		if len(choices) != 1 || obj(obj(choices[0])["params"])["id"] != id2 {
			t.Fatal("missing or misdirected access request")
		}
		return str(obj(choices[0]), "access")
	}
	if requested("Local") != "ask" {
		t.Fatal("request not offered")
	}
	call(t, a, "Local", "community/request-file", M{"origin": second, "book": id2, "format": "book"}, 200)
	if requested("Local") != "pending" || requested("Lecteur") != "ask" {
		t.Fatal("request crossed accounts")
	}
	bob := user{ID: 3, Role: "manager"}
	stale := a.copyDestinations(ctx, bob)
	if err := a.exec(ctx, "UPDATE community_servers SET receive=0 WHERE id=?", second); err != nil {
		t.Fatal(err)
	}
	page, err := a.libraryOptions(ctx, bob, first, id1, "book", stale)
	if err != nil || len(asList(page["files"])) != 1 || len(a.copyDestinations(ctx, bob)) != 0 {
		t.Fatal("unexpected options after revocation", err)
	}
	file := obj(asList(page["files"])[0])
	if len(asList(file["importTargets"])) != 0 || file["importSetup"] != nil {
		t.Fatal("stale destination should not generate a ticket or a shortcut")
	}
}

func TestFileOptionsBounds(t *testing.T) {
	a := testApp(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := a.fileOptions(ctx, user{ID: 1}, M{"format": "book", "copies": []M{{"origin": "local", "id": "dune"}}}); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled lookup", err)
	}
	for _, b := range []M{{}, {"format": "book", "copies": []M{}}, {"format": "other", "copies": []M{{"origin": "local", "id": "dune"}}}, {"format": "book", "copies": make([]M, 13)}} {
		call(t, a, "Alice", "library/files", b, 400)
	}
}
