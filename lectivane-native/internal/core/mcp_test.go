package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMCPIsolatedWorkflow(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	secret := "private-network-marker"
	if err := a.put(ctx, "grimmory", M{"enabled": true, "password": secret, "url": "https://example.invalid"}); err != nil {
		t.Fatal(err)
	}
	b := shape(M{"id": "grimmory:test", "title": "L'Étoile", "author": "A. Auteur", "isbn": "9782221127483", "description": secret, "cover": "https://internal.invalid/" + secret})
	refBook := shape(M{"id": "apple:1234", "title": "L'Étoile", "author": "A. Auteur", "isbn": "9782221127483", "cover": "https://is1-ssl.mzstatic.com/image/thumb/test.jpg"})
	if e := a.saveBooks(ctx, []M{b, refBook, shape(M{"id": "personal:test", "title": "L'Étoile " + secret})}); e != nil {
		t.Fatal(e)
	}
	if e := a.exec(ctx, "INSERT INTO library(origin,book_id,format) VALUES('grimmory','grimmory:test','book'),('personal:4','personal:test','book')"); e != nil {
		t.Fatal(e)
	}
	var original string
	if err := a.db.QueryRow("SELECT data FROM books WHERE id='grimmory:test'").Scan(&original); err != nil {
		t.Fatal(err)
	}
	var key string
	rpc := func(method string, p M, want int) M {
		t.Helper()
		msg := M{"jsonrpc": "2.0", "method": method, "params": p}
		if method != "notifications/initialized" {
			msg["id"] = 91
		}
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(encoded(msg)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+key)
		if method == "browser" {
			req.Header.Set("Origin", "https://example.com")
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		if w.Code != want || strings.Contains(w.Body.String(), secret) || strings.Contains(w.Body.String(), "grimmory:test") {
			t.Fatalf("%s: wrong status or private data (%d)", method, w.Code)
		}
		return decode(w.Body.String())
	}
	rpc("initialize", nil, 404)
	call(t, a, "Alice", "mcp/access", M{"mode": "propose"}, 403)
	call(t, a, "Lecteur", "mcp/access", M{"mode": "propose"}, 403)
	read := str(call(t, a, "Admin", "mcp/access", M{"mode": "read"}, 200), "key")
	rpc("initialize", nil, 401)
	key = read
	rpc("browser", nil, 403)
	if str(obj(rpc("initialize", M{"protocolVersion": "2025-06-18"}, 200)["result"]), "protocolVersion") != "2025-06-18" {
		t.Fatal("version")
	}
	rpc("notifications/initialized", nil, 202)
	if len(asList(obj(rpc("tools/list", M{}, 200)["result"])["tools"])) != 3 {
		t.Fatal("not read-only")
	}
	tool := func(name string, args M) M { return rpc("tools/call", M{"name": name, "arguments": args}, 200) }
	for _, name := range []string{"propose_metadata", "download", "sync", "send", "mcp/review", "library/space"} {
		if tool(name, M{})["error"] == nil {
			t.Fatal(name)
		}
	}
	write := str(call(t, a, "Admin", "mcp/access", M{"mode": "propose"}, 200), "key")
	rpc("ping", nil, 401)
	key = write
	for _, who := range []string{"Admin", "Alice", "Lecteur"} {
		state := call(t, a, who, "state", nil, 200)
		if (state["mcp"] != nil) != (who == "Admin") || strings.Contains(encoded(state), write) || strings.Contains(encoded(state), digest(write)) {
			t.Fatal("wrong visibility", who)
		}
	}
	get := func(name, query string) M {
		t.Helper()
		out := obj(tool(name, M{"query": query})["result"])
		items := asList(obj(out["structuredContent"])["items"])
		if len(items) != 1 {
			t.Fatal(name, len(items))
		}
		return obj(items[0])
	}
	rec := get("search_library", "etoile")
	ref := get("find_metadata", "9782221127483")
	if ref["coverRef"] == nil || rec["record"] == nil {
		t.Fatal("missing identifiers")
	}
	args := M{"record": rec["record"], "category": "bd", "collection": "Aventures", "reason": "Édition illustrée", "coverRef": ref["coverRef"]}
	for _, bad := range []M{{"cover": "https://private.invalid"}, {"isbn": "9782221127484"}, {"record": "bogus"}, {"category": "audio"}, {"path": "any"}} {
		if !yes(obj(tool("propose_metadata", combine(args, bad))["result"])["isError"]) {
			t.Fatal(bad)
		}
	}
	if yes(obj(tool("propose_metadata", args)["result"])["isError"]) {
		t.Fatal("cannot suggest")
	}
	if !yes(obj(tool("propose_metadata", args)["result"])["isError"]) {
		t.Fatal("overwritten pending proposal")
	}
	state := call(t, a, "Admin", "state", nil, 200)
	if state["annotations"] != nil || state["virtualCollections"] != nil || number(obj(state["mcp"])["pending"]) != 1 {
		t.Fatal("not pending")
	}
	change := M{"id": 1, "decision": "accept"}
	call(t, a, "Alice", "mcp/review", change, 403)
	call(t, a, "Admin", "mcp/review", change, 200)
	call(t, a, "Admin", "mcp/review", change, 404)
	reader := call(t, a, "Lecteur", "state", nil, 200)
	if got := stringsOf(reader["virtualCollections"]); len(got) != 1 || got[0] != "Aventures" {
		t.Fatal("approved collection", got)
	}
	applied := obj(obj(reader["annotations"])["grimmory:book:grimmory:test"])
	if applied["category"] != "bd" || applied["collection"] != "Aventures" || applied["cover"] != refBook["cover"] || applied["reason"] != nil {
		t.Fatal("bad projection", applied)
	}
	var nowData string
	if err := a.db.QueryRow("SELECT data FROM books WHERE id='grimmory:test'").Scan(&nowData); err != nil || nowData != original {
		t.Fatal("source changed")
	}
	call(t, a, "Admin", "mcp/review", M{"id": 1, "decision": "undo"}, 200)
	if after := call(t, a, "Lecteur", "state?libraryVersion="+str(reader, "libraryVersion"), nil, 200); after["annotations"] != nil || after["virtualCollections"] != nil {
		t.Fatal("undo")
	}
	batch := func(items ...M) bool {
		return yes(obj(tool("propose_metadata_batch", M{"items": items})["result"])["isError"])
	}
	scored := combine(args, M{"confidence": 93})
	if !batch(args) || !batch(combine(args, M{"confidence": 101})) || !batch(combine(args, M{"confidence": 80.5})) || !batch(scored, scored) {
		t.Fatal("invalid batch accepted")
	}
	if batch(scored) {
		t.Fatal("submission failed or prior batch partially persisted")
	}
	inbox := asList(call(t, a, "Admin", "mcp/inbox", nil, 200)["inbox"])
	if len(inbox) != 1 || number(obj(inbox[0])["confidence"]) != 93 || obj(inbox[0])["engine"] != "mcp" {
		t.Fatal(inbox)
	}
	call(t, a, "Admin", "mcp/access", M{"mode": "off"}, 200)
	rpc("ping", nil, 404)
}
