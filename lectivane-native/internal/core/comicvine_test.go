package core

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestComicVine(t *testing.T) {
	a := testApp(t)
	const key = "private-vine-code"
	if a.on("comicvine") {
		t.Fatal("enabled by default")
	}
	call(t, a, "Alice", "test/comicvine", M{"key": key}, 403)
	call(t, a, "Admin", "services/comicvine", M{"enabled": true}, 400)
	call(t, a, "Admin", "services/comicvine", M{"enabled": true, "key": key}, 200)
	state := call(t, a, "Admin", "state", nil, 200)
	if strings.Contains(encoded(state), key) || !slices.Contains(stringsOf(state["providers"]), "comicvine") {
		t.Fatal("settings")
	}
	call(t, a, "", "search?provider=comicvine&q=Gaston", nil, 400)
	const issue = `{"id":93,"volume":{"id":17,"name":"Gaston"},"name":"Album","issue_number":"07","cover_date":"1972-01-20","image":{"medium_url":"https://comicvine.gamespot.com/a/uploads/example.jpg"},"person_credits":[{"name":"Trad","role":"Translator"},{"name":"Franquin","role":"Artist, Writer"}],"description":"<b>Résumé</b>"}`
	calls := 0
	a.client.Transport = artTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		q := req.URL.Query()
		if req.URL.Scheme != "https" || req.URL.Host != "comicvine.gamespot.com" || req.Method != "GET" || q.Get("api_key") != key || q.Get("format") != "json" || req.UserAgent() == "" {
			t.Error("wrong endpoint or API key")
		}
		var data string
		switch {
		case q.Get("field_list") == "id":
			data = `{"id":1}`
		case req.URL.Path == "/api/search/" && q.Get("resources") == "volume" && q.Get("query") == "Gaston":
			data = `{"id":17,"name":"Gaston"},{"id":18,"name":"Autre"}`
		case req.URL.Path == "/api/issues/" && q.Get("filter") == "volume:17,issue_number:7":
			data = issue + "," + strings.Replace(issue, `"07"`, `"09"`, 1)
		case req.URL.Path == "/api/search/" && q.Get("resources") == "issue":
			data = issue
		default:
			t.Error("unexpected request")
		}
		return artReply([]byte(`{"status_code":1,"results":[` + data + `]}`)), nil
	})
	call(t, a, "Admin", "test/comicvine", M{"test": true, "key": ""}, 200)
	call(t, a, "Alice", "search?provider=comicvine&q=Gaston&format=audio", nil, 200)
	if calls != 1 {
		t.Fatal("audio filter")
	}
	res := call(t, a, "Alice", "search?provider=comicvine&q=Gaston&category=bd", nil, 200)
	if len(asList(res["books"])) != 1 {
		t.Fatal("search", res)
	}
	c := a.config("comicvine")
	for _, term := range []string{"Gaston Tome 07", "Gaston #7"} {
		books, err := a.comicVineSearch(t.Context(), c, term)
		if err != nil || len(books) != 1 {
			t.Fatal(err, books)
		}
		b := books[0]
		if b["id"] != "cv:93" || b["seriesName"] != "Gaston" || b["seriesNumber"] != "7" || b["author"] != "Franquin" || b["description"] != "Résumé" || b["year"] != "1972" || b["cover"] == nil || genreKind(str(b, "genre")) != "bd" || str(b, "language") != "" || strings.Contains(encoded(b), key) {
			t.Fatal(b)
		}
	}
	if calls != 4 {
		t.Fatal("cache", calls)
	}
}
func TestComicVineLimits(t *testing.T) {
	a := testApp(t)
	c := M{"enabled": true, "key": "secretkey"}
	for _, code := range []string{"100", "107", "999"} {
		a.comicVine = newComicVineAPI()
		a.client.Transport = artTransport(func(req *http.Request) (*http.Response, error) {
			return artReply([]byte(`{"status_code":` + code + `,"error":"secretkey"}`)), nil
		})
		if _, e := a.testComicVine(t.Context(), c); e == nil || strings.Contains(safeError(e), "secretkey") {
			t.Fatal("provider error leaked")
		}
		if code == "107" && !a.comicVine.blocked["issues"].After(time.Now()) {
			t.Fatal("rate limit ignored")
		}
	}
	if b := vineIssue(M{"id": 5, "volume": M{"name": "Série"}, "issue_number": "1", "image": M{"medium_url": "https://comicvine.gamespot.com.invalid/a/uploads/no.jpg"}}); str(b, "cover") != "" {
		t.Fatal("external image host")
	}
}
