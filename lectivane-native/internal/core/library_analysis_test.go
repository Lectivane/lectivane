package core

import (
	"fmt"
	"net/http"
	"testing"
)

func seedAnalysis(t *testing.T, a *App, missing int) {
	t.Helper()
	var books []M
	for i := 1; i <= 4+missing; i++ {
		genre := ""
		if i <= 4 {
			genre = "Fantastique"
		}
		books = append(books, shape(M{"id": fmt.Sprintf("grimmory:sample%d", i), "title": fmt.Sprintf("Le secret des îles · Tome %d", i), "author": "Lucie Martin", "seriesName": "Le secret des îles", "seriesNumber": fmt.Sprint(i), "genre": genre, "formats": []string{"book"}}))
	}
	ctx := t.Context()
	if err := a.saveBooks(ctx, books); err != nil {
		t.Fatal(err)
	}
	for _, book := range books {
		if err := a.exec(ctx, "INSERT INTO library(origin,book_id,format) VALUES('grimmory',?,'book')", book["id"]); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLibraryAnalysisAndReview(t *testing.T) {
	a := communityApp(t)
	a.client.Transport = artTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected network request")
		return nil, nil
	})
	seedAnalysis(t, a, 3)
	if err := a.exec(t.Context(), "INSERT INTO library(origin,book_id,format) VALUES('personal:4','grimmory:sample5','book')"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Alice", "Lecteur"} {
		call(t, a, name, "mcp/analyze", M{}, 403)
		call(t, a, name, "mcp/inbox", nil, 403)
	}
	run := func() M { return call(t, a, "Admin", "mcp/analyze", M{}, 200) }
	inbox := func() []any { return asList(call(t, a, "Admin", "mcp/inbox", nil, 200)["inbox"]) }
	annotations := func() M { return obj(call(t, a, "Lecteur", "state", nil, 200)["annotations"]) }
	res := run()
	if number(res["total"]) != 7 || number(res["added"]) != 3 || number(res["high"]) != 3 {
		t.Fatal(res)
	}
	if number(run()["added"]) != 0 || len(annotations()) != 0 {
		t.Fatal("automatic change or duplicate")
	}
	rows := inbox()
	if len(rows) != 3 {
		t.Fatal(rows)
	}
	ids := []int64{}
	for _, v := range rows {
		r := obj(v)
		if !yes(r["valid"]) || r["engine"] != "local" || number(r["confidence"]) != 90 || obj(r["evidence"])["signal"] != "series" || obj(r["changes"])["genre"] != "Fantastique" {
			t.Fatal(r)
		}
		ids = append(ids, number(r["id"]))
	}
	review := func(b M, code int) { call(t, a, "Admin", "mcp/review", b, code) }
	review(M{"ids": ids, "decision": "accept"}, 400)
	review(M{"ids": []int64{ids[0], ids[0]}, "decision": "accept", "confirm": true}, 400)
	accept := M{"ids": ids, "decision": "accept", "confirm": true}
	call(t, a, "Alice", "mcp/review", accept, 403)
	// Simulate a change to the last record. Nothing earlier in the batch can stick.
	if err := a.exec(t.Context(), "UPDATE books SET data=json_set(data,'$.genre','Roman') WHERE id=(SELECT book_id FROM mcp_annotations WHERE id=?)", ids[2]); err != nil {
		t.Fatal(err)
	}
	review(accept, 409)
	if len(annotations()) != 0 {
		t.Fatal("partial acceptance")
	}
	review(M{"id": ids[2], "decision": "reject"}, 200)
	accepted := ids[:2]
	review(M{"ids": accepted, "decision": "accept", "confirm": true}, 200)
	if len(annotations()) != 2 || number(run()["protected"]) != 2 {
		t.Fatal("approved projections missing")
	}
	var edits, access int
	if err := a.db.QueryRow("SELECT (SELECT count(*) FROM books WHERE id LIKE 'grimmory:sample%' AND json_extract(data,'$.genre')='Fantastique'),(SELECT count(*) FROM mcp_access)").Scan(&edits, &access); err != nil || edits != 4 || access != 0 {
		t.Fatal(err, edits, access)
	}
	review(M{"ids": accepted, "decision": "undo", "confirm": true}, 200)
	if len(annotations()) != 0 || number(run()["added"]) != 2 {
		t.Fatal("undo")
	}
	rows = inbox()
	review(M{"ids": []any{obj(rows[0])["id"], obj(rows[1])["id"]}, "decision": "reject", "confirm": true}, 200)
	if number(run()["dismissed"]) != 2 || len(inbox()) != 0 {
		t.Fatal("refusal not remembered")
	}
}

