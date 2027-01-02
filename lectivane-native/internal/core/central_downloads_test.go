package core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestOwnerFileChoice(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	b := M{"id": "dune", "format": "book", "note": "Édition française"}
	call(t, a, "Admin", "requests", b, 200)
	call(t, a, "Admin", "requests", b, 409)
	r, err := a.requestRow(ctx, 1)
	if err != nil || r["status"] != "waiting" || r["phase"] != nil || number(r["responsible"]) != 0 || str(r, "source") != "" {
		t.Fatal("expected a manual file choice without automatic selection", err, r["status"], r["phase"])
	}
	page := func(filter string) M {
		return call(t, a, "Admin", "state?tasks=requests&filter="+filter, nil, 200)
	}
	selected := page("waiting")
	html := str(obj(selected["taskPage"]), "html")
	assertTaskOutput(t, html, "Dune", "Édition française", "Fichier à choisir", "Choisissez un fichier", `data-action="choose"`, `!data-action="reject"`, "!Un administrateur doit", "!En attente de validation")
	assertTaskOutput(t, str(obj(page("pending")["taskPage"]), "html"), "!Dune")
	call(t, a, "Alice", "requests/1/releases", b, 403)
	call(t, a, "Admin", "requests/1/cancel", M{}, 200)
	// A reader cannot grant themselves an owner's workflow by posting role fields.
	call(t, a, "Local", "requests", M{"id": "dune", "format": "book", "role": "owner", "admin": true}, 200)
	assertTaskOutput(t, str(obj(page("pending")["taskPage"]), "html"), "Dune", `data-action="reject"`)
	if err = a.exec(ctx, `INSERT OR REPLACE INTO policies(user_id,rules,daily) VALUES(1,'{"audio":"deny","book":"request"}',1)`); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Admin", "requests", M{"id": "dune", "format": "audio"}, 403)
	call(t, a, "Admin", "requests", M{"title": "Test", "author": "Lou", "format": "book", "searchConfirmed": true}, 429)
}

func TestOwnerFileChoicePolicyChange(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	if err := a.exec(ctx, `INSERT OR REPLACE INTO policies(user_id,rules,daily) VALUES(1,'{"book":"auto"}',3)`); err != nil {
		t.Fatal(err)
	}
	b := M{"id": "dune", "format": "book", "deferChoice": true}
	call(t, a, "Local", "requests", b, 403)
	call(t, a, "Admin", "requests", b, 200)
	r, err := a.requestRow(ctx, 1)
	if err != nil || r["status"] != "waiting" || r["phase"] != nil {
		t.Fatal("deferral must not start a search when the policy changes", err, r["status"], r["phase"])
	}
}

func TestCentralDownloads(t *testing.T) {
	for _, tc := range []struct {
		name string
		uid  int64
	}{{"Alice", 2}, {"Local", 4}, {"Lecteur", 5}} {
		t.Run(tc.name, func(t *testing.T) {
			a := communityApp(t)
			a.cancel()
			a.wg.Wait()
			ctx := t.Context()
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			var hits atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				if r.Header.Get("X-Api-Key") != "owner-key" || r.URL.Path != "/api/v1/search" {
					t.Error("wrong service")
					w.WriteHeader(403)
					return
				}
				fmt.Fprint(w, `[{"protocol":"torrent","title":"Frank Herbert Dune FR PDF","size":43,"seeders":6,"downloadUrl":"https://index.invalid/central"}]`)
			}))
			defer server.Close()
			must(a.put(ctx, "prowlarr", M{"url": server.URL, "key": "owner-key", "enabled": true}))
			must(a.put(ctx, "torrent", M{"url": server.URL, "enabled": true}))
			must(a.exec(ctx, `INSERT INTO community_servers(id,provider,label,manager,url,approved) VALUES('private-test','kavita','Test',2,'https://library.invalid',1);
 INSERT INTO library_accounts VALUES(5,'private-test','url','u','Lou')`))
			must(a.exec(ctx, `INSERT OR REPLACE INTO policies(user_id,rules,daily) VALUES(?,'{"book":"auto","audio":"deny","torrent":"allow","distantResults":"confirm"}',3)`, tc.uid))
			// Imported accounts use a session, never a proxy identity.
			key := random()
			must(a.exec(ctx, "INSERT INTO sessions VALUES(?,5,?)", digest(key), now()+day))
			perform := func(name, op string, b M, want int) M {
				t.Helper()
				if name == "Lecteur" {
					return callWithAuth(t, a, "", key, op, b, want)
				}
				return call(t, a, name, op, b, want)
			}
			ask := M{"id": "dune", "format": "book"}
			state := perform(tc.name, "state", nil, 200)
			rules := obj(obj(state["policy"])["rules"])
			if !yes(state["requestOnly"]) || yes(state["prowlarr"]) || rules["book"] != "request" || rules["audio"] != "deny" || strings.Contains(encoded(state), server.URL) {
				t.Fatal("wrong central permissions")
			}
			perform(tc.name, "offers", M{"q": "Dune", "format": "book"}, 403)
			perform(tc.name, "suggestions", ask, 403)
			perform(tc.name, "select", M{"ticket": "invalid"}, 403)
			perform(tc.name, "requests", ask, 200)
			r, err := a.requestRow(ctx, 1)
			must(err)
			if r["status"] != "pending" || r["phase"] != nil || number(r["responsible"]) != 0 {
				t.Fatal("unexpected automatic selection", r["status"], r["phase"])
			}
			for _, who := range []string{"Alice", "Bob", tc.name} {
				perform(who, "requests/1/releases", ask, 403)
				perform(who, "requests/1/approve", M{"source": "torrent"}, 403)
				perform(who, "community/review", M{"request": 1, "action": "approve"}, 403)
			}
			if hits.Load() != 0 {
				t.Fatal("unapproved request contacted the owner's services")
			}
			results := call(t, a, "Admin", "requests/1/releases", ask, 200)
			rows := asList(results["rows"])
			if len(rows) != 1 || hits.Load() == 0 {
				t.Fatal("missing owner search", len(rows), results["errors"])
			}
			call(t, a, "Admin", "requests/1/approve", M{"ticket": obj(rows[0])["ticket"]}, 200)
			r, err = a.requestRow(ctx, 1)
			must(err)
			if r["status"] != "queued" || r["source"] != "torrent" {
				t.Fatal("owner approval", r["status"])
			}
			list := asList(perform(tc.name, "state", nil, 200)["requests"])
			if len(list) != 1 || obj(list[0])["chosenLabel"] != nil || obj(list[0])["source"] != nil || obj(list[0])["torrentClient"] != nil {
				t.Fatal("private release exposed")
			}
		})
	}
}

