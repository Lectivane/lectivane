package core

import (
	"strings"
	"testing"
)

func TestIssueConversationAndAccess(t *testing.T) {
	a := testApp(t)
	report := M{"book": "dune", "format": "book", "category": "file", "message": "Le chapitre 3 est vide."}
	call(t, a, "", "issues", report, 401)
	first := call(t, a, "Alice", "issues", report, 200)
	op := "issues/" + str(first, "id")
	call(t, a, "Alice", "issues", report, 409)
	call(t, a, "Bob", op, nil, 404)
	call(t, a, "Bob", op, M{"message": "non"}, 404)
	call(t, a, "Alice", op, M{"status": "resolved"}, 403)
	call(t, a, "Alice", op, M{"message": "   "}, 400)
	call(t, a, "Admin", op, M{"message": strings.Repeat("x", 2001)}, 400)
	if len(asList(call(t, a, "Bob", "state", nil, 200)["issues"])) != 0 {
		t.Fatal("private issue exposed")
	}
	summary := func(name string) M {
		rows := asList(call(t, a, name, "state", nil, 200)["issues"])
		if len(rows) != 1 || strings.Contains(encoded(rows), "chapitre 3") {
			t.Fatal("issue summary", len(rows))
		}
		return obj(rows[0])
	}
	initial := summary("Admin")
	checkThread := func(who string, expected []string) {
		t.Helper()
		thread := call(t, a, who, op, nil, 200)
		if encoded(thread["commands"]) != encoded(expected) || thread["updated"] != summary(who)["updated"] {
			t.Fatalf("%s commands %v, want %v on current revision", who, thread["commands"], expected)
		}
	}
	checkThread("Admin", []string{"reply", "working", "resolved"})
	checkThread("Alice", []string{"reply"})
	call(t, a, "Admin", op, M{"status": "working", "updated": initial["updated"]}, 200)
	checkThread("Admin", []string{"reply", "resolved"})
	call(t, a, "Alice", op, M{"message": "Aussi sur ma liseuse."}, 200)
	call(t, a, "Admin", op, M{"status": "resolved", "updated": initial["updated"]}, 409)
	call(t, a, "Admin", op, M{"status": "resolved", "updated": summary("Admin")["updated"], "message": "Chapitre restauré."}, 200)
	done := summary("Alice")
	checkThread("Alice", []string{"open"})
	checkThread("Admin", []string{"open", "archive"})
	call(t, a, "Admin", op, M{"status": "archive", "updated": done["updated"]}, 400)
	if done["status"] != "resolved" || number(done["events"]) != 4 {
		t.Fatal(done)
	}
	call(t, a, "Alice", op, M{"message": "Encore bloqué."}, 409)
	call(t, a, "Alice", op, M{"status": "open", "updated": done["updated"], "message": "Encore bloqué."}, 200)
	history := asList(call(t, a, "Alice", op, nil, 200)["events"])
	if len(history) != 5 || obj(history[0])["message"] != report["message"] || obj(history[3])["user_id"] != float64(1) || obj(history[4])["status"] != "open" {
		t.Fatal(history)
	}
	if summary("Admin")["status"] != "open" {
		t.Fatal("not reopened")
	}
	call(t, a, "Alice", "issues", combine(report, M{"format": "audio", "category": "audio"}), 200)
	call(t, a, "Bob", "issues", report, 200)
	if len(asList(call(t, a, "Admin", "state", nil, 200)["issues"])) != 3 {
		t.Fatal("scope")
	}
}

func TestIssueValidationAndCopies(t *testing.T) {
	a := testApp(t)
	body := M{"book": "dune", "format": "book", "category": "wrong", "message": "Titre différent"}
	for _, v := range []M{{"category": "audio"}, {"category": "alien"}, {"format": "other"}, {"message": " "}, {"origin": "personal:1"}} {
		call(t, a, "Alice", "issues", combine(body, v), 400)
	}
	call(t, a, "Alice", "issues", combine(body, M{"book": "absent"}), 404)
	call(t, a, "Alice", "issues", combine(body, M{"origin": "komga"}), 409)
	if e := a.exec(t.Context(), "INSERT INTO library VALUES('grimmory','dune','book'),('calibre','dune','book')"); e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{"grimmory", "calibre"} {
		call(t, a, "Alice", "issues", combine(body, M{"origin": id}), 200)
	}
	if len(asList(call(t, a, "Admin", "state", nil, 200)["issues"])) != 2 {
		t.Fatal("different libraries")
	}
}

