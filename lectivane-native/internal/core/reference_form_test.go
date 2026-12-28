package core

import (
	"net/url"
	"strings"
	"testing"
)

func TestReferenceFormSourceScope(t *testing.T) {
	a := testApp(t)
	id := createTestSeries(t, a)
	path := "forms/references?number=2&id=" + id + "&format="
	call(t, a, "", path+"book", nil, 401)
	call(t, a, "Alice", path+"other", nil, 400)
	call(t, a, "Alice", strings.Replace(path, "number=2", "number=12", 1)+"book", nil, 404)
	for _, key := range searchIDs {
		if err := a.put(t.Context(), key, M{"enabled": key == "comicvine"}); err != nil {
			t.Fatal(err)
		}
	}
	html := str(call(t, a, "Alice", path+"book", nil, 200), "html")
	if !strings.Contains(html, "Tome 2") || !strings.Contains(html, "Comic Vine") || !strings.Contains(html, `data-form="volumeLookup"`) {
		t.Fatal(html)
	}
	for _, f := range []string{"audio", "book"} {
		if err := a.put(t.Context(), "comicvine", M{"enabled": f == "audio"}); err != nil {
			t.Fatal(err)
		}
		h := str(call(t, a, "Alice", path+f, nil, 200), "html")
		if strings.Contains(h, "Comic Vine") || !strings.Contains(h, "Aucune source") {
			t.Fatal(h)
		}
	}
	if supportsReference("anilist", "book", "manga", "fr", true) || !supportsReference("anilist", "book", "manga", "any", true) || !supportsReference("mangadex", "book", "manga", "fr", true) || supportsReference("comicvine", "book", "manga", "any", false) {
		t.Fatal("manga filters")
	}
}

func TestEditionFormServerAndRevision(t *testing.T) {
	a := communityApp(t)
	left := registerMock(t, a, "Alice", mockReadingServer(t, "a").URL, "a", 2, true)
	b := libraryEditionIn(t, call(t, a, "Alice", "state", nil, 200), left)
	path := "forms/references?format=book&origin=" + url.QueryEscape(left) + "&id=" + url.QueryEscape(str(b, "id"))
	for _, who := range []string{"Lecteur", "Bob"} {
		call(t, a, who, path, nil, 403)
	}
	html := str(call(t, a, "Alice", path, nil, 200), "html")
	if !strings.Contains(html, "Corriger uniquement l’année") || strings.Contains(html, "restoreEdition") {
		t.Fatal(html)
	}
	call(t, a, "Alice", "library/edition", M{"action": "year", "year": "2012", "id": b["id"], "origin": left, "format": "book"}, 200)
	call(t, a, "Alice", path, nil, 409)
	rev := str(libraryEditionIn(t, call(t, a, "Alice", "state", nil, 200), left), "editionRevision")
	html = str(call(t, a, "Alice", path+"&revision="+url.QueryEscape(rev), nil, 200), "html")
	if !strings.Contains(html, `value="2012"`) || !strings.Contains(html, "restoreEdition") {
		t.Fatal(html)
	}
}

func TestReferenceChoicesActionsAndPrivacy(t *testing.T) {
	b := M{"title": "<title>", "id": `id" onclick="`, "year": "2012", "description": "private", "isbn": "9781234567890", "provider": "Comic Vine"}
	data := M{"books": []M{b}, "errors": []string{"<error>"}, "cached": true}
	for _, tc := range []struct {
		admin, correcting bool
		action            string
	}{{false, false, ""}, {true, false, "linkVolume"}, {false, true, "compareEdition"}} {
		p := panel{lang: "fr"}
		result := p.referenceChoices(data, tc.correcting, tc.admin, "book")
		h := str(result, "html")
		if !strings.Contains(h, "Langue à vérifier") || !strings.Contains(h, "ISBN 9781234567890") || strings.Contains(h, "<title>") || strings.Contains(h, "<error>") || strings.Contains(h, `id" onclick`) || strings.Contains(encoded(result), "private") {
			t.Fatal(h)
		}
		if strings.Contains(h, "linkVolume") != (tc.action == "linkVolume") || strings.Contains(h, "compareEdition") != (tc.action == "compareEdition") {
			t.Fatal(h)
		}
	}
	if b["description"] != "private" {
		t.Fatal("source mutated")
	}
}
