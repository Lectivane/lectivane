package core

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestSectionPreferences(t *testing.T) {
	defaults := []M{{"id": "trending", "source": "hardcover"}}
	layout := []M{{"id": "trending", "source": "openlibrary"}}
	raw := map[string][]M{
		"trending":   {{"id": "1"}},
		"hcTrending": {{"id": "2"}},
		"sales":      {{"id": "3", "published": "2024-01-05"}},
		"audio":      {{"id": "4", "published": "2024-10-19"}},
	}
	status := M{"trending": M{"active": true}, "hcTrending": M{"active": true}, "sales": M{"active": true}, "audio": M{"active": true}}
	check := func(layout []M, provider string, fallback bool) {
		t.Helper()
		rows, info := chooseSections(layout, defaults, nil, raw, status)
		chosen := obj(info["trending"])
		if chosen["used"] != provider || chosen["fallback"] != fallback || len(rows["trending"]) < 1 || rows["new"][0]["id"] != "4" {
			t.Fatal(chosen)
		}
	}
	check(nil, "hardcover", false)
	check(layout, "openlibrary", false)
	status["trending"] = M{"active": false}
	check(layout, "hardcover", true)
	status["hcTrending"] = M{"active": true, "failed": true}
	check(layout, "applebooks", true)
	if validSource("sales", "hardcover") || validSource("requested", "openlibrary") || !validSource("rated", "hardcover") {
		t.Error("sources incompatibles")
	}
}
func TestApostropheInTorrentFilename(t *testing.T) {
	for _, title := range []string{"Changer l’eau des fleurs", "Changer l'eau des fleurs"} {
		book := M{"title": title, "author": "Valérie Perrin"}
		row := M{"title": "Changer.Leau.Des.Fleurs.Valerie.Perrin.epub", "source": "torrent"}
		if _, ok := assess(book, row, "book", title, "fr"); !ok {
			t.Error("apostrophe supprimée")
		}
		for _, wrong := range []string{"Changer.Leau.Des.Fleurs.Autre.Auteur.epub", "Changer.Leau.Des.Fleurs.2.Valerie.Perrin.epub", "Changer.Les.Eaux.Des.Fleurs.Valerie.Perrin.epub"} {
			if _, ok := assess(book, M{"title": wrong, "source": "torrent"}, "book", title, "fr"); ok {
				t.Error(wrong)
			}
		}
	}
}

type catalogueStub struct{}

func (catalogueStub) RoundTrip(req *http.Request) (*http.Response, error) {
	body := ""
	switch req.URL.Hostname() {
	case "itunes.apple.com":
		if req.URL.Query().Get("entity") == "ebook" {
			body = `{"results":[{"trackId":11,"trackName":"Le Chat","artistName":"S. Natsukawa","trackViewUrl":"https://books.apple.com/fr/book/chat/id11?uo=4"},{"trackId":12,"trackName":"O gato","artistName":"S. Natsukawa","trackViewUrl":"https://books.apple.com/fr/book/gato/id12"},{"trackId":13,"trackName":"Un autre","trackViewUrl":"https://elsewhere.invalid/fr/book/b/id13"}]}`
		} else {
			body = `{"results":[{"collectionId":14,"collectionName":"Le Chat","artistName":"S. Natsukawa","collectionViewUrl":"https://books.apple.com/fr/audiobook/chat/id14"}]}`
		}
	case "books.apple.com":
		body = `<script type="application/ld+json">{"inLanguage":"fr-FR","numberOfPages":83}</script>`
		if strings.HasSuffix(req.URL.Path, "id12") {
			body = `<script type="application/ld+json">{"inLanguage":"pt"}</script>`
		}
	case "catalogue.bnf.fr":
		body = `<searchRetrieveResponse><records><record><recordIdentifier>ark:/12148/cb1234a</recordIdentifier><recordData><dc><title>Le Chat : roman / Sōsuke Natsukawa</title><creator>Natsukawa, Sōsuke (1978-....). Auteur du texte</creator><identifier>ISBN 9782221279427</identifier><type>texte imprimé</type><language>fre</language><format>1 vol. (253 p.)</format></dc></recordData></record></records></searchRetrieveResponse>`
	case "api.hardcover.app":
		query, _ := io.ReadAll(req.Body)
		if strings.Contains(string(query), "query Search") {
			body = `{"data":{"search":{"results":{"hits":[{"document":{"id":"55","title":"The Cat"}}]}}}}`
		} else {
			body = `{"data":{"books":[{"id":55,"contributions":[{"author":{"name":"Sōsuke Natsukawa"}}],"editions":[{"id":81,"language":{"code2":"pt"},"title":"O gato","reading_format_id":1},{"id":82,"language":{"code2":"fr"},"title":"Le Chat","reading_format_id":4}]}]}}`
		}
	default:
		return nil, forbidden
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
}

func TestFrenchSearchWithoutOpenLibrary(t *testing.T) {
	a := testApp(t)
	a.client.Transport = catalogueStub{}
	call(t, a, "Admin", "services/openlibrary", M{"enabled": false}, 200)
	call(t, a, "Admin", "services/hardcover", M{"enabled": true, "key": "test"}, 200)
	call(t, a, "Alice", "discovery/preferences", M{"language": "fr"}, 200)
	call(t, a, "Alice", "search?q=Chat&provider=openlibrary", nil, 400)
	for id, n := range map[string]int{"applebooks": 2, "applebooks&format=audio": 1, "bnf": 1, "bnf&format=audio": 0, "hardcover": 1} {
		result := call(t, a, "Alice", "search?q=Chat&lang=any&provider="+id, nil, 200)
		list := asList(result["books"])
		if len(list) != n || len(asList(result["errors"])) > 0 {
			t.Fatal(id, result)
		}
		for _, item := range list {
			b := obj(item)
			if code(b["language"]) != "fr" || b["title"] != "Le Chat" {
				t.Fatal(b)
			}
			if id == "bnf" && (b["pages"] != "253" || b["author"] != "Sōsuke Natsukawa" || b["isbn"] != "9782221279427") {
				t.Fatal(b)
			}
			if id == "applebooks&format=audio" && b["preferred"] != "audio" {
				t.Fatal(b)
			}
		}
	}
}