func TestRequestSelectedEditionToProwlarr(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	ctx := t.Context()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/api/v1/search" || r.Header.Get("X-Api-Key") != "owner-key" {
			t.Error("unexpected download or wrong service")
			w.WriteHeader(403)
			return
		}
		fmt.Fprint(w, `[{"protocol":"torrent","title":"Le Chat Sosuke Natsukawa 9782221279427 FR EPUB","size":43,"seeders":6,"downloadUrl":"https://index.invalid/central"}]`)
	}))
	defer server.Close()
	if err := a.put(ctx, "prowlarr", M{"url": server.URL, "key": "owner-key", "enabled": true}); err != nil {
		t.Fatal(err)
	}
	if err := a.put(ctx, "torrent", M{"url": server.URL, "enabled": true}); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Local", "discovery/preferences", M{"language": "fr"}, 200)
	original := a.client.Transport
	a.client.Transport = catalogueStub{}
	results := call(t, a, "Local", "search?q=Chat&format=all&category=all&lang=fr", nil, 200)
	a.client.Transport = original
	books := asList(results["books"])
	var id string
	for _, row := range books {
		if b := obj(row); b["isbn"] == "9782221279427" {
			id = str(b, "id")
		}
	}
	if id == "" || len(books) < 2 {
		t.Fatal("expected BnF and Apple Books editions", results)
	}
	call(t, a, "Local", "requests", M{"id": id, "format": "book", "note": "Édition française"}, 200)
	call(t, a, "Local", "requests/1/releases", M{}, 403)
	call(t, a, "Alice", "requests/1/releases", M{}, 403)
	if hits.Load() != 0 {
		t.Fatal("unauthorized indexer search")
	}
	// No client-supplied ISBN or author. Only the selected record can provide them.
	search := call(t, a, "Admin", "requests/1/releases", M{"q": "Le Chat"}, 200)
	rows := asList(search["rows"])
	if hits.Load() == 0 || len(rows) != 1 || obj(rows[0])["match"] != "ISBN identique" || str(obj(rows[0]), "ticket") == "" || strings.Contains(encoded(search), "index.invalid") {
		t.Fatal("incorrect edition or exposed download link", search)
	}
	r, err := a.requestRow(ctx, 1)
	if err != nil || r["book_id"] != id || r["status"] != "pending" || r["phase"] != nil {
		t.Fatal("search must preserve the pending edition", err, r["book_id"], r["status"])
	}
}

func TestCentralDelegation(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	sponsorReader(t, a, 4)
	call(t, a, "Local", "requests", M{"id": "dune", "format": "book"}, 200)
	check := func(expected int64) {
		t.Helper()
		r, e := a.requestRow(ctx, 1)
		if e != nil || number(r["responsible"]) != expected || r["status"] != "pending" || !a.access(ctx, 4).requestOnly {
			t.Fatal("changed route", e, expected, r["responsible"])
		}
	}
	check(0)
	call(t, a, "Alice", "community/review", M{"action": "approve", "request": 1}, 403)
	const path = "community/resources"
	call(t, a, "Admin", path, M{"manager": 2, "action": "delegate", "revision": 0}, 200)
	check(2)
	call(t, a, "Alice", path, M{"manager": 2, "action": "centralize", "revision": 1}, 403)
	call(t, a, "Admin", path, M{"manager": 2, "action": "centralize", "revision": 1}, 200)
	check(0)
	call(t, a, "Alice", "community/review", M{"action": "approve", "request": 1}, 403)
	call(t, a, "Admin", "requests/1/reject", M{}, 200)
}
