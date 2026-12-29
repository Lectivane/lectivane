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

func TestCommunityReaderSources(t *testing.T) {
	a := communityApp(t)
	sponsorReader(t, a, 4)
	if err := a.exec(t.Context(), `INSERT INTO community_servers(id,provider,label,url,manager,approved) VALUES
('plex-0123456789ab','plex','Salon','plex:hidden',2,1),
('kavita-0123456789ab','kavita','Kavita Nord','https://north.invalid',2,1),
('kavita-9876543210ab','kavita','Kavita Sud','https://south.invalid',2,1);
INSERT INTO users(name,password,admin) VALUES('Nord','-',0),('Sud','-',0);
INSERT INTO library_accounts VALUES(5,'plex-0123456789ab','plex:hidden','sample','Lou'),
(6,'kavita-0123456789ab','https://north.invalid','1','Alba'),
(7,'kavita-9876543210ab','https://south.invalid','2','Celia');`); err != nil {
		t.Fatal(err)
	}
	team := func(login string) string {
		return str(obj(call(t, a, login, communityQuery, nil, 200)["communityHTML"]), "team")
	}
	h := team("Alice")
	for _, s := range []string{`data-provider-logo="plex"`, "Compte importé · Plex", "Compte importé · Kavita", "Compte local", "Kavita Nord · 1", "Kavita Sud · 1", "Salon · 1"} {
		if !strings.Contains(h, s) {
			t.Fatal("missing", s)
		}
	}
	if strings.Count(h, `data-provider-logo="kavita"`) != 2 || strings.Contains(h, "plex:hidden") || strings.Contains(h, ".invalid") {
		t.Fatal("unexpected server information")
	}
	if other := team("Bob"); strings.Contains(other, "cmReaderFilter") || strings.Contains(other, "Salon") || strings.Contains(other, "Kavita Nord") {
		t.Fatal("reader sources leaked across managers")
	}
	owner := call(t, a, "Admin", communityQuery, nil, 200)
	sources := map[string]M{}
	for _, entry := range asList(owner["directoryOrigins"]) {
		src := obj(entry)
		sources[str(src, "name")] = src
	}
	if len(sources) != 4 || number(sources["Lectivane"]["count"]) != 4 ||
		sources["Kavita Nord"]["key"] == sources["Kavita Sud"]["key"] ||
		sources["Kavita Nord"]["logo"] != "kavita" || sources["Kavita Sud"]["logo"] != "kavita" ||
		sources["Salon"]["logo"] != "plex" || number(sources["Salon"]["count"]) != 1 ||
		strings.Contains(encoded(sources), "plex:hidden") || strings.Contains(encoded(sources), ".invalid") {
		t.Fatal("incorrect owner directory", sources)
	}
	for _, login := range []string{"Alice", "Bob", "Local"} {
		state := call(t, a, login, communityQuery, nil, 200)
		if state["directoryOrigins"] != nil || state["users"] != nil {
			t.Fatal("instance directory exposed to", login)
		}
	}
	for _, u := range []user{{ID: 2, Role: "manager"}, {ID: 1, Role: "owner", Admin: 1}} {
		form, err := a.accountForm(t.Context(), u, 5)
		profile := str(form, "profile")
		if err != nil || !strings.Contains(profile, "Salon") || !strings.Contains(profile, `data-provider-logo="plex"`) || strings.Contains(profile, "plex:") {
			t.Fatal("unexpected profile source", err)
		}
	}
	p := panel{lang: "en"}
	p.sourceBadge(p.accountSource(M{"libraryProvider": "jellyfin", "origin": "<Cinema>"}))
	if !strings.Contains(p.String(), "Imported account · Jellyfin") || !strings.Contains(p.String(), "&lt;Cinema&gt;") {
		t.Fatal("escaped translated origin missing")
	}
}

func TestDirectoryLinkedIdentity(t *testing.T) {
	root := M{"users": []M{{"id": 1}, {"id": 2, "oidcManaged": 0}, {"id": 3, "oidcManaged": 1}}}
	addDirectorySources(root, "en")
	sources := viewRows(root, "directoryOrigins")
	if len(sources) != 2 || sources[0]["key"] != "local" || sources[0]["detail"] != "Local account" ||
		sources[1]["key"] != "oidc" || sources[0]["count"] != 2 || sources[1]["count"] != 2 {
		t.Fatal(sources)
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
