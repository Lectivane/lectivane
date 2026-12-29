package core

import (
	"strings"
	"testing"
)

func TestCommunityReviewRechecksScope(t *testing.T) {
	a := communityApp(t)
	sponsorReader(t, a, 5)
	if err := a.exec(t.Context(), `INSERT INTO requests(id,user_id,book_id,format,status,category,responsible,updated) VALUES(88,5,'dune','book','pending','book',2,1)`); err != nil {
		t.Fatal(err)
	}
	const path = "forms/space/review/88"
	call(t, a, "Admin", path, nil, 403)
	call(t, a, "Bob", path, nil, 404)
	call(t, a, "Lecteur", path, nil, 403)
	if body := str(call(t, a, "Alice", path, nil, 200), "html"); !strings.Contains(body, "Lecteur") || !strings.Contains(body, `data-form="cm-review"`) || !strings.Contains(body, "Approuver") {
		t.Error(body)
	}
	compact := call(t, a, "Alice", "state?forms=lazy&communityVersion=&team=dialogs", nil, 200)
	if obj(compact["community"])["reviews"] != nil || !strings.Contains(str(obj(compact["communityHTML"]), "team"), "cm-review") {
		t.Error("list data not minimized")
	}
	if err := a.exec(t.Context(), `UPDATE requests SET status='cancelled' WHERE id=88`); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Alice", path, nil, 404)
}

func TestPlexServerSetupAndFollowEscaping(t *testing.T) {
	p := panel{lang: "fr"}
	setup := p.plexServers(user{Role: "manager"}, "ref", []M{{"name": "<Test>", "ref": "a"}})
	if form := str(setup, "setup"); !strings.Contains(form, "&lt;Test&gt;") || strings.Contains(form, "<Test>") || !strings.Contains(form, "Le propriétaire") || !strings.Contains(form, `name="ref"`) {
		t.Error(form)
	}
	p.Reset()
	p.followRow(M{"id": 8, "format": "book", "status": "queued"}, M{"title": "<Roman>", "author": "A & B", "id": "a"})
	if s := p.String(); !strings.Contains(s, "&lt;Roman&gt;") || !strings.Contains(s, "En attente") || !strings.Contains(s, "A &amp; B") || !strings.Contains(s, `data-action="cm-follow"`) {
		t.Error(s)
	}
}
