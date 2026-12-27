package core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMangaMetadataSources(t *testing.T) {
	for _, source := range []string{"mangadex", "anilist", "jikan"} {
		if enabled(nil, source) {
			t.Fatal(source, "unexpectedly on")
		}
		if !strings.Contains(str(definitionsByID[source], "group"), "Métadonnées") {
			t.Fatal(source)
		}
	}
	jikan := decode(`{"data":[{"mal_id":11,"type":"Manga","title":"Naruto","score":8,"authors":[{"name":"Kishimoto, Masashi"}],"volumes":72,"images":{"jpg":{"large_image_url":"https://cdn.myanimelist.net/x.jpg"}}},{"mal_id":9,"type":"Novel","title":"Other"}]}`)
	ani := decode(`{"data":{"Page":{"media":[{"id":30011,"format":"MANGA","isAdult":false,"title":{"romaji":"Naruto"},"volumes":72,"averageScore":80,"staff":{"edges":[{"role":"Story & Art","node":{"name":{"full":"Masashi Kishimoto"}}}]}},{"id":99,"format":"MANGA","isAdult":true,"title":{"romaji":"Other"}}]}}}`)
	for id, data := range map[string]M{"jikan": jikan, "anilist": ani} {
		list, e := mangaResults(id, data, "any")
		if e != nil || len(list) != 1 || str(list[0], "genre") != "Manga" || str(list[0], "author") != "Masashi Kishimoto" || number(list[0]["seriesTotal"]) != 72 || str(list[0], "rating") != "4.00" || str(list[0], "language") != "" {
			t.Fatal(id, list, e)
		}
		if got, e := (&App{}).searchManga(t.Context(), id, "Titre", "fr"); e != nil || len(got) > 0 {
			t.Fatal("langue non attestée")
		}
	}
	dex := decode(`{"data":[{"id":"00000000-0000-0000-0000-000000000000","type":"manga","attributes":{"contentRating":"safe","availableTranslatedLanguages":["fr"],"title":{"en":"Moon"},"altTitles":[{"fr":"Lune"}],"description":{"fr":"Un soir de lune."},"status":"completed","lastVolume":"3"},"relationships":[{"type":"author","attributes":{"name":"Auteur"}}]}]}`)
	list, e := mangaResults("mangadex", dex, "fr")
	if e != nil || len(list) != 1 || str(list[0], "title") != "Lune" || list[0]["language"] != "fr" || number(list[0]["seriesTotal"]) != 3 {
		t.Fatal(list, e)
	}
	if got, _ := mangaResults("mangadex", dex, "de"); len(got) != 0 {
		t.Fatal(got)
	}
	if _, e := mangaResults("anilist", M{"errors": []M{{"message": "quota"}}}, "any"); e == nil {
		t.Fatal("error swallowed")
	}
}

func TestScopedOPDSArchive(t *testing.T) {
	a := testApp(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/opds/libraries" {
			fmt.Fprint(w, `<feed><entry><title>Albums</title><link rel="subsection" href="/api/v1/opds/catalog?libraryId=8"/></entry><entry><title>BD</title><link rel="subsection" href="https://elsewhere.invalid/api/v1/opds/catalog?libraryId=9"/></entry></feed>`)
			return
		}
		lid := r.URL.Query().Get("libraryId")
		fmt.Fprint(w, `<feed><id>urn:booklore:library:8</id><title>Albums</title><entry><id>urn:booklore:book:7</id><title>Le vent</title><link rel="http://opds-spec.org/acquisition" href="/7.cbz" type="application/vnd.comicbook+zip"/></entry>`)
		if lid == "" {
			fmt.Fprint(w, `<entry><id>urn:booklore:book:5</id><title>Le soleil</title><link rel="http://opds-spec.org/acquisition" href="/5.cbz" type="application/vnd.comicbook+zip"/></entry>`)
		} else if lid != "8" {
			t.Error("mauvaise collection")
		}
		fmt.Fprint(w, "</feed>")
	}))
	defer server.Close()
	c := M{"url": server.URL, "enabled": true, "shelfTypes": M{"8": M{"name": "Albums", "kind": "manga"}}}
	test := call(t, a, "Admin", "test/library/grimmory", c, 200)
	if len(asList(test["shelves"])) != 1 {
		t.Fatal("shelves", test)
	}
	call(t, a, "Admin", "services/grimmory", c, 200)
	books, _, e := a.inventory(t.Context(), "grimmory", a.config("grimmory"), false)
	if e != nil || len(books) != 2 || books[0]["archiveShelf"] != "manga" || books[1]["archiveShelf"] != nil {
		t.Fatal(e, books)
	}
	if allowLibraryFile(M{"manga": "deny"}, M{}, "book", M{"data": encoded(books[0])}, "cbz") {
		t.Fatal("fichier interdit")
	}
	call(t, a, "Admin", "services/grimmory", combine(c, M{"shelfTypes": M{"8": M{"kind": "bad", "name": "Albums"}}}), 400)
	if shelfKind("BD & Mangas") != "" || shelfKind("Mangas") != "manga" {
		t.Fatal("nom ambigu")
	}
}
func TestArchiveCopiesConservative(t *testing.T) {
	archive := func(title, author, kind string) M {
		return shape(M{"title": title, "author": author, "archiveShelf": kind, "opdsFiles": []M{{"ext": "cbz"}}})
	}
	entries := []M{
		archive("FullMetal Alchemist T11 (ARAKAWA Hiromu)", "", "manga"),
		archive("FullMetal Alchemist T12 (ARAKAWA Hiromu)", "", "manga"),
		archive("FULLMETAL ALCHEMIST 11 - Hiromu Arakawa", "", ""),
		archive("FULLMETAL ALCHEMIST 11 - Une Autre", "", ""),
		archive("FULLMETAL ALCHEMIST 16 - Hiromu Arakawa", "", ""),
		archive("Autre série - Tome 1", "Alice Test", "bd"),
		archive("Autre série - Tome 1", "Jacques Martin", ""),
		archive("Autre série - Tome 2", "Alice Test", ""),
	}
	matchArchiveCopies(entries)
	if entries[2]["archiveMatch"] != "manga" {
		t.Fatal("auteur inversé")
	}
	for i, entry := range entries {
		if i != 2 && entry["archiveMatch"] != nil {
			t.Fatal("faux positif", i)
		}
	}
}
