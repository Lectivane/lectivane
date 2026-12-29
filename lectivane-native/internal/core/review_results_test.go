package core

import (
	"strings"
	"testing"
)

func TestReviewComparisonOutput(t *testing.T) {
	p := panel{lang: "fr"}
	p.reviewComparison([]reviewChange{
		{Label: "Auteur", Prefix: "Is", Before: "s", After: "a", Suffix: "ac Asimov"},
		{Label: "Titre", Prefix: "😃<", Before: "x", After: "y", Suffix: ">"},
		{Label: "Éditeur", Before: "Ancien", After: "Nouveau"},
		{Label: "Langue", After: "fr"}, {Label: "Pages", After: "88"},
		{Label: "Résumé", After: "Un <titre>"},
		{Label: "Jaquette", Before: "Sans jaquette", After: "Voir la jaquette proposée", Cover: "https://covers.openlibrary.org/a.jpg"},
		{Label: "<test>", After: "<script>", Cover: "javascript:void(0)"},
	}, false)
	output := p.String()
	for _, want := range []string{"Avant", "Après validation", "Ancien", "Nouveau", "88", "Un &lt;titre&gt;", "Langue", "Is<mark>s</mark>ac Asimov", "Is<mark>a</mark>ac Asimov", "😃&lt;<mark>x</mark>&gt;", "😃&lt;<mark>y</mark>&gt;", `href="https://covers.openlibrary.org/a.jpg" target="_blank" rel="noopener noreferrer"`} {
		if !strings.Contains(output, want) {
			t.Error("missing comparison", want)
		}
	}
	for _, bad := range []string{"<script>", "<test>", "javascript:"} {
		if strings.Contains(output, bad) {
			t.Error("unexpected markup", bad)
		}
	}
}

func TestReviewResultsActions(t *testing.T) {
	rows := make([]M, 20)
	for i := range rows {
		rows[i] = M{"id": i + 1, "selectable": true, "valid": true, "confidence": 100 - i, "engine": "local", "current": M{"title": "Les îles"}, "explanation": "Même série et même auteur · 4 / 4 avec ce genre"}
	}
	results := reviewResults("fr", rows, false, 23, 0, 2)
	if strings.Count(results, `name="reviewId"`) != 20 {
		t.Fatal("page size")
	}
	for _, want := range []string{"100 / 100", "4 / 4", `name="reviewPage"`, `disabled data-decision="accept"`, `data-action="mcp-prev" disabled`, `data-action="mcp-next"`, `aria-live="polite"`, `data-tier="strong"`, `data-tier="medium"`} {
		if !strings.Contains(results, want) {
			t.Error("missing", want)
		}
	}
	unsafe := "<script>alert(1)</script>"
	item := M{"id": 1, "current": M{"title": unsafe}, "origin": `foo" onfocus="bad`, "explanation": unsafe, "stale": true}
	single := func() string { return reviewResults("fr", []M{item}, yes(item["approved"]), 1, 0, 1) }
	stale := single()
	if strings.Contains(stale, "<script>") || strings.Contains(stale, `" onfocus=`) || strings.Contains(stale, `data-decision="accept"`) || !strings.Contains(stale, `data-decision="reject"`) || !strings.Contains(stale, "Sans indice") {
		t.Fatal("stale suggestion")
	}
	item["valid"], item["edition"], item["stale"] = true, "<edition>", false
	image := single()
	if strings.Contains(image, `disabled data-decision="accept"`) || !strings.Contains(image, `data-id="1" data-decision="accept"`) || !strings.Contains(image, "&lt;edition&gt;") {
		t.Fatal("illustration must be individually approved")
	}
	item["approved"], item["selectable"] = true, true
	done := single()
	if !strings.Contains(done, `data-decision="undo"`) || strings.Contains(done, `data-decision="accept"`) || strings.Contains(done, "Après validation") {
		t.Fatal("undo")
	}
}

func TestReviewResultsEndpoint(t *testing.T) {
	a := testApp(t)
	seedReviewPages(t, a, 44)
	params := M{"view": "results", "page": 0}
	call(t, a, "Alice", "mcp/inbox", params, 403)
	page := call(t, a, "Admin", "mcp/inbox", params, 200)
	if page["inbox"] != nil || strings.Count(str(page, "results"), `class="mcpRow"`) != reviewPageSize {
		t.Fatal("missing or duplicate payload")
	}
	params["query"] = "introuvablexyz"
	empty := call(t, a, "Admin", "mcp/inbox", params, 200)
	if number(empty["count"]) != 0 || !strings.Contains(str(empty, "results"), "reviewEmpty") {
		t.Fatal("stale results")
	}
}
