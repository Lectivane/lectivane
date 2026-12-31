package core

import (
	"strings"
	"testing"
)

func TestReleaseEvidence(t *testing.T) {
	b := M{"title": "Dune — Tome 1", "author": "Frank Herbert", "isbn": "9782221127483", "year": "2020"}
	for _, name := range []string{"Dune.T01.Frank.Herbert.FR.epub", "Herbert Frank - Dune vol. I FR 2020 [EPUB]", "Dune Tome 01 Frank Herbert 9782221127483 FR epub"} {
		row := M{"title": name, "provider": "prowlarr", "source": "torrent"}
		if c, ok := assess(b, row, "book", "", "fr"); !ok || !c.strict || c.row["language"] != "fr" {
			t.Errorf("%s => %#v", name, c)
		}
		if s := comparison(b, row, "book", nil); !strings.Contains(s, "tome 1 confirmé") || !strings.Contains(s, "auteur retrouvé") {
			t.Errorf("%s", s)
		}
	}
	for _, name := range []string{"Dune.T02.Frank.Herbert.9782221127483.FR.epub", "Dune.T01.Brian.Herbert.9782221127483.FR.epub", "Dune.T01.Frank.Herbert.9782266320481.FR.epub", "Dune.T01.Frank.Herbert.9782221127483.T02.FR.epub", "Dune.T01.Frank.Herbert.9782221127483.pack.FR.epub", "Dune.T01.Frank.Herbert.9782221127483.9782266320481.FR.epub", "Dune - Vol. II - Frank Herbert.epub", "Dune vol I à III Frank Herbert.epub", "9782221127483 Intégrale 2.epub", "9782221127484.epub", "Le Messie de Dune Frank Herbert 9782221127483.epub"} {
		r := M{"title": name, "source": "torrent", "provider": "prowlarr"}
		if c, ok := assess(b, r, "book", "", "fr"); ok && c.strict {
			t.Errorf("faux positif %s", name)
		}
		if c, _ := manualCandidate(b, r, "book", "", "fr", true); c.strict {
			t.Errorf("mode distant %s", name)
		}
	}
}