func TestIssueArchive(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	server := registerMock(t, a, "Alice", mockReadingServer(t, "a").URL, "a", 2, true)
	if err := a.exec(ctx, "INSERT INTO library_accounts VALUES(5,?,'url','u','Lou')", server); err != nil {
		t.Fatal(err)
	}
	token := random()
	if err := a.exec(ctx, "INSERT INTO sessions VALUES(?,?,?)", digest(token), 5, now()+600000); err != nil {
		t.Fatal(err)
	}
	report := M{"book": "dune", "format": "book", "category": "file", "message": "Chapitre manquant"}
	id := number(callWithAuth(t, a, "", token, "issues", report, 200)["id"])
	op := "issues/" + text(id)
	current := func() M {
		t.Helper()
		rows, e := a.issues(ctx, user{ID: 5})
		if e != nil || len(rows) != 1 {
			t.Fatal("summary", len(rows), e)
		}
		return rows[0]
	}
	change := func(who, key, value string, want int) {
		t.Helper()
		payload := M{key: value, "updated": current()["updated"]}
		if who == "Lecteur" {
			callWithAuth(t, a, "", token, op, payload, want)
		} else {
			call(t, a, who, op, payload, want)
		}
	}
	change("Alice", "action", "archive", 400)
	change("Alice", "status", "resolved", 200)
	done := current()
	change("Bob", "action", "archive", 404)
	change("Admin", "action", "archive", 404)
	change("Lecteur", "action", "archive", 403)
	change("Alice", "action", "restore", 400)
	call(t, a, "Alice", op, M{"action": "archive", "status": "open", "updated": done["updated"]}, 400)
	change("Alice", "action", "archive", 200)
	archived := current()
	expiry := number(archived["purgeAt"])
	manager := call(t, a, "Alice", op, nil, 200)
	reader := callWithAuth(t, a, "", token, op, nil, 200)
	if encoded(manager["commands"]) != `["open","restore"]` || encoded(reader["commands"]) != `["open"]` || number(manager["purgeAt"]) != expiry || archived["archiveAction"] != nil {
		t.Fatal("wrong actions for archived report")
	}
	if expiry != number(archived["updated"])+30*day || archived["status"] != "resolved" {
		t.Fatal("expiration", archived)
	}
	call(t, a, "Alice", op, M{"action": "restore", "updated": done["updated"]}, 409)
	change("Alice", "action", "archive", 400)
	change("Lecteur", "action", "restore", 403)
	change("Alice", "action", "restore", 200)
	purge := func(at int64) {
		t.Helper()
		if err := a.purgeIssues(ctx, at); err != nil {
			t.Fatal(err)
		}
	}
	purge(expiry)
	if current()["purgeAt"] != nil || current()["status"] != "resolved" {
		t.Fatal("restore")
	}
	change("Alice", "action", "archive", 200)
	change("Lecteur", "status", "open", 200)
	if current()["purgeAt"] != nil || current()["status"] != "open" {
		t.Fatal("reopen")
	}
	change("Alice", "status", "resolved", 200)
	change("Alice", "action", "archive", 200)
	last := current()
	expiry = number(last["purgeAt"])
	callWithAuth(t, a, "", token, "issues", report, 200)
	callWithAuth(t, a, "", token, op, M{"status": "open", "updated": last["updated"]}, 409)
	purge(expiry - 1)
	callWithAuth(t, a, "", token, op, nil, 200)
	// A scheduled cleanup may not have run yet when the retention period ends.
	if err := a.exec(ctx, "UPDATE book_issues SET purge_at=? WHERE id=?", now()-1, id); err != nil {
		t.Fatal(err)
	}
	callWithAuth(t, a, "", token, op, nil, 404)
	call(t, a, "Alice", op, M{"action": "restore", "updated": last["updated"]}, 404)
	if current()["status"] != "open" {
		t.Fatal("expired report visible in the list")
	}
	if err := a.exec(ctx, "UPDATE book_issues SET purge_at=? WHERE id=?", expiry, id); err != nil {
		t.Fatal(err)
	}
	purge(expiry)
	callWithAuth(t, a, "", token, op, nil, 404)
	if current()["status"] != "open" {
		t.Fatal("unrelated report removed")
	}
	var count int
	if err := a.db.QueryRow("SELECT count(*) FROM issue_events WHERE issue_id=?", id).Scan(&count); err != nil || count != 0 {
		t.Fatal("remaining events", count, err)
	}
}
