package core

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestJellyfinBooksAndAccounts(t *testing.T) {
	a := directoryTestApp(t)
	ctx := t.Context()
	const base = "https://jelly.invalid"
	const uid = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const lib = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const title = "cccccccccccccccccccccccccccccccc"
	var auth, logout int
	incomplete := false
	a.client.Transport = artTransport(func(r *http.Request) (*http.Response, error) {
		h := r.Header.Get("Authorization")
		if r.URL.Host != "jelly.invalid" || !strings.HasPrefix(h, "MediaBrowser ") || strings.Contains(r.URL.RawQuery, "testtoken") {
			t.Error("wrong endpoint or headers")
		}
		if r.URL.Path != "/Users/AuthenticateByName" && !strings.Contains(h, `Token="testtoken"`) {
			t.Error("missing auth")
		}
		reply := func(value any) (*http.Response, error) { return artReply([]byte(encoded(value))), nil }
		switch r.URL.Path {
		case "/Users/AuthenticateByName":
			auth++
			var m M
			if json.NewDecoder(r.Body).Decode(&m) != nil || str(m, "Pw") != "secret" {
				t.Error("bad login")
			}
			return reply(M{"AccessToken": "testtoken", "User": M{"Id": uid, "Name": m["Username"], "Policy": M{"IsAdministrator": m["Username"] == "Manager", "EnableContentDownloading": m["Username"] == "Catalogue"}}})
		case "/UserViews":
			if r.URL.Query().Get("userId") != uid {
				t.Error("unscoped views")
			}
			return reply(M{"Items": []M{{"Id": title, "Name": "Films", "CollectionType": "movies"}, {"Id": lib, "Name": "BD", "CollectionType": "books"}}})
		case "/Items":
			if r.URL.Query().Get("ParentId") != lib || r.URL.Query().Get("UserId") != uid {
				t.Error("incorrect library")
			}
			if incomplete {
				return reply(M{"Items": []M{}, "TotalRecordCount": 1})
			}
			return reply(M{"Items": []M{{"Id": title, "Type": "Book", "Name": "Échantillon", "Overview": "Résumé", "People": []M{{"Name": "Noé", "Type": "Author"}}, "ProviderIds": M{"ISBN": "9782749965123"}, "ImageTags": M{"Primary": "v1"}, "MediaSources": []M{{"Path": "/private/sample.pdf", "Size": 123}}},
				{"Id": uid, "Type": "AudioBook", "Name": "Audio", "CanDownload": false, "Container": "m4b", "RunTimeTicks": 250000000}}, "TotalRecordCount": 2})
		case "/Users":
			return reply([]M{{"Id": uid, "Name": "Noé"}, {"Id": lib, "Name": "Bloqué", "Policy": M{"IsDisabled": true}}})
		case "/Sessions/Logout":
			logout++
			return reply(M{})
		default:
			t.Errorf("unexpected %s", r.URL.Path)
			return reply(nil)
		}
	})
	c, e := a.serviceConfig("jellyfin", M{"url": base, "enabled": true, "username": "Catalogue", "password": "secret", "shareFiles": true})
	if e != nil {
		t.Fatal(e)
	}
	books, report, e := a.inventory(ctx, "jellyfin", c, false)
	if e != nil || len(books) != 2 || len(asList(report["libraries"])) != 1 {
		t.Fatal(e, report, len(books))
	}
	if str(books[0], "author") != "Noé" || !strings.Contains(str(books[0], "opdsCover"), "tag=v1") || strings.Contains(encoded(books), "/private") || len(asList(books[0]["opdsFiles"])) != 1 || books[1]["opdsFiles"] != nil {
		t.Fatal(books)
	}
	if err := a.put(ctx, "jellyfin", c); err != nil {
		t.Fatal(err)
	}
	if err := a.replaceInventory(ctx, "jellyfin", c, books, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := a.assetHeaders(ctx, c, true); err != nil || auth != 1 {
		t.Fatal("bad token reuse", auth, err)
	}
	if _, err := a.assetHeaders(ctx, combine(c, M{"username": "Noé"}), true); err == nil {
		t.Fatal("download permission ignored")
	}
	incomplete = true
	if _, _, err := a.inventory(ctx, "jellyfin", c, false); err == nil {
		t.Fatal("incomplete sync")
	}
	if _, err := a.one(ctx, "SELECT 1 FROM library WHERE origin='jellyfin'"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.directory(ctx, "jellyfin", base, "Noé", "secret"); err == nil {
		t.Fatal("reader directory")
	}
	list, _, err := a.directory(ctx, "jellyfin", base, "Manager", "secret")
	if err != nil || len(list) != 2 || !list[0].inactive || list[1].inactive {
		t.Fatal(list, err)
	}
	if id, err := a.remoteSubject(ctx, "jellyfin", base, "Noé", "secret"); err != nil || id != uid || logout != 3 {
		t.Fatal(id, err, logout)
	}
	only, err := a.serviceConfig("jellyfin", M{"enabled": false, "url": base, "accountsOnly": true, "allowLogin": true})
	if err != nil || !libraryProvider("jellyfin", only) || enabled(only, "jellyfin") {
		t.Fatal("accounts-only mode", err)
	}
}
func TestPlexApprovalMembershipAndSessions(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	a.cfg.Offline = false
	ctx := t.Context()
	manager := user{ID: 2, Role: "manager"}
	machine := "serverABC"
	a.client.Transport = artTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "plex.tv" && r.URL.Host != "clients.plex.tv" || r.Header.Get("X-Plex-Client-Identifier") == "" {
			t.Error("unexpected host or client")
		}
		if !strings.Contains(r.URL.Path, "/pins") && r.Header.Get("X-Plex-Token") != "sampletoken" {
			t.Error("missing token")
		}
		var result any
		switch r.URL.Path {
		case "/api/v2/pins":
			if r.URL.Query().Get("strong") != "true" {
				t.Error("missing strong pin")
			}
			result = M{"id": 11, "code": "longtestcode"}
		case "/api/v2/pins/11":
			result = M{"id": 11, "authToken": "sampletoken"}
		case "/api/v2/user":
			result = M{"id": 99, "username": "Admin"}
		case "/api/v2/resources":
			result = []M{{"name": "Server", "provides": "server", "owned": true, "clientIdentifier": machine}, {"name": "Other", "provides": "server", "owned": false, "clientIdentifier": "otherABC"}}
		default:
			t.Error(r.URL.Path)
		}
		return artReply([]byte(encoded(result))), nil
	})
	req := func(w *httptest.ResponseRecorder) *http.Request {
		r := httptest.NewRequest("POST", "/api/plex/finish", nil)
		if w != nil {
			for _, c := range w.Result().Cookies() {
				r.AddCookie(c)
			}
		}
		return r
	}
	flow := func(u user, b M, ok bool) (M, *http.Request) {
		t.Helper()
		w := httptest.NewRecorder()
		v, e := a.plexStart(w, req(nil), u, b)
		if e != nil || !strings.HasPrefix(str(obj(v), "url"), "https://app.plex.tv/auth#?") {
			t.Fatal("start", e)
		}
		r := req(w)
		w = httptest.NewRecorder()
		in := M{"state": obj(v)["state"]}
		if _, e = a.plexFinish(w, req(nil), u, in); e == nil {
			t.Fatal("missing state cookie accepted")
		}
		out, e := a.plexFinish(w, r, u, in)
		if ok != (e == nil) {
			t.Fatal("finish", ok, e)
		}
		if _, e = a.plexFinish(httptest.NewRecorder(), r, u, in); e == nil {
			t.Fatal("replayed state")
		}
		if strings.Contains(encoded(out), "sampletoken") || strings.Contains(encoded(out), "serverABC") {
			t.Fatal("private fields")
		}
		return obj(out), req(w)
	}
	setup, r := flow(manager, nil, true)
	if len(asList(setup["servers"])) != 1 {
		t.Fatal("not owned")
	}
	ref := obj(asList(setup["servers"])[0])["ref"]
	if e := a.plexManage(r, manager, M{"action": "add", "state": setup["state"], "ref": ref, "label": "Salon"}); e != nil {
		t.Fatal(e)
	}
	if a.plexAvailable(ctx) {
		t.Fatal("no approval")
	}
	s, e := a.one(ctx, "SELECT id FROM community_servers WHERE provider='plex'")
	if e != nil {
		t.Fatal(e)
	}
	id := str(s, "id")
	call(t, a, "Bob", "plex/manage", M{"id": id, "action": "approve"}, 403)
	call(t, a, "Admin", "plex/manage", M{"id": id, "action": "approve"}, 200)
	if !a.plexAvailable(ctx) {
		t.Fatal("approved login unavailable")
	}
	view := obj(call(t, a, "Alice", "state", nil, 200)["community"])
	if len(asList(view["servers"])) != 0 || len(asList(view["identities"])) != 1 || strings.Contains(encoded(view), plexMachine(machine)) {
		t.Fatal("mixed identities with media")
	}
	flow(user{}, nil, false)
	if _, e := a.plexStart(httptest.NewRecorder(), req(nil), user{}, M{"ask": true, "source": id}); e == nil {
		t.Fatal("public request accepted")
	}
	// Only a privately invited reader is allowed to send an identity for review.
	invite := random()
	if e := a.exec(ctx, "INSERT INTO plex_invitations(source,manager,token_hash,expires) VALUES(?,2,?,?)", id, digest(invite), now()+day); e != nil {
		t.Fatal(e)
	}
	requested, _ := flow(user{}, M{"invite": invite}, true)
	flow(user{}, M{"invite": invite}, false)
	if !yes(requested["requested"]) {
		t.Fatal("no approval request")
	}
	q, e := a.one(ctx, "SELECT id FROM plex_requests")
	if e != nil {
		t.Fatal(e)
	}
	accept := M{"action": "accept", "id": id, "request": q["id"]}
	call(t, a, "Bob", "plex/manage", accept, 403)
	call(t, a, "Admin", "plex/manage", accept, 403)
	call(t, a, "Alice", "plex/manage", accept, 200)
	_, r = flow(user{}, nil, true)
	u, e := a.identity(r)
	if e != nil || u.ID < 6 || u.Admin != 0 || u.Library != id {
		t.Fatal("merged or elevated account", u, e)
	}
	if binding, e := a.resolveLogin(ctx, "Admin"); e != nil || binding.provider != "" {
		t.Fatal("Plex blocks local user")
	}
	machine = "removed"
	flow(user{}, nil, false)
	call(t, a, "Alice", "plex/manage", M{"id": id, "action": "remove", "confirm": true}, 200)
	if u, e = a.identity(r); e != nil || u.ID != 0 || a.plexAvailable(ctx) {
		t.Fatal("session not revoked", u, e)
	}
}
func TestGenericOPDS(t *testing.T) {
	a := directoryTestApp(t)
	ctx := t.Context()
	base := "https://library.invalid/feed"
	feed := `<feed><entry><id>urn:abc</id><title>Le livre</title><link href="/files/a.epub" type="application/epub+zip" rel="http://opds-spec.org/acquisition"/></entry></feed>`
	a.client.Transport = artTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != base {
			t.Error("URL rewritten")
		}
		return artReply([]byte(feed)), nil
	})
	c, err := a.serviceConfig("opds", M{"url": base, "enabled": true, "allowLogin": true})
	if err != nil || libraryProvider("opds", c) {
		t.Fatal("OPDS accounts", err)
	}
	books, _, err := a.inventory(ctx, "opds", c, false)
	if err != nil || len(books) != 1 || len(asList(books[0]["opdsFiles"])) != 1 {
		t.Fatal(books, err)
	}
	feed = `<feed><entry><id>urn:abc</id><title>Page suivante</title><link href="/list" type="application/atom+xml"/></entry></feed>`
	if _, _, err = a.inventory(ctx, "opds", c, false); err == nil {
		t.Fatal("navigation feed accepted")
	}
}
