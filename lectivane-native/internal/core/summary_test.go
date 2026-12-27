package core

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSynopsisFeed(t *testing.T) {
	input := `<feed xmlns:dc="http://purl.org/dc/terms/">
 <entry><title>A</title><summary>Version 108252 - 2014-10-16 16:20:09 +0200</summary><content type="xhtml"><div xmlns="http://www.w3.org/1999/xhtml"><p>Une <em>maison</em>.</p><script>ne pas afficher</script><p>Une île.</p></div></content></entry>
 <entry><title>B</title><dc:description><![CDATA[<p>Le lac &amp; la mer</p>]]></dc:description><content>Autre texte</content></entry>
 <entry><title>C</title><summary>Texte local</summary><content>Ne pas remplacer</content></entry>
 <entry><title>D</title><content type="application/epub+zip">FICHIER</content></entry>
 <entry><title>E</title><content src="https://example.org/file">Lien externe</content></entry>
 </feed>`
	out, _, _, e := parseFeed("grimmory", "https://library.invalid/feed", []byte(input))
	if e != nil || len(out) != 5 {
		t.Fatal(e, len(out))
	}
	for i, want := range []string{"Une maison. Une île.", "Le lac & la mer", "Texte local", "", ""} {
		if got := str(out[i], "description"); got != want {
			t.Errorf("%d: %q, want %q", i, got, want)
		}
	}
}

func TestSynopsisMatches(t *testing.T) {
	b := shape(M{"title": "La Fille de l'assassin", "author": "Robin Hobb", "seriesNumber": "2", "seriesName": "Le fou et l’assassin"})
	edition := shape(M{"title": "Le fou et l’assassin (Tome 2) - La fille de l’assassin", "language": "fr", "author": "Hobb, Robin", "workId": "5"})
	if synopsisRank(b, edition, "fr") != 1 {
		t.Fatal("localized volume")
	}
	for _, change := range []M{{"title": "La fille du roi"}, {"author": "Metsy Hingle"}, {"language": "pt"}, {"seriesNumber": "4"}} {
		if synopsisRank(b, combine(edition, change), "fr") != 0 {
			t.Fatal("wrong volume", change)
		}
	}
	another := combine(edition, M{"workId": "9"})
	if bestSynopsis(b, "fr", []M{edition, another}) != nil {
		t.Fatal("ambiguous work")
	}
	b["isbn"] = "9782756415079"
	another["isbn"] = b["isbn"]
	if v := bestSynopsis(b, "fr", []M{edition, another}); v["workId"] != "9" {
		t.Fatal("isbn priority")
	}
	a := shape(M{"title": "Eragon", "seriesName": "L'Héritage", "seriesNumber": "1", "author": "Christopher Paolini"})
	c := shape(M{"title": "Eragon poche, Tome 01", "language": "Français", "author": "Christopher Paolini & Bertrand Ferrier"})
	if synopsisRank(a, c, "fr") != 1 || synopsisRank(a, combine(c, M{"seriesNumber": "5"}), "fr") != 0 {
		t.Fatal("pocket edition")
	}
	delete(a, "seriesNumber")
	if synopsisRank(a, c, "fr") != 0 {
		t.Fatal("missing number on series title")
	}
	fr := "Après la tempête, une femme arrive dans le village et elle y retrouve son frère."
	if !likelySynopsisLanguage(fr, "fr") || likelySynopsisLanguage("She is a newcomer to the island where he was born, and they will discover the truth.", "fr") || likelySynopsisLanguage("A história de uma menina que vive em uma casa com um gato e seu irmão.", "fr") {
		t.Fatal("language check")
	}
}

type summaryStub struct {
	t     *testing.T
	calls int
	empty bool
}

func (s *summaryStub) RoundTrip(req *http.Request) (*http.Response, error) {
	s.calls++
	if req.URL.Hostname() != "www.googleapis.com" || req.URL.Path != "/books/v1/volumes" || req.URL.Query().Get("langRestrict") != "fr" || req.URL.Query().Get("q") != "La tour M. Lucas" {
		s.t.Fatalf("unexpected provider request to %s", req.URL.Hostname())
	}
	body := `{"items":[{"id":"a","volumeInfo":{"language":"fr","title":"La tour","authors":["M. Lucas"],"description":"<b>La tour</b> est sur une île."}}]}`
	if s.empty {
		body = `{"items":[]}`
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
}

func TestBookSummaryCacheAndAccess(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	u := user{ID: 2}
	stub := &summaryStub{t: t}
	live := &App{Store: a.Store, runtimeState: newRuntime()}
	live.ctx, live.cancel = context.WithCancel(ctx)
	defer live.Close()
	live.client.Transport = stub
	b := shape(M{"id": "grimmory:7", "provider": "Grimmory", "title": "La tour", "author": "M. Lucas", "language": "Français"})
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(a.saveBooks(ctx, []M{b}))
	for _, id := range synopsisProviders {
		must(a.put(ctx, id, M{"enabled": id == "google", "key": "sample"}))
	}
	must(a.put(ctx, "grimmory", M{"enabled": true, "url": "https://books.invalid"}))
	must(a.put(ctx, "sendgrimmory", M{"enabled": true, "url": "https://unrelated.invalid", "mode": "upload"}))
	if live.grimmorySummaryConfig() != nil {
		t.Fatal("unrelated web account")
	}
	op := "books/summary?id=grimmory:7"
	call(t, a, "", op, nil, 401)
	call(t, a, "Alice", op, nil, 404)
	must(a.exec(ctx, "INSERT INTO library VALUES('grimmory',?,'book')", b["id"]))
	for range 2 {
		res, e := live.bookSummary(ctx, u, "grimmory:7")
		must(e)
		if res["description"] != "La tour est sur une île." || res["source"] != "Google Books" {
			t.Fatal(res)
		}
	}
	if stub.calls != 1 {
		t.Fatal("cache", stub.calls)
	}
	res := call(t, a, "Bob", op, nil, 200)
	if res["source"] != "Google Books" || strings.Contains(encoded(res), "sample") {
		t.Fatal("cache offline")
	}
	must(a.put(ctx, "google", M{"enabled": false}))
	if v, e := live.bookSummary(ctx, u, "grimmory:7"); e != nil || str(v, "description") != "" {
		t.Fatal("disabled", v, e)
	}
	must(a.put(ctx, "google", M{"enabled": true, "key": "sample"}))
	stub.empty = true
	must(a.exec(ctx, "UPDATE book_summaries SET expires=0"))
	for range 2 {
		v, e := live.bookSummary(ctx, u, "grimmory:7")
		must(e)
		if str(v, "description") != "" || number(v["expires"]) < now()+23*time.Hour.Milliseconds() {
			t.Fatal("unconfirmed", v)
		}
	}
	if stub.calls != 2 {
		t.Fatal("negative cache", stub.calls)
	}
	b["description"] = "Résumé Grimmory"
	must(a.saveBooks(ctx, []M{b}))
	if v := call(t, a, "Alice", op, nil, 200); v["source"] != "Grimmory" || v["description"] != "Résumé Grimmory" {
		t.Fatal("library takes precedence", v)
	}
	must(a.exec(ctx, "DELETE FROM library WHERE origin='grimmory'"))
	call(t, a, "Alice", op, nil, 404)
}
