package core

import (
	"strings"
	"testing"
)

func TestCommunityNavigationAndTeam(t *testing.T) {
	a := communityApp(t)
	owner := obj(call(t, a, "Admin", communityQuery, nil, 200)["communityHTML"])
	if !strings.Contains(str(owner, "nav"), "Administrateurs") || !strings.Contains(str(owner, "newUser"), "newUser") || !strings.Contains(str(owner, "team"), "cm-promote") || strings.Count(str(owner, "team"), `data-section="admin"`) != 2 {
		t.Fatal(str(owner, "team"))
	}
	admin := obj(call(t, a, "Alice", communityQuery, nil, 200)["communityHTML"])
	if !strings.Contains(str(admin, "nav"), "Mes lecteurs") || strings.Contains(str(admin, "nav"), "Administrateurs") || admin["newUser"] != nil || !strings.Contains(str(admin, "newServer"), "Proposer un serveur") {
		t.Fatal(str(admin, "nav"))
	}
	me := M{"id": 2, "directLibraryAdd": true, "used": 2, "quota": 2}
	c := M{"owner": 1, "admins": []M{me}, "reviews": []M{{"id": 5}}, "fileReviews": []M{{"state": "pending"}, {"state": "allowed"}}, "deliveries": []M{{"status": "offered"}}, "readers": []M{{"name": "<Lou>", "libraryLogin": "<Compte>", "id": 9, "enabled": 1}}}
	v := newCommunityView(M{"community": c}, user{ID: 2}, "fr")
	pages := M{}
	v.navigation(pages)
	if newServer := str(pages, "newServer"); !strings.Contains(newServer, " disabled") || !strings.Contains(newServer, "Ajouter un serveur") {
		t.Fatal(newServer)
	}
	if !strings.Contains(str(pages, "nav"), `<span class="count">2</span>`) || !strings.Contains(str(pages, "nav"), `<span class="count">1</span>`) {
		t.Fatal(pages["nav"])
	}
	h := v.team()
	if !strings.Contains(h, `aria-label="Gérer · &lt;Compte&gt;"`) || strings.Contains(h, "<Lou>") || !strings.Contains(h, `data-section="home"`) {
		t.Fatal(h)
	}
}

func TestCommunityReviewAssignedEdition(t *testing.T) {
	book := M{"title": "Dune", "author": "Frank Herbert", "isbn": "9782266320481", "formats": []string{"book", "audio"}}
	task := M{"id": 6, "managerReview": true, "status": "pending", "book": book, "format": "book"}
	review := M{"id": 6, "name": "Lou", "title": "Dune"}
	v := newCommunityView(M{"community": M{"owner": 1, "reviews": []M{review}}, "requests": []M{task}}, user{ID: 2}, "fr")
	check := func(want bool) string {
		t.Helper()
		h := v.team()
		if strings.Contains(h, `data-action="choose" data-id="6"`) != want || !strings.Contains(h, `data-action="cm-review"`) {
			t.Fatal(h)
		}
		return h
	}
	if !strings.Contains(check(true), "ISBN 9782266320481") {
		t.Fatal("missing ISBN")
	}
	task["format"] = "audio"
	book["audioEdition"] = M{"title": "<Dune audio>", "year": "2026"}
	if h := check(true); strings.Contains(h, "ISBN") || !strings.Contains(h, "&lt;Dune audio&gt;") || !strings.Contains(h, "2026") {
		t.Fatal(h)
	}
	task["unassigned"] = true
	check(false)
	task["unassigned"] = false
	review["label"] = "proposition"
	check(false)
	delete(review, "label")
	task["managerReview"] = false
	if strings.Contains(check(false), "Frank Herbert") {
		t.Fatal("unexpected details")
	}
}
