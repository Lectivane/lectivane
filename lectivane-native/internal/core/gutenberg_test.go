package core

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type gutenbergStub struct{ t *testing.T }

func (s gutenbergStub) RoundTrip(req *http.Request) (*http.Response, error) {
	s.t.Helper()
	status := 200
	var body string
	switch req.URL.Hostname() + req.URL.Path {
	case "gutendex.com/books/":
		status = 503
	case "www.gutenberg.org/ebooks/search.opds/":
		body = `<feed><entry><title>Livre</title><content>Auteur</content><link rel="subsection" href="/ebooks/1.opds"/></entry><entry><link rel="subsection" href="https://elsewhere.invalid/ebooks/7.opds"/></entry></feed>`
	case "www.gutenberg.org/ebooks/1.opds":
		body = `<feed xmlns:dc="http://purl.org/dc/terms/"><entry><dc:language>fr</dc:language><link type="application/epub+zip" rel="http://opds-spec.org/acquisition" href="https://elsewhere.invalid/wrong.epub"/><link type="application/epub+zip" rel="http://opds-spec.org/acquisition" href="/example.epub"/></entry></feed>`
	default:
		s.t.Fatal("requête inattendue")
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
}
func TestGutenbergFallback(t *testing.T) {
	a := &App{runtimeState: newRuntime()}
	a.client.Transport = gutenbergStub{t}
	for _, lang := range []string{"fr", "pt"} {
		books, e := a.metadata(t.Context(), "gutenberg", nil, "Livre", lang)
		if e != nil {
			t.Fatal(e)
		}
		if lang == "fr" {
			if len(books) != 1 || str(obj(books[0]["release"]), "url") != gutenbergOrigin+"/example.epub" || books[0]["author"] != "Auteur" {
				t.Fatal("édition absente ou lien non vérifié")
			}
		} else if len(books) != 0 {
			t.Fatal("édition dans une autre langue")
		}
	}
}
