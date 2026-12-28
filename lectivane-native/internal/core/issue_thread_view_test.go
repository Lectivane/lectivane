package core

import (
	"strings"
	"testing"
)

func TestIssueThreadUpdates(t *testing.T) {
	a := testApp(t)
	report := call(t, a, "Alice", "issues", M{"book": "dune", "format": "book", "category": "file", "message": "<b>test</b>"}, 200)
	op := "issues/" + str(report, "id")
	view := op + "?view=thread"
	call(t, a, "Bob", view, nil, 404)
	first := call(t, a, "Alice", view, nil, 200)
	if yes(first["append"]) || number(first["count"]) != 1 || first["events"] != nil || !strings.Contains(str(first, "history"), "&lt;b&gt;test&lt;/b&gt;") || strings.Contains(str(first, "history"), "<b>test</b>") {
		t.Fatal("first message or escaping")
	}
	if !strings.Contains(str(first, "history"), "Vous") || strings.Contains(str(first, "controls"), "Prendre en charge") || !strings.Contains(str(first, "controls"), "Répondre") {
		t.Fatal("reader")
	}
	admin := call(t, a, "Admin", view, nil, 200)
	if !strings.Contains(str(admin, "controls"), "Prendre en charge") || !strings.Contains(str(admin, "controls"), "Marquer résolu") || admin["cursor"] == first["cursor"] {
		t.Fatal("moderator")
	}
	next := view + "&seen=1&cursor=" + str(first, "cursor")
	unchanged := call(t, a, "Alice", next, nil, 200)
	if !yes(unchanged["append"]) || unchanged["history"] != "" {
		t.Fatal("replayed message")
	}
	call(t, a, "Admin", op, M{"message": "Une précision", "updated": admin["updated"], "status": "working"}, 200)
	delta := call(t, a, "Alice", next, nil, 200)
	if !yes(delta["append"]) || number(delta["count"]) != 2 || delta["cursor"] == first["cursor"] || strings.Contains(str(delta, "history"), "test") || !strings.Contains(str(delta, "history"), "Une précision") || !strings.Contains(str(delta, "history"), "Administration") {
		t.Fatal("not incremental")
	}
	for _, q := range []string{"&seen=1&cursor=other", "&seen=99&cursor=" + str(first, "cursor"), "&seen=-1", "&seen=1&cursor=" + str(admin, "cursor")} {
		full := call(t, a, "Alice", view+q, nil, 200)
		if yes(full["append"]) || strings.Count(str(full, "history"), "<li") != 2 {
			t.Error("missing prefix recovery")
		}
	}
	call(t, a, "Admin", op, M{"status": "resolved", "updated": delta["updated"]}, 200)
	closed := call(t, a, "Admin", view, nil, 200)
	if !strings.Contains(str(closed, "controls"), "Archiver") || !strings.Contains(str(closed, "controls"), "Rouvrir") {
		t.Fatal("resolved")
	}
	call(t, a, "Admin", op, M{"action": "archive", "updated": closed["updated"]}, 200)
	archived := call(t, a, "Admin", view, nil, 200)
	if !strings.Contains(str(archived, "controls"), "Restaurer") || !strings.Contains(str(archived, "controls"), "Suppression définitive") {
		t.Fatal("archived")
	}
	reader := call(t, a, "Alice", view, nil, 200)
	if !strings.Contains(str(reader, "controls"), "Rouvrir") || strings.Contains(str(reader, "controls"), "Restaurer") {
		t.Fatal("archived reader")
	}
	call(t, a, "Alice", op, M{"status": "open", "updated": reader["updated"]}, 200)
	reopened := call(t, a, "Alice", view, nil, 200)
	if !strings.Contains(str(reopened, "history"), "Rouvert") {
		t.Fatal("reopened")
	}
}

func TestIssueThreadForgetOldIdentity(t *testing.T) {
	viewer := user{ID: 1, Admin: 1}
	author := M{"user_id": 2, "name": "A", "message": "obsolete", "status": "open", "id": 13}
	thread := M{"events": []M{author}, "updated": 1}
	initial := renderIssueThread(1, viewer, "fr", thread, 0, "")
	cursor := str(initial, "cursor")
	if cursor == "" {
		t.Fatal("missing cursor")
	}
	for _, field := range []string{"name", "admin", "user_id", "id"} {
		before := author[field]
		author[field] = "changed"
		if threadCursor(1, viewer, "fr", []M{author}) == cursor {
			t.Errorf("stale %s", field)
		}
		author[field] = before
	}
	author["user_id"], author["message"], author["name"] = -1, "", "Anonyme"
	refreshed := renderIssueThread(1, viewer, "fr", thread, 1, cursor)
	if yes(refreshed["append"]) || strings.Contains(str(refreshed, "history"), "obsolete") {
		t.Fatal("stale text after removal")
	}
}
