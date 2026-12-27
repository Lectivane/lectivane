package core

import "testing"

func TestBookAndAuthorMatching(t *testing.T) {
	b := M{"title": "Insoumise", "author": "Michèle Schueller"}
	for _, c := range []struct{ name, query, match string }{
		{"L.Insoumise.Du.Roi.Soleil.Jean.Michel.Riou.2011.FR.[EPUB]-NOTAG", "", ""},
		{"La.Meute.Enquete.Sur.La.France.Insoumise.De.JeanLuc.Melenchon.Olivier.Perou.Charlotte.Belaich.2025.FRENCH.[ePub]", "", ""},
		{"Les.Insoumis.Alexandra.Bracken.[INTEGRALE]-NOTAG", "", ""},
		{"Insoumis.Berg.Carol.FR.[EPUB]-NOTAG", "", ""},
		{"Insoumise.Michele.Autre.FR.epub", "", ""},
		{"Insoumise.Schueller.epub", "", ""},
		{"Insoumise.Michele.Schueller.Tome.2.epub", "", ""},
		{"Insoumise.Michele.Schueller.Fr.m4b", "", ""},
		{"Insoumise.Michele.Schueller.2021.FR.[EPUB]-NOTAG", "", "Titre et auteur"},
		{"Schueller, Michèle — Insoumise (FR, EPUB)", "", "Titre et auteur"},
		{"Intrepide.Michele.Schueller.FRENCH.epub", "", ""},
		{"Intrepide.Michele.Schueller.FRENCH.epub", "Intrépide", "Titre affiné et auteur"},
		{"Intrepide.Jean.Schueller.FRENCH.epub", "Intrépide", ""},
	} {
		info, ok := assess(b, M{"title": c.name, "source": "torrent"}, "book", c.query, "fr")
		if ok != (c.match != "") || ok && (info.row["match"] != c.match || c.query != "" && info.strict) {
			t.Errorf("%s => %v (%v)", c.name, info.row, ok)
		}
	}
	if _, ok := assess(M{}, M{"title": "Terme libre.epub", "source": "torrent"}, "book", "Terme", "fr"); !ok {
		t.Error("recherche directe")
	}
	dune := M{"title": "Dune", "author": "Frank Herbert", "isbn": "9782266320481", "formats": []string{"book", "audio"}}
	if _, ok := assess(dune, M{"title": "Le Messie de Dune Frank Herbert.epub", "source": "torrent"}, "book", "Dune", "fr"); ok {
		t.Error("autre titre du même auteur")
	}
	if info, ok := assess(dune, M{"title": "978-2-266-32048-1 FR EPUB", "source": "torrent"}, "book", "", "fr"); !ok || info.row["match"] != "ISBN identique" {
		t.Error("ISBN avec tirets")
	}
	if _, ok := assess(dune, M{"title": "9782266320481 FR MP3", "source": "torrent"}, "audio", "", "fr"); ok {
		t.Error("ISBN du mauvais format")
	}
}
