package core

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestMCPEditionLookup(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	ctx := t.Context()
	a.cfg.Offline = false
	for _, p := range []string{"google", "applebooks", "bnf", "hardcover", "openlibrary"} {
		if err := a.put(ctx, p, M{"enabled": p == "google", "key": "test-private-key"}); err != nil {
			t.Fatal(err)
		}
	}
	var calls atomic.Int32
	a.client.Transport = artTransport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.URL.Host != "www.googleapis.com" || r.URL.Query().Get("q") != "isbn:9782221127483" {
			t.Error("wrong service or query")
		}
		body := `{"items":[{"id":"other","volumeInfo":{"title":"L'Étoile","authors":["A. Auteur"],"industryIdentifiers":[{"type":"ISBN_13","identifier":"9782070368228"}]}},{"id":"ok","volumeInfo":{"title":"L'Étoile","authors":["A. Auteur"],"publisher":"Exemple","pageCount":135,"description":"<b>Un voyage</b> au pays des étoiles.","language":"fr","imageLinks":{"thumbnail":"https://books.google.com/books/content?id=ok&img=1&key=test-private-key"},"industryIdentifiers":[{"type":"ISBN_13","identifier":"9782221127483"}]}}]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})
	b := shape(M{"id": "grimmory:secret", "title": "L'Étoile", "author": "A. Auteur", "isbn": "9782221127483", "description": "private-note", "opdsFiles": "private-network"})
	if e := a.saveBooks(ctx, []M{b}); e != nil {
		t.Fatal(e)
	}
	if e := a.exec(ctx, "INSERT INTO library(origin,book_id,format) VALUES('grimmory','grimmory:secret','book')"); e != nil {
		t.Fatal(e)
	}
	key := str(call(t, a, "Admin", "mcp/access", M{"mode": "propose"}, 200), "key")
	rpc := func(name string, args M, ok bool) M {
		t.Helper()
		msg := M{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": M{"name": name, "arguments": args}}
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(encoded(msg)))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		body := w.Body.String()
		for _, s := range []string{"test-private-key", "private-note", "private-network", "grimmory:secret", "https://"} {
			if strings.Contains(body, s) {
				t.Fatal("data leaked", s)
			}
		}
		res := obj(decode(body)["result"])
		if w.Code != 200 || (res["structuredContent"] != nil) != ok {
			t.Fatalf("%s: %d %s", name, w.Code, body)
		}
		return obj(res["structuredContent"])
	}
	rpc("search_library", M{"missing": "password"}, false)
	list := asList(rpc("search_library", M{"query": "Etoile", "missing": "cover"}, true)["items"])
	if len(list) != 1 || !among("publisher", stringsOf(obj(list[0])["missingFields"])...) {
		t.Fatal(list)
	}
	if len(asList(rpc("search_library", M{"query": "Etoile", "missing": "isbn"}, true)["items"])) != 0 {
		t.Fatal("wrong gaps")
	}
	ref := obj(list[0])["record"]
	q := M{"record": ref}
	rpc("lookup_metadata", q, false)
	rpc("book_details", q, true)
	call(t, a, "Alice", "mcp/access", M{"mode": "lookup", "online": true}, 403)
	call(t, a, "Admin", "mcp/access", M{"mode": "lookup", "online": true}, 200)
	rpc("lookup_metadata", combine(q, M{"url": "http://unexpected.test"}), false)
	rpc("lookup_metadata", M{"record": text(ref) + "x"}, false)
	if calls.Load() != 0 {
		t.Fatal("unexpected outbound request")
	}
	result := rpc("lookup_metadata", q, true)
	editions := asList(result["editions"])
	if len(editions) != 1 || obj(editions[0])["match"] != "isbn" || obj(editions[0])["coverRef"] == nil || obj(editions[0])["source"] != "google" || obj(editions[0])["pages"] != "135" || obj(editions[0])["description"] != "Un voyage au pays des étoiles." {
		t.Fatal(result)
	}
	if !yes(obj(rpc("book_details", q, true)["lookup"])["cached"]) || !yes(obj(rpc("lookup_metadata", q, true)["lookup"])["cached"]) || calls.Load() != 1 {
		t.Fatal("cache missing")
	}
	proposal := M{"record": ref, "reason": "Même ISBN", "coverRef": obj(editions[0])["coverRef"], "publisher": "Exemple", "pages": "135", "language": "fr", "description": obj(editions[0])["description"], "confidence": 96}
	for _, bad := range []M{{"coverRef": "ext.x"}, {"pages": "-1"}, {"language": "xx-invalid"}, {"description": "<script>"}, {"isbn": "9782070368228"}} {
		rpc("propose_metadata", combine(proposal, bad), false)
	}
	rpc("propose_metadata", proposal, true)
	changes := asList(call(t, a, "Admin", "mcp/inbox", nil, 200)["inbox"])
	if len(changes) != 1 || obj(changes[0])["approved"] == true || strings.Contains(encoded(changes), "test-private-key") || !strings.Contains(encoded(changes), "books.google.com") {
		t.Fatal("missing or unsafe proposal")
	}
	if view := call(t, a, "Lecteur", "state", nil, 200); view["annotations"] != nil {
		t.Fatal("premature changes")
	}
	call(t, a, "Admin", "mcp/review", M{"id": obj(changes[0])["id"], "decision": "accept"}, 200)
	applied := obj(obj(call(t, a, "Lecteur", "state", nil, 200)["annotations"])["grimmory:book:grimmory:secret"])
	if applied["pages"] != "135" || applied["description"] != proposal["description"] || applied["cover"] == nil || applied["publisher"] != "Exemple" {
		t.Fatal("missing changes")
	}
	call(t, a, "Admin", "mcp/access", M{"mode": "lookup", "online": false}, 200)
	rpc("lookup_metadata", q, false)
	if len(asList(rpc("book_details", q, true)["editions"])) > 0 || calls.Load() != 1 {
		t.Fatal("external cache after opt-out")
	}
}

func TestMCPMatchBoundaries(t *testing.T) {
	b := M{"title": "Alpha", "author": "Alex Durant", "seriesNumber": "4", "language": "fr", "isbn": "9782221127483", "year": "2019"}
	for _, m := range []M{{"title": "Autre"}, {"author": "Julien Martin"}, {"seriesNumber": "5"}, {"language": "anglais"}, {"isbn": "9782070368228"}, {"preferred": "audio"}} {
		if mcpMatch(b, combine(b, m), "book") != "" {
			t.Fatal(m)
		}
	}
	if mcpMatch(combine(b, M{"isbn": ""}), b, "book") != "title_author" || mcpMatch(combine(b, M{"isbn": "", "author": "Inconnu(e)"}), b, "book") != "" {
		t.Fatal("wrong evidence")
	}
	for _, url := range []string{"https://example.org/a", "https://covers.openlibrary.org/b/id/99-M.jpg?key=abc", "http://books.google.com/books/content?id=x&img=1"} {
		if mcpCachedCover(combine(b, M{"cover": url})) != "" {
			t.Fatal("unsafe cover", url)
		}
	}
	if mcpCachedCover(combine(b, M{"cover": "https://covers.openlibrary.org/b/id/99-M.jpg?default=false"})) != "https://covers.openlibrary.org/b/id/99-M.jpg" {
		t.Fatal("openlibrary")
	}
}

func TestMCPIllustrationWithoutISBN(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	b := shape(M{"id": "grimmory:story", "title": "Un conte", "author": "Jean Exemple", "language": "Français"})
	c := shape(M{"id": "apple:840", "title": "Un conte", "author": "Jean Exemple", "language": "fr", "year": "2018", "publisher": "Éditions Test", "isbn": "9782221127483", "cover": "https://is1-ssl.mzstatic.com/image/thumb/840.jpg"})
	if e := a.saveBooks(ctx, []M{b, c}); e != nil {
		t.Fatal(e)
	}
	if e := a.exec(ctx, "INSERT INTO library(origin,book_id,format) VALUES('grimmory','grimmory:story','book')"); e != nil {
		t.Fatal(e)
	}
	key := str(call(t, a, "Admin", "mcp/access", M{"mode": "propose"}, 200), "key")
	gaps := func() []any {
		result, e := a.mcpSearch(ctx, "search_library", M{"query": "Un conte", "missing": "cover"})
		if e != nil {
			t.Fatal(e)
		}
		return asList(result["items"])
	}
	ref := obj(gaps()[0])["record"]
	data, e := a.mcpDetails(ctx, M{"record": ref}, false, digest(key))
	if e != nil || len(asList(data["editions"])) != 1 {
		t.Fatal(data, e)
	}
	candidate := obj(asList(data["editions"])[0])
	if candidate["coverRef"] != nil || candidate["illustrationRef"] == nil || candidate["match"] != "title_author" {
		t.Fatal(candidate)
	}
	propose := func(changes M) error {
		_, e := a.mcpPropose(ctx, []any{combine(M{"record": ref, "reason": "Même auteur et même titre", "confidence": float64(80)}, changes)}, digest(key))
		return e
	}
	token := candidate["illustrationRef"]
	if propose(M{"coverRef": token, "isbn": c["isbn"]}) == nil || propose(M{"illustrationRef": token, "isbn": c["isbn"]}) == nil {
		t.Fatal("unverified ISBN accepted")
	}
	if err := propose(M{"illustrationRef": token}); err != nil {
		t.Fatal(err)
	}
	suggestion := obj(asList(call(t, a, "Admin", "mcp/inbox", nil, 200)["inbox"])[0])
	if obj(suggestion["evidence"])["signal"] != "illustration" || obj(suggestion["changes"])["isbn"] != nil {
		t.Fatal(suggestion)
	}
	call(t, a, "Admin", "mcp/review", M{"ids": []any{suggestion["id"]}, "confirm": true, "decision": "accept"}, 400)
	if len(gaps()) != 1 {
		t.Fatal("automatic acceptance")
	}
	call(t, a, "Admin", "mcp/review", M{"id": suggestion["id"], "decision": "accept"}, 200)
	if len(gaps()) != 0 {
		t.Fatal("approved cover still missing")
	}
	call(t, a, "Admin", "mcp/review", M{"id": suggestion["id"], "decision": "undo"}, 200)
	if len(gaps()) != 1 {
		t.Fatal("could not undo")
	}
}
