package core

import (
	"strings"
	"testing"
)

func TestTorrentChoicePresentation(t *testing.T) {
	files := []M{
		{"name": "Tome 12 - Le cas Lagaffe.pdf", "ref": "conflict", "rank": 2},
		{"name": "Tome 2 - Le cas Lagaffe.pdf", "ref": "early", "rank": 2, "pack": "<pack>"},
		{"name": "Tome 09 - <Autre>.pdf", "ref": "another", "rank": 1},
		{"name": "Tome 09 - Le cas Lagaffe.pdf", "ref": "expected", "rank": 3, "bytes": 45},
	}
	p := panel{lang: "fr"}
	p.torrentSelection(M{"id": 13, "status": "done"}, M{"title": "Gaston", "author": "<a>"}, files)
	body := p.String()
	for i, ref := range []string{"expected", "early", "conflict", "another"} {
		if files[i]["ref"] != ref || !strings.Contains(body, `value="`+ref+`" type="radio" required`) {
			t.Fatalf("bad option %d", i)
		}
	}
	for _, part := range []string{"Vérifiez le numéro", "Vérifiez le titre", "Titre et numéro", "Conserver dans Lectivane", `data-file-bytes="45"`, "&lt;pack&gt;", "disabled"} {
		if !strings.Contains(body, part) {
			t.Fatalf("missing %s", part)
		}
	}
	for _, part := range []string{"<Autre>", "<a>", "<pack>", " checked", "data-file-filter"} {
		if strings.Contains(body, part) {
			t.Fatalf("unexpected %s", part)
		}
	}
}

func TestTorrentChoiceEmptyAndPending(t *testing.T) {
	job := M{"id": 19, "status": "pending"}
	p := panel{lang: "fr"}
	p.torrentSelection(job, nil, nil)
	if !strings.Contains(p.String(), `data-action="choose"`) || strings.Contains(p.String(), "keepTorrent") {
		t.Fatal("empty list should prompt another search")
	}
	p.Reset()
	p.torrentSelection(job, nil, []M{{"name": "Livre", "rank": 0}})
	for _, part := range []string{"1 fichier dans qBittorrent", "Valider et récupérer ce tome", "Le torrent restera intact."} {
		if !strings.Contains(p.String(), part) {
			t.Fatalf("missing %s", part)
		}
	}
}
