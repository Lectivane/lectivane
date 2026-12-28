package core

import (
	"strings"
	"testing"
)

func TestRequestFormAudienceAndRevision(t *testing.T) {
	a := testApp(t)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	call(t, a, "Bob", "forms/request/reject/1", nil, 404)
	call(t, a, "Alice", "forms/request/reject/1", nil, 403)
	call(t, a, "Alice", "forms/request/deleteRequest/1", nil, 403)
	call(t, a, "Admin", "forms/request/retry/1", nil, 403)
	call(t, a, "Admin", "forms/request/start/1", nil, 400)
	call(t, a, "Admin", "forms/request/cancel/0", nil, 400)
	for _, op := range []string{"reject", "complete", "deleteRequest", "cancel"} {
		result := call(t, a, "Admin", "forms/request/"+op+"/1", nil, 200)
		if !strings.Contains(str(result, "html"), `data-id="1"`) || len(result) != 2 {
			t.Fatalf("incorrect dialog %s", op)
		}
	}
	call(t, a, "Alice", "forms/request/cancel/1", nil, 200)
	if err := a.exec(t.Context(), `UPDATE requests SET status='failed',source='torrent',options='{"torrentClient":"transmission"}',remote='test-ref',updated=47 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Admin", "forms/request/reject/1", nil, 403)
	call(t, a, "Alice", "forms/request/cancel/1", nil, 403)
	call(t, a, "Admin", "forms/request/retry/1", nil, 200)
	for _, op := range []string{"recover", "deleteRequest"} {
		body := str(call(t, a, "Admin", "forms/request/"+op+"/1", nil, 200), "html")
		if !strings.Contains(body, `name="updated" value="47"`) || strings.Contains(body, "test-ref") {
			t.Fatal("incorrect revision or remote reference exposed")
		}
		if op == "recover" && !strings.Contains(body, "Transmission") {
			t.Fatal("incorrect client")
		}
		if op == "deleteRequest" && !strings.Contains(body, `name="status" value="failed"`) {
			t.Fatal("incorrect state")
		}
	}
}

func TestRequestFormTranslation(t *testing.T) {
	p := panel{lang: "en"}
	p.confirmRequest("recover", "", M{"torrentClient": "transmission"})
	if !strings.Contains(p.String(), "Transmission without sending a new torrent") || strings.Contains(p.String(), "cherchera") {
		t.Fatal("untranslated recovery instruction")
	}
}

func TestRequestFormClassification(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	const path = "forms/request/classify/1"
	call(t, a, "Alice", path, nil, 403)
	call(t, a, "Bob", path, nil, 404)
	if err := a.exec(ctx, `UPDATE requests SET category='review',updated=48 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Admin", "policies/2", M{"book": "request", "manga": "deny", "bd": "request"}, 200)
	body := str(call(t, a, "Admin", path, nil, 200), "html")
	for _, part := range []string{`name="category" required`, `name="updated" value="48"`, `value="" selected`, `value="bd"`} {
		if !strings.Contains(body, part) {
			t.Fatalf("missing classification field %s", part)
		}
	}
	if strings.Contains(body, `value="manga"`) {
		t.Fatal("blocked category proposed")
	}
	call(t, a, "Admin", "requests/1/classify", M{"updated": 48, "category": "manga"}, 403)
	call(t, a, "Admin", "requests/1/classify", M{"updated": 47, "category": "bd"}, 409)
	call(t, a, "Admin", "requests/1/classify", M{"updated": 48, "category": "bd"}, 200)
	if !strings.Contains(str(call(t, a, "Admin", path, nil, 200), "html"), `value="bd" selected`) {
		t.Fatal("new selection missing")
	}
	if err := a.exec(ctx, `UPDATE requests SET status='done',filename='test.epub' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(str(call(t, a, "Admin", path, nil, 200), "html"), "dès la confirmation") {
		t.Fatal("missing automatic delivery warning")
	}
}

func TestRequestFormEscapesPersonalData(t *testing.T) {
	p := panel{lang: "fr"}
	p.confirmRequest("deleteRequest", "", M{"status": "done", "name": "<script>", "filename": "private.pdf", "book": M{"title": "<svg>", "author": "<img>"}})
	body := p.String()
	for _, s := range []string{"<script>", "<img>", "<svg>", "private.pdf"} {
		if strings.Contains(body, s) {
			t.Fatalf("unsafe summary for %s", s)
		}
	}
	if !strings.Contains(body, "&lt;svg&gt;") || !strings.Contains(body, "Vous perdrez") {
		t.Fatal("missing summary or warning")
	}
}
