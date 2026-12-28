package core

import (
	"strings"
	"testing"
)

func TestArtworkFormOwnership(t *testing.T) {
	a := communityApp(t)
	const path = "forms/artwork?id=dune"
	call(t, a, "", path, nil, 401)
	for _, who := range []string{"Alice", "Lecteur"} {
		call(t, a, who, path, nil, 403)
	}
	call(t, a, "Admin", "forms/artwork?id=nonexistent", nil, 404)
	call(t, a, "Admin", "forms/artwork", nil, 400)
	res := call(t, a, "Admin", path, nil, 200)
	doc := str(res, "html")
	for _, want := range []string{`data-form="uploadArt"`, `data-id="dune"`, `placeholder="Dune"`, `value="openverse" selected`, `data-action="stepArt" data-step="-1"`, `data-action="stepArt" data-step="1"`, `data-action="findArtwork"`, `data-action="frameArt"`, `data-google="false"`, "Aperçu sur téléphone", "name=\"artTitle\"", "name=\"picture\"", "name=\"mobile\"", "name=\"textless\"", "name=\"focusX\"", "value=\"70\""} {
		if !strings.Contains(doc, want) {
			t.Error("missing", want)
		}
	}
	if str(res, "hash") != "" || strings.Contains(doc, "removeArt") {
		t.Fatal("unexpected saved background")
	}
	ctx := t.Context()
	if err := a.exec(ctx, `INSERT INTO highlight_captions(book_id,title,author,description) VALUES('dune','Autre titre','"<img>','</textarea><script>')`); err != nil {
		t.Fatal(err)
	}
	hash := strings.Repeat("b", 64)
	if err := a.exec(ctx, `INSERT INTO highlight_art(origin,book_id,hash,mime,picture,focus_x,focus_y,brightness) VALUES('gallery','dune',?,'image/png',?,0,25,120)`, hash, []byte("private image bytes")); err != nil {
		t.Fatal(err)
	}
	res = call(t, a, "Admin", path, nil, 200)
	doc = str(res, "html")
	if str(res, "hash") != hash || len(res) != 2 {
		t.Fatal("editor payload")
	}
	for _, want := range []string{`value="Autre titre"`, "&lt;img&gt;", "&lt;/textarea&gt;&lt;script&gt;", "removeArt", `value="0"`, `value="25"`, `value="120"`} {
		if !strings.Contains(doc, want) {
			t.Error(want)
		}
	}
	if strings.Contains(doc, "<script>") || strings.Contains(doc, `"<img>`) {
		t.Fatal("unsafe text")
	}
}

func TestArtworkFormKeywords(t *testing.T) {
	for _, item := range []struct{ title, author, want string }{
		{"Les Misérables – Tome I", "Victor Hugo", "Les Misérables Victor Hugo"},
		{"Contes: Préface", "Auteur inconnu", "Contes"},
		{"Vingt-trois", "A", "Vingt-trois A"},
		{strings.Repeat("é", 210), "", strings.Repeat("é", 180)},
	} {
		if got := artKeywords(M{"title": item.title, "author": item.author}); got != item.want {
			t.Error(got)
		}
	}
	for _, key := range []bool{true, false} {
		p := panel{lang: "fr"}
		p.artSearch(`"><img src=test>`, key)
		if strings.Contains(p.String(), "<img") || strings.Contains(p.String(), `data-google="true"`) != key {
			t.Error("key availability or escaping")
		}
	}
}
