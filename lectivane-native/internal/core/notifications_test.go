package core

import "testing"

func TestNotificationVisibleBoundaries(t *testing.T) {
	issues := []M{{"updated": 20}, {"updated": 21}, {"updated": 99, "purgeAt": 150}}
	deliveries := []M{{"updated": 25, "notify": true}, {"updated": 40, "notify": false}}
	if got := inboxActivity(issues, deliveries, 20); got != (activityCount{Seen: 20, Unread: 2, Latest: 25}) {
		t.Fatal(got)
	}
	imports := []M{{"updated": 25}, {"updated": 25}, {"updated": 21}}
	for _, item := range []struct {
		updated int
		latest  any
		at      int64
	}{{25, 0, 25}, {20, 0, 25}, {26, nil, 26}} {
		r := M{"imports": imports, "updated": item.updated}
		deliverySummary(r, imports)
		if r["latestImport"] != item.latest || requestActivity([]M{r}, 20).Latest != item.at {
			t.Fatal("wrong event on timestamp tie", item)
		}
	}
}

func TestNotificationReadAndVisibility(t *testing.T) {
	a := testApp(t)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	if err := a.exec(t.Context(), `UPDATE requests SET updated=100 WHERE id=1;
	INSERT INTO imports(request_id,target,destination,status,error,updated,file_override) VALUES
	(1,'grimmory','upload','accepted','Vérification',150,NULL),(1,'email','mail','mailed',NULL,170,NULL);`); err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range []string{"state", "activity"} {
		got := call(t, a, "Alice", endpoint, nil, 200)
		row := obj(asList(got["requests"])[0])
		notice := obj(got["requestActivity"])
		if number(notice["unread"]) != 1 || number(notice["latest"]) != 170 || !yes(row["catalogueWarning"]) || row["latestImport"] != float64(0) {
			t.Fatalf("unexpected import summary on %s: %v", endpoint, notice)
		}
		if other := obj(call(t, a, "Bob", endpoint, nil, 200)["requestActivity"]); number(other["unread"]) != 0 || number(other["latest"]) != 0 {
			t.Fatal("foreign history visible")
		}
	}
	call(t, a, "Alice", "activity/read", M{"seen": 170}, 200)
	for _, endpoint := range []string{"state", "activity"} {
		summary := obj(call(t, a, "Alice", endpoint, nil, 200)["requestActivity"])
		if number(summary["unread"]) != 0 || number(summary["seen"]) != 170 {
			t.Fatalf("read marker not respected on %s", endpoint)
		}
	}
	if number(obj(call(t, a, "Admin", "activity", nil, 200)["requestActivity"])["unread"]) != 1 {
		t.Fatal("read marker applied to another account")
	}
}
