package core

import (
	"strings"
	"testing"
)

func TestKoboShelfPages(t *testing.T) {
	a := communityAppAt(t, "https://books.example.org")
	params := koboLocal(t, a, fixtureArchive(t, true))
	koboPair(t, a, "Local")
	const path = "kobo?view=shelf&page="
	call(t, a, "", path+"0", nil, 401)
	first := call(t, a, "Local", path+"0", nil, 200)
	if !strings.Contains(str(first, "html"), `class="koboEmpty"`) {
		t.Fatal("empty selection")
	}
	call(t, a, "Local", "kobo/add", params, 200)
	// Tied timestamps exercise stable ordering. Only the newest item is accessible.
	for i := range 24 {
		id := "missing-" + text(100+i)
		if err := a.exec(t.Context(), `INSERT INTO books VALUES(?,?,'sample','',1)`, id, encoded(M{"id": id, "title": "Invisible"})); err != nil {
			t.Fatal(err)
		}
		if err := a.exec(t.Context(), `INSERT INTO kobo_items(id,user_id,origin,book_id,edition,file_hash,size,created)
 VALUES(?,4,'local',?,?,?,1,1)`, "selection-"+id, id, id, "secret-"+id); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		requested   string
		page, count int
		first       string
	}{
		{"-1", 0, 12, "Dune"}, {"1", 1, 12, "selection-missing-112"}, {"999999999999", 2, 1, "selection-missing-100"},
	} {
		got := call(t, a, "Local", path+tc.requested, nil, 200)
		doc := str(got, "html")
		if number(got["page"]) != int64(tc.page) || got["items"] != nil || strings.Count(doc, `class="koboRow"`) != tc.count || !strings.Contains(doc, tc.first) || strings.Count(doc, `data-action="detail"`) != strings.Count(doc, `data-id="dune"`) {
			t.Fatalf("unexpected page %s", tc.requested)
		}
		if strings.Contains(doc, "Invisible") || strings.Contains(doc, "secret-") || strings.Count(doc, `data-action="kobo-remove"`) != tc.count || !strings.Contains(doc, `data-action="kobo-page"`) {
			t.Fatal("private fields, paging or removal")
		}
	}
	if got := call(t, a, "Local", "kobo", nil, 200); len(asList(got["items"])) != 25 || got["html"] != nil {
		t.Fatal("legacy list truncated")
	}
	if got := call(t, a, "Alice", path+"0", nil, 200); strings.Contains(str(got, "html"), "koboRow") {
		t.Fatal("shared across accounts")
	}
}

func TestKoboShelfMarkup(t *testing.T) {
	item := M{"id": "a", "available": true, "title": "<titre>", "author": "<auteur>", "progress": 0, "fromKobo": true, "changed": 123}
	p := panel{lang: "fr"}
	p.koboRow(item)
	if doc := p.String(); !strings.Contains(doc, "&lt;titre&gt;") || !strings.Contains(doc, "&lt;auteur&gt;") || strings.Contains(doc, "<titre>") || !strings.Contains(doc, "0 %</b> · Kobo") {
		t.Fatal(doc)
	}
	item["available"] = false
	p.Reset()
	p.koboRow(item)
	if doc := p.String(); !strings.Contains(doc, "Accès indisponible") || !strings.Contains(doc, "kobo-remove") || strings.Contains(doc, "titre") || strings.Contains(doc, "detail") || strings.Contains(doc, "koboPlace") {
		t.Fatal(doc)
	}
}
