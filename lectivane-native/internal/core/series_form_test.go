package core

import (
	"net/url"
	"strings"
	"testing"
)

func TestSeriesFormRightsAndEdit(t *testing.T) {
	a := testApp(t)
	id := createTestSeries(t, a)
	const path = "forms/series?action="
	call(t, a, "", path+"edit", nil, 401)
	call(t, a, "Alice", path+"edit", nil, 403)
	for _, op := range []string{"unknown", "title", "merge", "undo", "attach", "reset", "unlink"} {
		code := 404
		if among(op, "unknown", "title", "attach", "unlink") {
			code = 400
		}
		call(t, a, "Admin", path+op, nil, code)
	}
	get := func(q string) string {
		t.Helper()
		res := call(t, a, "Admin", path+q, nil, 200)
		if len(res) != 2 || res["title"] == "" {
			t.Fatal("series payload")
		}
		return str(res, "html")
	}
	create := get("edit")
	if !strings.Contains(create, `list="seriesNames"`) || !strings.Contains(create, `name="reference"`) || strings.Contains(create, "Le port") {
		t.Fatal("series choices")
	}
	edit := get("edit&id=" + url.QueryEscape(id))
	if !strings.Contains(edit, "readonly") || strings.Contains(edit, "seriesReset") || strings.Contains(edit, "<datalist") {
		t.Fatal("imported series")
	}
	title := get("title&number=1&id=" + url.QueryEscape(id))
	for _, want := range []string{`name="number"`, `name="title"`, `value="Le port"`, "readonly"} {
		if !strings.Contains(title, want) {
			t.Error(want)
		}
	}
	if strings.Contains(title, `name="reference"`) {
		t.Error("title edit changes provider")
	}
	book := get("attach&book=a%3A1")
	if !strings.Contains(book, `data-id="a:1"`) || !strings.Contains(book, "Le port") || strings.Contains(book, "seriesUnlink") {
		t.Error("incorrect automatic link")
	}
	call(t, a, "Admin", path+"attach&book=unknown", nil, 404)
	call(t, a, "Admin", path+"unlink&book=a%3A1", nil, 404)
	call(t, a, "Admin", "series", M{"bookId": "a:1", "name": "Ma série", "number": "1.5", "total": "4"}, 200)
	manual := get("attach&book=a%3A1")
	if !strings.Contains(manual, "seriesUnlink") || !strings.Contains(manual, `value="1.5"`) {
		t.Error("missing attachment")
	}
	unlink := get("unlink&book=a%3A1")
	if !strings.Contains(unlink, "Ma série") || !strings.Contains(unlink, `data-id="a:1"`) {
		t.Error("unlink")
	}
	managed := url.QueryEscape(collectionID("Ma série"))
	if !strings.Contains(get("edit&id="+managed), "seriesReset") {
		t.Error("no reset")
	}
	if !strings.Contains(get("reset&id="+managed), "Ma série") {
		t.Error("wrong series")
	}
	if !strings.Contains(get("merge&id="+managed), "mergePreview") {
		t.Error("no preview")
	}
}

func TestSeriesFormEnrichmentAndEscaping(t *testing.T) {
	s := &shelfSeries{id: "ref", name: "<Exemple>", author: "Test A", total: 4, metadata: M{"localTotal": 0}}
	p := panel{lang: "fr"}
	p.seriesSave(seriesEditor{series: s})
	if strings.Contains(p.String(), `value="4"`) || strings.Contains(p.String(), "<Exemple>") {
		t.Fatal("cached total override or unsafe name")
	}
	first := &shelfSeries{id: "first", name: "Première", author: "A Test"}
	other := &shelfSeries{id: "other", name: "Autre", author: "<img>"}
	m := panel{lang: "fr"}
	m.seriesMerge(seriesEditor{series: s, choices: []*shelfSeries{other, s, first}})
	doc := m.String()
	if strings.Contains(doc, "<img>") || strings.Contains(doc, `value="ref"`) || !strings.Contains(doc, "&lt;Exemple&gt;") || strings.Index(doc, "Première") > strings.Index(doc, "Autre") {
		t.Fatal("merge order or unsafe fields")
	}
}
