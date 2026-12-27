package core

import (
	"net/http"
	"slices"
	"testing"
)

func TestCalibreContentServer(t *testing.T) {
	a := directoryTestApp(t)
	ctx := t.Context()
	const root = "https://library.invalid/books"
	const id = "calibreserver-123456abcdef"
	const newest = "/books/opds/navcatalog/4f6e6577657374?library_id=Documents"
	const byTitle = "/books/opds/navcatalog/4f7469746c65"
	const navStart = `<feed><entry><link href="https://elsewhere.invalid/books/opds/navcatalog/4f6e6577657374"/></entry>`
	nav := navStart + `<entry><link href="` + byTitle + `"/></entry><entry><link href="` + newest + `"/></entry></feed>`
	const data = `<entry xmlns:dc="http://purl.org/dc/terms/"><id>urn:uuid:demo</id><title>Le Phare</title>
 <author><name>Camille Marin</name></author><published>2026-01-02T03:04:05Z</published><dc:date>1986-03-04</dc:date>
 <link href="/books/get/epub/1/Documents" length="298" type="application/epub+zip" rel="http://opds-spec.org/acquisition"/>
 <link href="/books/get/cover/1/Documents" rel="http://opds-spec.org/image"/>
 <link href="/books/get/thumb/1/Documents" rel="http://opds-spec.org/image/thumbnail"/></entry>`
	calls := 0
	a.client.Transport = artTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		name, pwd, ok := r.BasicAuth()
		if !ok || name != "read" || pwd != "test" || r.URL.Host != "library.invalid" {
			t.Fatal("wrong origin or credentials")
		}
		switch r.URL.RequestURI() {
		case "/books/opds":
			return artReply([]byte(nav)), nil
		case newest:
			return artReply([]byte(`<feed><link rel="next" href="?offset=1"/>` + data + `</feed>`)), nil
		case "/books/opds/navcatalog/4f6e6577657374?offset=1", byTitle:
			return artReply([]byte(`<feed><entry><id>urn:uuid:other</id><title>Autre</title><link href="/books/get/pdf/2" type="application/pdf" rel="http://opds-spec.org/acquisition"/>
 <link href="/books/get/thumb/2" rel="http://opds-spec.org/thumbnail"/>
 <link href="https://elsewhere.invalid/books/get/cover/2" rel="http://opds-spec.org/cover"/></entry></feed>`)), nil
		default:
			t.Fatal("unexpected OPDS URL")
		}
		return nil, invalid
	})
	c, err := a.serviceConfig(id, M{"url": root + "/opds/", "enabled": true, "username": "read", "password": "test", "allowLogin": true})
	if err != nil || str(c, "url") != root || libraryProvider(id, c) || slices.Contains(defs.Targets, connector(id)) {
		t.Fatal("unexpected Calibre capabilities", err)
	}
	books, _, err := a.inventory(ctx, id, c, false)
	if err != nil || len(books) != 2 || calls != 3 {
		t.Fatal("pagination", err, len(books), calls)
	}
	b := books[0]
	if str(b, "title") != "Le Phare" || str(b, "author") != "Camille Marin" || str(b, "opdsCover") != root+"/get/cover/1/Documents" || str(books[1], "opdsCover") != root+"/get/thumb/2" || str(b, "year") != "1986" || str(obj(asList(b["opdsFiles"])[0]), "ext") != "epub" {
		t.Fatal("Calibre metadata", b)
	}
	nav = navStart + `<entry><link href="` + byTitle + `"/></entry></feed>`
	if fallback, _, err := a.inventory(ctx, id, c, true); err != nil || len(fallback) != 1 || str(fallback[0], "title") != "Autre" {
		t.Fatal("no title fallback", err)
	}
	nav = navStart + `</feed>`
	if _, _, err = a.inventory(ctx, id, c, true); err == nil {
		t.Fatal("cross-origin link accepted")
	}
	if _, err = a.serviceConfig(id, M{"url": "http://library.invalid", "enabled": true, "username": "read", "password": "test"}); err == nil {
		t.Fatal("credentials over HTTP")
	}
}
