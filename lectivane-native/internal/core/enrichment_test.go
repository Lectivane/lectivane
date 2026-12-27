package core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSeriesMetadataLanguagesAndRequests(t *testing.T) {
	a := testApp(t)
	id := createTestSeries(t, a)
	ctx := t.Context()
	cfg := M{"enabled": true, "key": "sample", "series": true}
	if e := a.put(ctx, "hardcover", cfg); e != nil {
		t.Fatal(e)
	}
	shelves, e := a.seriesSnapshot(ctx, 2, id)
	if e != nil {
		t.Fatal(e)
	}
	s := shelves[id]
	if s.lang != "fr" {
		t.Fatal("langue", s.lang)
	}
	seed := s.seed()
	named := M{"id": 32, "name": s.name, "author": M{"name": s.author}}
	if match, _ := identifySeries(s, seed, M{"named": []M{named}}); match != "32" {
		t.Fatal("nom", match)
	}
	if match, _ := identifySeries(s, seed, M{"named": []M{named, combine(named, M{"id": 44})}}); match != "" {
		t.Fatal("ambiguïté", match)
	}
	cover := "https://assets.hardcover.app/images/sample.jpg"
	fr := M{"id": 100, "title": "La traversée", "reading_format_id": 1, "language": M{"code2": "fr"}, "image": M{"url": cover}}
	work := M{"id": 9, "book": []M{combine(fr, M{"id": 99, "title": "Outro", "language": M{"code2": "pt"}}), fr}}
	hc := M{"id": 32, "name": s.name, "slug": "les-iles", "primary_books_count": 4, "is_completed": true}
	var links []any
	for n := 1; n <= 4; n++ {
		links = append(links, M{"position": n, "book": M{"id": n}})
	}
	links[3] = M{"position": 4, "book": work}
	links = append(links, M{"position": "4.5", "book": M{"id": 200}})
	data := assembleSeries(s, hc, links, seed, false)
	if !yes(data["complete"]) || number(data["through"]) != 4 {
		t.Fatal(data)
	}
	if assembleSeries(s, hc, links, seed, true) != nil {
		t.Fatal("association sans titre commun")
	}
	if yes(assembleSeries(s, combine(hc, M{"primary_books_count": 5}), links, seed, false)["complete"]) {
		t.Fatal("tome annoncé")
	}
	if e = a.exec(ctx, "INSERT INTO series_metadata VALUES(?,?,?,?,?,?,?)", id, "fr", s.identity(), encoded(data), now(), now()+day, "matched"); e != nil {
		t.Fatal(e)
	}
	shelf := obj(asList(call(t, a, "Alice", "series", nil, 200)["series"])[0])
	if !strings.Contains(encoded(shelf), "La traversée") || !strings.Contains(encoded(shelf), cover) || strings.Contains(encoded(shelf), "Outro") {
		t.Fatal(shelf)
	}
	call(t, a, "Alice", "series/batch", M{}, 403)
	call(t, a, "Alice", "series/enrich", M{"id": id, "force": true}, 403)
	payload := M{"id": id, "format": "book", "numbers": []string{"1", "4"}, "mail": false}
	call(t, a, "Alice", "series/request", payload, 200)
	row, e := a.one(ctx, requestSQL+" WHERE r.user_id=2")
	if e != nil || !strings.HasPrefix(str(row, "book_id"), "hcs:") || str(decode(row["data"]), "title") != "La traversée" {
		t.Fatal(e, row)
	}
	if e = a.put(ctx, "hardcover", combine(cfg, M{"series": false})); e != nil {
		t.Fatal(e)
	}
	if strings.Contains(encoded(call(t, a, "Bob", "series", nil, 200)), `"status":"matched"`) {
		t.Fatal("cache actif alors que désactivé")
	}
}
func TestManualReview(t *testing.T) {
	cases := []struct{ title, author, label, reason string }{
		{"Le Fou et l'Assassin, Intégrale 3", "Robin Hobb", "Hobb Robin Le Fou et lAssassin T03 FR EPUB", ""},
		{"Saga Legacy - Ghost, Acte 1 : Genesis", "Azra Reed", "Ghost T01 Genesis Azra Reed FR EPUB", ""},
		{"Tout sauf t’aimer", "Willa Everwick", "Tout sauf taimer FR EPUB", ""},
		{"Le Fou et l'Assassin, Intégrale 3", "Robin Hobb", "Le Fou et l'Assassin Robin Hobb T04 FR EPUB", "edition"},
		{"Le Fou et l'Assassin, Intégrale 3", "Robin Hobb", "Robin Hobb (38 ebooks) Le Fou et l'Assassin epub", "pack"},
		{"Le Fou et l'Assassin, Intégrale 3", "Robin Hobb", "Robin Hobb Le Fou et l'Assassin M4B", "format"},
		{"Dune", "Frank Herbert", "Le messie de Dune Frank Herbert FR EPUB", "edition"},
		{"Tout sauf t’aimer", "Willa Everwick", "Tout sauf t'aimer Max Exemple FR epub", "edition"},
		{"Insoumise", "Michèle Schueller", "L'insoumise du roi Soleil Jean Michel Riou FR EPUB", "edition"},
	}
	for _, tc := range cases {
		b := M{"title": tc.title, "author": tc.author}
		r := M{"source": "torrent", "provider": "prowlarr", "title": tc.label}
		result, reason := manualMatch(b, r, "book", tc.title, "fr")
		if reason != tc.reason || result.strict || reason == "" && (!yes(result.row["review"]) || result.row["language"] != "fr") {
			t.Error(tc.label, result, reason)
		}
	}
}
func TestIndexerFallbackAndApproval(t *testing.T) {
	a := testApp(t)
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		if strings.Contains(r.URL.Query().Get("query"), "Intégrale") {
			fmt.Fprint(w, "[]")
			return
		}
		fmt.Fprint(w, `[{"protocol":"torrent","title":"Robin Hobb Le fou et lAssassin T03 FR EPUB","downloadUrl":"https://test.invalid/a"},{"protocol":"torrent","title":"Le fou et lAssassin T03 Robin Hobb PT EPUB","downloadUrl":"https://test.invalid/b"}]`)
	}))
	defer srv.Close()
	call(t, a, "Admin", "services/prowlarr", M{"enabled": true, "key": "index", "url": srv.URL}, 200)
	call(t, a, "Admin", "policies/2", M{"book": "auto", "audio": "deny"}, 200)
	call(t, a, "Alice", "discovery/preferences", M{"language": "fr"}, 200)
	book := shape(M{"id": "hobb", "title": "Le Fou et l'Assassin, Intégrale 3", "author": "Robin Hobb"})
	if e := a.saveBooks(t.Context(), []M{book}); e != nil {
		t.Fatal(e)
	}
	result := call(t, a, "Alice", "suggestions", M{"id": "hobb", "format": "book"}, 200)
	rows := asList(result["rows"])
	if n.Load() > 3 || len(rows) != 1 || !yes(obj(rows[0])["review"]) || yes(obj(rows[0])["direct"]) || number(obj(result["excluded"])["language"]) != 1 {
		t.Fatal(result)
	}
	call(t, a, "Alice", "select", M{"ticket": obj(rows[0])["ticket"]}, 200)
	row, e := a.one(t.Context(), "SELECT status FROM requests WHERE book_id='hobb'")
	if e != nil || row["status"] != "pending" {
		t.Fatal(e, row)
	}
}
