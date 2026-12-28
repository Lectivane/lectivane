package core

import (
	"strings"
	"testing"
)

func TestRequestSourceScope(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	const path = "forms/request/choose/1"
	call(t, a, "Alice", path, nil, 403)
	call(t, a, "Bob", path, nil, 404)
	if err := a.put(ctx, "torrent", M{"enabled": false, "url": "private.invalid"}); err != nil {
		t.Fatal(err)
	}
	html := str(call(t, a, "Admin", path, nil, 200), "html")
	for _, want := range []string{`name="q" value="Dune"`, `data-form="start"`, `data-action="service"`, `data-id="torrent"`, `data-action="approve"`, `value="epub"`} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %s", want)
		}
	}
	if strings.Contains(html, "private.invalid") || strings.Contains(html, "magnet") || strings.Contains(html, "mp3") {
		t.Fatal("disabled source, private settings or wrong format")
	}
	if err := a.exec(ctx, `UPDATE requests SET responsible=3,status='waiting' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Admin", path, nil, 404)
	m := user{ID: 3, Role: "manager"}
	view, err := a.requestForm(ctx, m, "choose", 1)
	if err != nil {
		t.Fatal(err)
	}
	body := str(view, "html")
	if strings.Contains(body, `data-form="start"`) || strings.Contains(body, "manualSource") || !strings.Contains(body, `data-form="releases"`) {
		t.Fatal("manager should use tickets only")
	}
}

func TestRequestSourceEditionAndProposal(t *testing.T) {
	a := testApp(t)
	r := M{"id": 42, "format": "audio", "proposal": "<img>", "source": "torrent", "distantProposal": true, "book": M{"title": "Text", "audioEdition": M{"title": `Livre "lu"`}}}
	p := panel{lang: "en"}
	result, err := a.requestSource(t.Context(), user{ID: 2}, r, &p, "Choisir une source")
	if err != nil {
		t.Fatal(err)
	}
	body := str(result, "html")
	if !yes(result["proposed"]) || !strings.Contains(body, "authorCaution") || !strings.Contains(body, `value="Livre &#34;lu&#34;"`) || !strings.Contains(body, "&lt;img&gt;") || strings.Contains(body, "manualSource") {
		t.Fatal("wrong proposal or search")
	}
}

func TestRequestSourceInputs(t *testing.T) {
	for _, test := range []struct{ source, key string }{
		{"web", "url"}, {"torrent", "url"}, {"irc", "pack"}, {"usenet", "url"}, {"webshare", "ident"}, {"soulseek", "size"},
	} {
		p := panel{lang: "fr"}
		p.sourceFields(test.source, "audio")
		body := p.String()
		if !strings.Contains(body, `name="`+test.key+`"`) || strings.Contains(body, "epub") || strings.Contains(body, "mp3") != (test.source == "web" || test.source == "webshare") {
			t.Fatalf("unexpected fields for %s", test.source)
		}
	}
	if compatible("other", "mp3") || compatible("audio", "pdf") || !compatible("book", "zip") {
		t.Fatal("format validation changed")
	}
}
