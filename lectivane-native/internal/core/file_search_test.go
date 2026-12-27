package core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComicReleaseScope(t *testing.T) {
	novel := M{"title": "Le Cercle", "author": "Bernard Minier", "genre": "Policier et suspense", "isbn": "9782845636699"}
	archive := "Le.Cercle.Bernard.Minier.FR.[CBZ]-NOTAG"
	for _, file := range []M{
		{"title": archive}, {"title": "Autre.titre.FR.cBr"}, {"title": "9782845636699 FR CBR"},
		{"title": "Le Cercle Bernard Minier FR", "ext": "CBZ"},
		{"title": "Le Cercle Bernard Minier FR PDF", "categories": []string{"7000", "7030"}},
		{"title": "Le Cercle Bernard Minier FR PDF", "categoryHint": "Mangas"},
	} {
		row := combine(file, M{"provider": "prowlarr", "source": "torrent"})
		if _, ok := assess(novel, row, "book", "", "fr"); ok {
			t.Errorf("suggestion automatique avec %v", row)
		}
		for _, distant := range []bool{false, true} {
			if _, reason := manualCandidate(novel, row, "book", "Cercle", "fr", distant); reason != "comic" {
				t.Errorf("format refusé attendu, obtenu %s pour %v", reason, row)
			}
		}
	}
	row := M{"title": "Le Cercle Bernard Minier FR CBZ", "provider": "prowlarr", "source": "torrent"}
	for _, book := range []M{combine(novel, M{"genre": "Manga"}), combine(novel, M{"genre": "Bande dessinée"}), combine(novel, M{"mangaSeries": true}), combine(novel, M{"archiveShelf": "bd"}), searchReference(novel, M{"category": "manga", "format": "book"}), {}} {
		if _, ok := assess(book, row, "book", "", "fr"); !ok {
			t.Errorf("archive légitime ignorée pour %v", book)
		}
	}
	for _, ext := range []string{"epub", "pdf", "azw3"} {
		if _, ok := assess(novel, M{"source": "torrent", "title": "Le Cercle Bernard Minier FR " + ext}, "book", "", "fr"); !ok {
			t.Errorf("roman %s ignoré", ext)
		}
	}
	if terms := searchTerms(novel, "Le Cercle", "book"); len(terms) != 3 || terms[1] != "Le Cercle Bernard Minier" {
		t.Fatal(terms)
	}
	if terms := searchTerms(novel, "autre titre", "book"); len(terms) != 1 {
		t.Fatal(terms)
	}
}

func TestFileSearchScopesAndSuggestions(t *testing.T) {
	a := testApp(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[
   {"protocol":"torrent","title":"Le.Cercle.Bernard.Minier.FR.CBZ","downloadUrl":"https://test.invalid/a","seeders":6},
   {"protocol":"torrent","title":"Autre.titre.FR.cbr","downloadUrl":"https://test.invalid/b","seeders":8},
   {"protocol":"torrent","title":"Le.Cercle.Bernard.Minier.FR.EPUB","downloadUrl":"https://test.invalid/c","seeders":4},
   {"protocol":"torrent","title":"Un autre titre FR EPUB","downloadUrl":"https://test.invalid/d","seeders":2}
  ]`)
	}))
	defer srv.Close()
	call(t, a, "Admin", "services/prowlarr", M{"enabled": true, "key": "test", "url": srv.URL}, 200)
	book := M{"id": "test:cercle", "title": "Le Cercle", "author": "Bernard Minier", "formats": []string{"book"}, "genre": "Policier"}
	if e := a.saveBooks(t.Context(), []M{book}); e != nil {
		t.Fatal(e)
	}
	for _, op := range []string{"suggestions", "offers"} {
		res := call(t, a, "Admin", op, M{"id": book["id"], "format": "book"}, 200)
		if len(asList(res["rows"])) != 1 || len(asList(res["distant"])) != 1 || number(obj(res["excluded"])["comic"]) != 2 {
			t.Fatal(res)
		}
		if strings.Contains(strings.ToLower(encoded(res)), "cbz") || strings.Contains(strings.ToLower(encoded(res)), "cbr") {
			t.Fatal("CBZ/CBR visible sur le roman")
		}
	}
	for _, scope := range []string{"comics", "books"} {
		res := call(t, a, "Alice", "offers", M{"q": "Le Cercle", "format": "book", "scope": scope}, 200)
		if len(asList(res["rows"])) != 2 {
			t.Fatal(res)
		}
		for _, v := range asList(res["rows"]) {
			if illustratedRelease(obj(v)) != (scope == "comics") || yes(obj(v)["direct"]) {
				t.Fatal(v)
			}
		}
	}
	call(t, a, "Alice", "offers", M{"id": book["id"], "format": "book", "scope": "comics"}, 400)
	call(t, a, "Alice", "offers", M{"q": "Le Cercle", "format": "book", "scope": "bad"}, 400)
}

func TestManualRequestRequiresSearch(t *testing.T) {
	a := testApp(t)
	in := M{"title": "Le titre absent", "author": "Alice Test", "format": "book"}
	call(t, a, "Alice", "requests", in, 400)
	in["searchConfirmed"] = false
	call(t, a, "Alice", "requests", in, 400)
	in["searchConfirmed"] = true
	call(t, a, "Alice", "library", in, 400)
	call(t, a, "Alice", "requests", in, 200)
	call(t, a, "Alice", "requests", in, 409)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
}

func TestLocalBadgeFollowsFileEvenWithCachedLibrary(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	if e := a.exec(ctx, `INSERT INTO library VALUES('local','dune','book')`); e != nil {
		t.Fatal(e)
	}
	state := call(t, a, "Admin", "state", nil, 200)
	op := "state?libraryVersion=" + str(state, "libraryVersion")
	visible := func() bool {
		data := call(t, a, "Alice", "state", nil, 200)
		return yes(obj(data["localCopies"])["book:dune"])
	}
	if visible() {
		t.Fatal("marque manuelle détectée comme fichier")
	}
	name := "private-copy.epub"
	if e := a.exec(ctx, `INSERT INTO requests(id,user_id,book_id,format,status,created,updated,filename,bytes) VALUES(100,1,'dune','book','done',1,1,'private-copy.epub',4);INSERT INTO checksums VALUES(100,'test')`); e != nil {
		t.Fatal(e)
	}
	if visible() {
		t.Fatal("fichier manquant")
	}
	if err := os.WriteFile(filepath.Join(a.cfg.Downloads, name), []byte("epub"), 0600); err != nil {
		t.Fatal(err)
	}
	if !visible() {
		t.Fatal("copie absente")
	}
	data := call(t, a, "Admin", op, nil, 200)
	if !yes(obj(data["localCopies"])["book:dune"]) || strings.Contains(encoded(data["localCopies"]), name) {
		t.Fatal(data["localCopies"])
	}
	if err := os.WriteFile(filepath.Join(a.cfg.Downloads, name), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if visible() {
		t.Fatal("taille incorrecte")
	}
	if call(t, a, "", "state", nil, 200)["localCopies"] != nil {
		t.Fatal("visiteur")
	}
}
