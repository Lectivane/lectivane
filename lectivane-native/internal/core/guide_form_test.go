package core

import (
	"strings"
	"testing"
)

func TestConnectionGuideOnDemand(t *testing.T) {
	a := communityApp(t)
	const path = "state?guides=inline&guideVersion="
	state := call(t, a, "Admin", path, nil, 200)
	full := call(t, a, "Admin", "state?guideVersion=", nil, 200)
	dir := obj(state["connectionGuides"])
	if dir["directory"] == nil || len(dir) != 1 || str(state, "guideVersion") == str(full, "guideVersion") {
		t.Fatal("only the list of services belongs in the initial response")
	}
	if call(t, a, "Admin", path+str(state, "guideVersion"), nil, 200)["connectionGuides"] != nil {
		t.Fatal("duplicate directory")
	}
	if call(t, a, "Lecteur", path, nil, 200)["connectionGuides"] != nil {
		t.Fatal("reader directory")
	}
	for _, op := range []string{"forms/comicvine", "torrent/setup", "forms/space/new/all"} {
		call(t, a, "Lecteur", op+"?guides=inline", nil, 403)
	}
	opts := obj(call(t, a, "Alice", "forms/space/new/all?guides=inline", nil, 200)["providerGuides"])
	for _, id := range defs.Libraries {
		shared := str(opts, id)
		primary := str(call(t, a, "Admin", "forms/"+id+"?guides=inline", nil, 200), "guide")
		for _, html := range []string{primary, shared} {
			if !strings.Contains(html, `data-library-guide="`+id+`"`) || !strings.Contains(html, `target="_blank" rel="noopener noreferrer"`) || strings.Contains(html, "<input") || strings.Contains(html, "<select") {
				t.Fatalf("%s: wrong library guide", id)
			}
		}
		if among(id, "opds", "calibreserver", "lectivane") {
			if strings.Contains(shared, "Importer les lecteurs") || !strings.Contains(primary, "ni import de lecteurs") {
				t.Fatal("read-only library", id)
			}
		} else if !strings.Contains(primary, "Autoriser les lecteurs à récupérer les fichiers") || !strings.Contains(shared, "Télécharger directement") || !strings.Contains(shared, "compte réservé à la synchronisation") {
			t.Fatal("wrong sharing role", id)
		}
	}
	if !strings.Contains(str(opts, "lectivane"), "Clé de partage") || !strings.Contains(str(opts, "lectivane"), "https://lectivane.org/fr/documentation.html#service-lectivane") {
		t.Fatal("missing documentation")
	}
	for _, id := range []string{"comicvine", "mangadex", "anilist", "jikan"} {
		advice := str(call(t, a, "Admin", "forms/"+id+"?guides=inline", nil, 200), "guide")
		if id == "comicvine" && !strings.Contains(advice, "comicvine.gamespot.com/api/") || id != "comicvine" && !strings.Contains(advice, "sans clé API") {
			t.Error(id)
		}
	}
	panel := call(t, a, "Admin", "torrent/setup?guides=inline", nil, 200)
	if panel["qbittorrent"] != nil || panel["transmission"] != nil || !strings.Contains(str(panel, "html"), `data-form="torrent"`) {
		t.Fatal("duplicate torrent form")
	}
}

func TestConnectionGuideEscaping(t *testing.T) {
	p := panel{lang: "fr"}
	p.serviceGuide(serviceAdvice{Title: "<img>", Steps: [][]guidePart{{
		{Text: "<exemple@test.fr>", Tag: "code"}, {Text: "libellé", URL: "javascript:void(0)"}, {Text: "<script>", Tag: "script"},
	}}})
	s := p.String()
	if strings.Contains(s, "<script") || strings.Contains(s, "<img") || strings.Contains(s, "<a ") || strings.Contains(s, "javascript:") || !strings.Contains(s, "<code>&lt;exemple@test.fr&gt;</code>") {
		t.Fatal(s)
	}
}

func TestTorrentProfilesAreSeparate(t *testing.T) {
	for _, client := range []string{"qbittorrent", "transmission"} {
		other := "transmission"
		if client == other {
			other = "qbittorrent"
		}
		p := panel{lang: "fr"}
		profiles := M{"client": client, "qbittorrent": `<input name="token">`, "transmission": `<input name="username">`}
		p.torrentForm(profiles, connectionGuides{})
		active, stash, ok := strings.Cut(p.String(), "<template>")
		if !ok || !strings.Contains(active, str(profiles, client)) || strings.Contains(active, str(profiles, other)) || !strings.Contains(stash, str(profiles, other)) || !strings.Contains(active, `value="`+client+`" selected`) {
			t.Fatal("mixed torrent profiles", client)
		}
	}
}