func TestAnalysisMCPFullCatalogue(t *testing.T) {
	a := communityApp(t)
	seedAnalysis(t, a, 19)
	call(t, a, "Admin", "mcp/analyze", M{}, 200)
	var offset int64
	seen := map[string]bool{}
	protected := 0
	for range 3 {
		list, err := a.mcpSearch(t.Context(), "search_library", M{"offset": offset})
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range list["items"].([]M) {
			key := str(v, "record")
			if seen[key] || key == "" {
				t.Fatal("duplicate or missing record")
			}
			seen[key] = true
			if yes(v["skipReview"]) {
				protected++
			}
		}
		if list["nextOffset"] == nil {
			break
		}
		offset = number(list["nextOffset"])
	}
	if len(seen) != 23 || protected != 19 {
		t.Fatal(len(seen), protected)
	}
}

func TestAnonymousBooksNeverTeachAnAuthorGenre(t *testing.T) {
	for _, name := range []string{"Inconnu(e)", "Auteur inconnu(e)", "Unknown author", "N/A", "Sans auteur"} {
		model := genreModel{}
		for _, title := range []string{"Guide C", "Guide C++", "Guide Java"} {
			model.learn(analysisFeatures(M{"title": title, "author": name, "genre": "Informatique"}, "book"))
		}
		test := analysisFeatures(M{"title": "Les Eddas", "author": name}, "book")
		if len(model) != 0 || test.author != "" || len(model.infer(test).changes) > 0 {
			t.Fatal(name)
		}
	}
}

func TestAnalysisMetadataGuards(t *testing.T) {
	b := M{"id": "local:x", "title": "Le Secret", "author": "Lucie Martin", "seriesName": "Les Îles", "seriesNumber": "1", "isbn": "9782221127483", "language": "fr"}
	other := combine(b, M{"id": "apple:123", "year": "2020", "genre": "Aventure"})
	suggest := func(items ...M) localSuggestion {
		var candidates []analysisBook
		for _, item := range items {
			candidates = append(candidates, analysisFeatures(item, "book"))
		}
		return editionSuggestion(analysisFeatures(b, "book"), candidates)
	}
	if s := suggest(other); s.confidence != 98 || s.changes["genre"] != "Aventure" || text(s.changes["year"]) != "2020" {
		t.Fatal(s)
	}
	for _, diff := range []M{{"author": "Jean Martin"}, {"title": "Un autre titre"}, {"seriesNumber": "2"}, {"language": "en"}, {"isbn": "9782070368228"}} {
		if s := suggest(combine(other, diff)); len(s.changes) != 0 {
			t.Fatal(diff, s)
		}
	}
	if s := suggest(other, combine(other, M{"genre": "Roman"})); len(s.changes) != 0 {
		t.Fatal("conflicting sources", s)
	}
	if s := suggest(combine(other, M{"isbn": ""})); s.confidence != 85 || s.changes["year"] != nil {
		t.Fatal(s)
	}
	if s := suggest(combine(other, M{"genre": "Manga"})); s.changes["category"] != "manga" {
		t.Fatal(s)
	}
	if s := suggest(combine(other, M{"genre": "Manga", "isbn": ""})); s.changes["category"] != nil {
		t.Fatal(s)
	}
	model := genreModel{}
	for range 5 {
		model.learn(analysisFeatures(other, "book"))
	}
	if s := model.infer(analysisFeatures(combine(b, M{"title": "La mer", "seriesNumber": "2"}), "book")); len(s.changes) != 0 {
		t.Fatal("duplicate votes", s)
	}
}
