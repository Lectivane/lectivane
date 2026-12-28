package core

import (
	"strings"
	"testing"
)

func TestHighlightHomeOwner(t *testing.T) {
	a := communityApp(t)
	const path = "forms/home"
	call(t, a, "", path, nil, 401)
	for _, who := range []string{"Alice", "Lecteur"} {
		call(t, a, who, path, nil, 403)
	}
	doc := str(call(t, a, "Admin", path, nil, 200), "html")
	for _, want := range []string{`name="requireLogin"`, `name="summaryLanguage"`, `name="showHighlights"`, `aria-describedby="highlightHelp"`, `value="local" selected`, `id="artAdvanced" hidden`, `id="autoArtwork" hidden`, "Source et fonds", `value="24"`, `[&#34;dune&#34;,&#34;prince&#34;,&#34;1984&#34;,&#34;monte&#34;,&#34;austen&#34;]`} {
		if !strings.Contains(doc, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, unexpected := range []string{"<form", "clearKey", "0/40", "Flux de fonds illustrés", "/assets/dorian", "editArt", "searchArtBook"} {
		if strings.Contains(doc, unexpected) {
			t.Errorf("unexpected %s", unexpected)
		}
	}
	for _, provider := range []string{"applebooks", "hardcover", "openlibrary", "home"} {
		_, part, ok := strings.Cut(doc, `<template data-chart="`+provider+`">`)
		chunk, _, closed := strings.Cut(part, "</template>")
		if !ok || !closed {
			t.Fatal(provider)
		}
		for _, src := range []string{"sales", "new", "trending", "audio", "rated", "auto", "requested", "personal"} {
			_, valid := rankingChoice(provider, src)
			if strings.Contains(chunk, `value="`+src+`"`) != (valid || provider == "home") {
				t.Errorf("drift %s/%s", provider, src)
			}
		}
	}
	if err := a.exec(t.Context(), `UPDATE highlight_feed SET enabled=0,local_ids='["nuits","dune"]',max_titles=1 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	doc = str(call(t, a, "Admin", path, nil, 200), "html")
	if !strings.Contains(doc, "disabled hidden") || !strings.Contains(doc, `[&#34;nuits&#34;]`) {
		t.Fatal("lost disabled selection")
	}
}

func TestHighlightHomeDefaultsAndFeed(t *testing.T) {
	for _, h := range []homeSettings{
		{source: "auto", enabled: true, limit: 5},
		{source: "feed", enabled: true, key: true, limit: 12, url: `https://example.invalid/"><img src=x>`, problem: "<script>", refreshed: 5, retry: 8},
		{source: "sales", provider: "applebooks", mode: "manual", limit: 5},
	} {
		p := panel{lang: "fr"}
		p.featureControls(h)
		doc := p.String()
		switch h.source {
		case "auto":
			if !strings.Contains(doc, `value="home" selected`) {
				t.Error("automatic home source")
			}
		case "feed":
			for _, want := range []string{`id="artAdvanced" open`, `data-refreshed="5"`, `data-retry="8"`, "clearKey", "&lt;script&gt;"} {
				if !strings.Contains(doc, want) {
					t.Error(want)
				}
			}
			if strings.Contains(doc, "<img") || strings.Contains(doc, "<script>") {
				t.Error("unescaped feed metadata")
			}
		case "sales":
			for _, want := range []string{`data-source="sales"`, `value="applebooks" selected`, `value="manual" selected`} {
				if !strings.Contains(doc, want) {
					t.Error(want)
				}
			}
		}
	}
}
