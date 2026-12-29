package core

import (
	"strings"
	"testing"
)

func TestIssuePageAndConfirmationScope(t *testing.T) {
	a := testApp(t)
	const list = "issues?view=list"
	report := M{"book": "dune", "format": "book", "category": "file", "message": "Détail <privé>"}
	id := str(call(t, a, "Alice", "issues", report, 200), "id")
	op := "issues/" + id
	call(t, a, "Bob", op+"?view=thread&form=open", nil, 404)
	thread := call(t, a, "Alice", op+"?view=thread&form=open", nil, 200)
	assertTaskOutput(t, str(obj(thread["dialog"]), "html"), "Dune", "Fichier illisible", "issueHistory", `name="message"`, "!privé")
	assertTaskOutput(t, str(call(t, a, "Admin", list+"&filter=open", nil, 200), "html"), "Alice", "Dune", "!privé", "!archiveIssue")
	for _, user := range []string{"Alice", "Admin"} {
		ref := obj(asList(call(t, a, user, "state?issues=brief", nil, 200)["issues"])[0])
		if str(obj(ref["book"]), "id") != "dune" || ref["updated"] != thread["updated"] || ref["name"] != nil || len(obj(ref["book"])) != 1 {
			t.Fatal("bad issue reference", ref)
		}
	}
	call(t, a, "Admin", op, M{"status": "resolved", "updated": thread["updated"]}, 200)
	rev := call(t, a, "Admin", op, nil, 200)["updated"]
	confirm := op + "?view=archive&op=archive&updated="
	call(t, a, "Bob", confirm+text(rev), nil, 404)
	call(t, a, "Alice", confirm+text(rev), nil, 403)
	call(t, a, "Admin", confirm+"0", nil, 409)
	assertTaskOutput(t, str(call(t, a, "Admin", confirm+text(rev), nil, 200), "html"), `data-op="archive"`, "30 jours", "Dune")
	call(t, a, "Admin", op, M{"action": "archive", "updated": rev}, 200)
	call(t, a, "Admin", confirm+text(rev), nil, 409)
	assertTaskOutput(t, str(call(t, a, "Admin", list, nil, 200), "html"), "!Dune")
	archived := list + "&filter=archived"
	assertTaskOutput(t, str(call(t, a, "Admin", archived, nil, 200), "html"), "Dune", "issueExpiry", `data-op="restore"`)
	assertTaskOutput(t, str(call(t, a, "Alice", archived, nil, 200), "html"), "Dune", "!archiveIssue")
	assertTaskOutput(t, str(call(t, a, "Bob", archived, nil, 200), "html"), "!Dune", "!Alice")
	rev = call(t, a, "Admin", op, nil, 200)["updated"]
	assertTaskOutput(t, str(call(t, a, "Admin", op+"?view=archive&op=restore&updated="+text(rev), nil, 200), "html"), "Restaurer", "Dune", "!30 jours")
}

func TestIssuePageBoundedAndEscaped(t *testing.T) {
	a := testApp(t)
	if err := a.exec(t.Context(), `WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<=?)
 INSERT INTO book_issues(user_id,book_id,format,origin,category,status,created,updated)
 SELECT 2,'dune','book','<source>','wrong','resolved',1,i FROM n`, issuePageSize); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"page=-1", "filter=fake", "page=99999999999999999"} {
		call(t, a, "Admin", "issues?view=list&"+query, nil, 400)
	}
	first := call(t, a, "Admin", "issues?view=list&filter=resolved", nil, 200)
	last := call(t, a, "Admin", "issues?view=list&page=888", nil, 200)
	if len(asList(first["rows"])) != issuePageSize || strings.Count(str(first, "html"), `class="issueRow"`) != issuePageSize || len(asList(last["rows"])) != 1 || number(last["index"]) != 1 {
		t.Fatal("pagination")
	}
	assertTaskOutput(t, str(first, "html"), "issuePage", "&lt;source&gt;", "!<source>")
	if len(asList(call(t, a, "Admin", "issues?view=list&filter=open", nil, 200)["rows"])) != 0 {
		t.Fatal("filter ignored")
	}
}
