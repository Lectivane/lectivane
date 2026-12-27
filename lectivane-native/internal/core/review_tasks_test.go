package core

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReviewActionLimits(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	seedAnalysis(t, a, 14)
	body := M{"scope": "selection", "selected": []M{{"id": "grimmory:sample5", "origin": "grimmory", "format": "book"}}}
	for _, op := range []string{"mcp/task", "mcp/analyze"} {
		call(t, a, "Lecteur", op, body, 403)
		call(t, a, "Alice", op, body, 403)
		call(t, a, "Admin", op, M{"scope": "all", "prompt": "Free text"}, 400)
		call(t, a, "Admin", op, M{"scope": "selection", "selected": []M{{"origin": "personal:4", "format": "book", "id": "grimmory:sample5"}}}, 400)
		call(t, a, "Admin", op, M{"scope": "selection"}, 400)
	}
	if s := call(t, a, "Admin", "mcp/analyze", body, 200); number(s["total"]) != 1 || number(s["added"]) != 1 {
		t.Fatal(s)
	}
	call(t, a, "Admin", "mcp/task", body, 403)
	call(t, a, "Admin", "mcp/access", M{"mode": "read"}, 200)
	call(t, a, "Admin", "mcp/task", body, 403)
	token := str(call(t, a, "Admin", "mcp/access", M{"mode": "propose"}, 200), "key")
	callTool := func(name string, args M, fail bool) M {
		t.Helper()
		req := httptest.NewRequest("POST", "/mcp", strings.NewReader(encoded(M{"jsonrpc": "2.0", "id": 9, "method": "tools/call", "params": M{"name": name, "arguments": args}})))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		out := obj(decode(w.Body.String())["result"])
		if w.Code != 200 || len(out) == 0 || yes(out["isError"]) != fail || strings.Contains(w.Body.String(), "grimmory:") {
			t.Fatalf("invalid response %d %s", w.Code, name)
		}
		return obj(out["structuredContent"])
	}
	task := func(b M) M { return call(t, a, "Admin", "mcp/task", b, 200) }
	if yes(task(body)["active"]) {
		t.Fatal("already reviewed")
	}
	if err := a.exec(ctx, "INSERT INTO library(origin,book_id,format) VALUES('personal:4','grimmory:sample3','book')"); err != nil {
		t.Fatal(err)
	}
	if count := number(task(M{"scope": "all"})["total"]); count != 17 {
		t.Fatal(count)
	}
	call(t, a, "Admin", "mcp/task", M{"scope": "selection", "selected": body["selected"]}, 409)
	next := callTool("review_next", M{}, false)
	claim := str(next, "lease")
	holders := asList(next["items"])
	if len(holders) != reviewSize || claim == "" {
		t.Fatal("no batch")
	}
	if !yes(callTool("review_next", M{}, false)["busy"]) {
		t.Fatal("replayed batch")
	}
	p := M{"record": obj(holders[0])["record"], "confidence": 94, "author": "Lucie Martin-Duval", "reason": "Test"}
	for _, bad := range []M{{"record": "2.invalid"}, {"isbn": "9782221127483"}, {"coverRef": "1.forbidden"}, {"url": "test"}, {"confidence": 101}} {
		callTool("review_submit", M{"lease": claim, "items": []M{combine(p, bad)}}, true)
	}
	good := M{"lease": claim, "items": []M{p}}
	if number(callTool("review_submit", good, false)["count"]) != 1 {
		t.Fatal("suggestion")
	}
	callTool("review_submit", good, true)
	if s := task(M{"scope": "status"}); number(s["processed"]) != 8 || number(s["added"]) != 1 {
		t.Fatal(s)
	}
	if len(obj(call(t, a, "Lecteur", "state", nil, 200)["annotations"])) > 0 {
		t.Fatal("not approved")
	}
	next = callTool("review_next", M{}, false)
	if err := a.exec(ctx, "DELETE FROM library WHERE rowid=?", mcpRow(str(obj(asList(next["items"])[0]), "record"))); err != nil {
		t.Fatal(err)
	}
	stale := combine(p, M{"record": obj(asList(next["items"])[0])["record"]})
	if number(callTool("review_submit", M{"lease": next["lease"], "items": []M{stale}}, false)["count"]) != 0 {
		t.Fatal("removed item")
	}
	next = callTool("review_next", M{}, false)
	task(M{"scope": "stop"})
	callTool("review_submit", M{"lease": next["lease"], "items": []M{}}, true)
	task(M{"scope": "missing"})
	call(t, a, "Admin", "mcp/access", M{"mode": "off"}, 200)
	if yes(task(M{"scope": "status"})["active"]) {
		t.Fatal("revocation")
	}
}

func TestOldUnknownGenreNotActionable(t *testing.T) {
	raw := encoded(M{"author": "Inconnu(e)", "title": "Les Eddas"})
	old := M{"origin": "grimmory", "book_id": "one", "format": "book", "engine": "local", "current": raw, "evidence": encoded(M{"signal": "author"}), "fingerprint": mcpFingerprint("grimmory", "one", "book", decode(raw))}
	if validProposal(old) {
		t.Fatal("should reject a placeholder vote")
	}
	old["approved"] = 1
	if !validProposal(old) {
		t.Fatal("keep undo available")
	}
}
func TestImportedCreditsMatchOnlyCorrectVolume(t *testing.T) {
	s := &shelfSeries{name: "Jidéhem, André Franquin, Frédéric Jannin - Gaston", author: "Auteur inconnu"}
	terms := referenceQueries(s, "1", "")
	if len(terms) != 2 || terms[0] != "Gaston Tome 1" || terms[1] != "Gaston 01 Franquin" || referenceQueries(s, "1", "Premières gaffes")[0] != "Premières gaffes" {
		t.Fatal(terms)
	}
	b := M{"seriesName": "Gaston", "seriesNumber": "7", "author": "André Franquin", "formats": []string{"book"}}
	if !referenceMatchesVolume(s, "7", "book", b) {
		t.Fatal("credit")
	}
	for _, bad := range []M{{"seriesNumber": "6"}, {"author": "Inconnu(e)"}, {"author": "André F."}, {"seriesName": "Autre Gaston"}, {"provisional": true}} {
		if referenceMatchesVolume(s, "7", "book", combine(b, bad)) {
			t.Fatal(bad)
		}
	}
	s.separate = true
	if referenceQueries(s, "1", "")[0] != s.name+" Tome 1" {
		t.Fatal("explicit separation ignored")
	}
	if referenceMatchesVolume(s, "7", "book", b) {
		t.Fatal("explicit separation")
	}
}
