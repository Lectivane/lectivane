package core

import (
	"strings"
	"testing"
)

func TestOfferEmptyReasons(t *testing.T) {
	v := offerView{lang: "fr", suggest: true}
	if got := v.message(nil, false); !strings.Contains(got, "aucun fichier") || !strings.Contains(got, "Prowlarr") {
		t.Error(got)
	}
	got := v.message(map[string]int{"pack": 1, "comic": 4, "unknown": 2, "format": 6, "internal": 13}, false)
	if !strings.Contains(got, "4 × BD ou manga · 6 × autre format · 1 × lot") || !strings.Contains(got, "langue non précisée") || strings.Contains(got, "13") {
		t.Error(got)
	}
	if online := (offerView{lang: "en", inline: true}).message(nil, true); online == "" || online == got {
		t.Error("empty inline diagnostic")
	}
}

func TestOfferProjectionControls(t *testing.T) {
	source := M{"source": "torrent", "name": "Roman", "enabled": true, "author": "A. Test", "ext": "epub", "type": "EPUB", "language": "fr", "direct": true, "ticket": "first", "strongMatch": true, "size": 2191, "seeds": 0, "url": "private", "clientKey": "hidden", "headers": "auth", "secret": "never"}
	distant := combine(source, M{"ticket": "second", "direct": false, "distant": true, "requireAck": true, "review": true, "checkAuthor": "Alice", "comparison": "titre différent"})
	linked := offerView{lang: "fr"}
	got := linked.project([]M{source}, nil, []M{distant}, nil, nil, "fr")
	if strings.Contains(encoded(got), "private") || strings.Contains(encoded(got), "clientKey") || strings.Contains(encoded(got), "never") {
		t.Fatal("internal transfer fields leaked")
	}
	first := viewRows(got, "rows")[0]
	second := viewRows(got, "distant")[0]
	if first["mode"] != "direct" || first["ticket"] != "first" || first["lang"] != "Français" || first["title"] != "Roman" || first["author"] != nil || first["seeds"] != 0 || first["label"] != "Choisir" {
		t.Fatal(first)
	}
	if second["label"] != "Examiner" || !yes(second["requireAck"]) || second["checkAuthor"] != "Alice" || !strings.Contains(str(second, "comparison"), "Vérification requise") {
		t.Fatal(second)
	}
	forms := obj(got["forms"])
	if len(forms) != 2 || !strings.Contains(str(obj(forms["ask"]), "html"), `name="note"`) || strings.Contains(str(obj(forms["direct"]), "html"), `name="note"`) {
		t.Fatal("missing or duplicate form")
	}
	if _, ok := source["url"]; !ok {
		t.Fatal("modified original result")
	}
	for _, language := range []string{"fr", "en", "es", "pt", "it"} {
		v := offerView{lang: language, inline: true}
		row := v.card(source)
		if row["author"] != "A. Test" || row["lang"] != interfaceText(language, "Français") || row["label"] != interfaceText(language, "Télécharger") {
			t.Error(row)
		}
		panel := v.filters([]M{row, row, {"type": "<input>", "lang": "<script>"}})
		if strings.Contains(panel, "<input>") || strings.Contains(panel, "<script>") || strings.Contains(panel, "resultFilters") || strings.Count(panel, `value="EPUB"`) != 1 {
			t.Error(panel)
		}
		if html := str(v.confirmation("direct"), "html"); !strings.Contains(html, `name="author"`) || !strings.Contains(html, `name="title"`) || !strings.Contains(html, "data-delivery") {
			t.Error(html)
		}
	}
}

func TestOfferApprovalAndProposal(t *testing.T) {
	v := offerView{lang: "fr", request: 42, approving: true, pending: true}
	r := M{"enabled": true, "direct": false, "title": "Livre", "ticket": "x"}
	if v.card(r)["mode"] != "direct" {
		t.Fatal("approval was treated as a new request")
	}
	proposal := str(v.confirmation("proposal"), "html")
	if !strings.Contains(proposal, `data-form="start" data-id="42"`) || !strings.Contains(proposal, `name="proposal"`) || strings.Contains(proposal, `name="ticket"`) || !strings.Contains(proposal, "Approuver et lancer") || strings.Contains(proposal, "data-delivery") {
		t.Fatal(proposal)
	}
	v.admin = true
	r["enabled"] = false
	if v.card(r)["mode"] != "setup" || strings.Contains(str(v.confirmation("setup"), "html"), "<form") {
		t.Fatal("a client is required")
	}
	v = offerView{lang: "fr", suggest: true}
	r["review"] = true
	if !yes(v.card(r)["partial"]) || !yes(v.card(r)["unavailable"]) {
		t.Fatal("missing warnings")
	}
}
