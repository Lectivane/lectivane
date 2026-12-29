package core

import "testing"

func TestPendingCatalogueDelta(t *testing.T) {
	a := testApp(t)
	const path = "state?pendingVersion="
	state := func(who, version string) M { return call(t, a, who, path+version, nil, 200) }
	empty := state("Alice", "")
	if empty["pending"] == nil || len(asList(empty["pending"])) != 0 || str(empty, "pendingVersion") == "" {
		t.Fatal("empty catalogue")
	}
	call(t, a, "Bob", "requests", M{"id": "dune", "format": "book", "note": "Prière de prévenir Bob"}, 200)
	first := state("Alice", str(empty, "pendingVersion"))
	version := str(first, "pendingVersion")
	items := asList(first["pending"])
	if len(items) != 1 || str(obj(items[0]), "id") != "dune" || number(obj(items[0])["request"]) <= 0 {
		t.Fatal("missing pending title")
	}
	assertTaskOutput(t, encoded(items), "Dune", "!Prière", "!Bob", "!user_id", "!filename", "!responsible")
	if state("Alice", version)["pending"] != nil || state("Bob", version)["pending"] == nil {
		t.Fatal("account scoping")
	}
	if err := a.exec(t.Context(), `UPDATE books SET data=json_set(data,'$.title','Autre titre') WHERE id='dune'`); err != nil {
		t.Fatal(err)
	}
	changed := state("Alice", version)
	assertTaskOutput(t, encoded(changed["pending"]), "Autre titre")
	if err := a.exec(t.Context(), `UPDATE requests SET status='cancelled' WHERE book_id='dune'`); err != nil {
		t.Fatal(err)
	}
	if rows := state("Alice", str(changed, "pendingVersion"))["pending"]; rows == nil || len(asList(rows)) != 0 {
		t.Fatal("stale title after cancellation")
	}
}
