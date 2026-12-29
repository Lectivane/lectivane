package core

import (
	"strings"
	"testing"
)

func TestSeriesBrowserIndexAndScope(t *testing.T) {
	a := testApp(t)
	id := createTestSeries(t, a)
	const base = "series?view=index"
	for _, path := range []string{"series?view=volumes", base + "&page=-1", base + "&only=other", base + "&format=x"} {
		call(t, a, "Alice", path, nil, 400)
	}
	call(t, a, "Alice", "series?view=volumes&id=absent", nil, 404)
	data := call(t, a, "Alice", base+"&id="+id, nil, 200)
	index := obj(asList(data["series"])[0])
	assertTaskOutput(t, str(index, "search"), "Le port", "Le phare")
	if index["volumes"] != nil || index["preview"] != nil || str(obj(data["detail"]), "format") != "book" {
		t.Fatal("unexpected data in index")
	}
	original := obj(asList(call(t, a, "Alice", "series", nil, 200)["series"])[0])
	if encoded(index["counts"]) != encoded(original["counts"]) || original["volumes"] == nil {
		t.Fatal("index and full list differ")
	}
	details := func(who, format string) string {
		t.Helper()
		page := call(t, a, who, "series?view=volumes&only=missing&format="+format+"&id="+id, nil, 200)
		if page["series"] != nil {
			t.Fatal("unexpected series index")
		}
		return str(obj(page["detail"]), "html")
	}
	assertTaskOutput(t, details("Alice", "book"), "Demander les manquants (2)", `data-number="2"`, "!seriesEdit", "!Le port")
	assertTaskOutput(t, details("Bob", "book"), "Demander les manquants (1)", `!data-number="2"`)
	assertTaskOutput(t, details("Admin", "audio"), "Demander les manquants (3)", "seriesEdit", `!data-number="2"`)
	if len(asList(obj(asList(call(t, a, "Admin", base, nil, 200)["series"])[0])["preview"])) == 0 {
		t.Fatal("missing merge preview")
	}
}

func TestSeriesBrowserVolumesAndMetadata(t *testing.T) {
	s := &shelfSeries{id: "isles", name: "Les îles <3", author: "A. Test", through: 4, lang: "fr", aliases: []M{{"name": "Archipel", "id": "alias", "shift": -1}}, metadata: M{"through": 4, "complete": true, "slug": "iles"}, numbered: map[string]*shelfVolume{}}
	for n, title := range map[string]string{"1": "Port", "1.5": "Phare", "3": "Quai", "4": "Retour"} {
		v := s.slot(n)
		v.book = M{"title": title, "id": n}
		if n == "3" {
			v.pending["book"] = true
			v.owned["audio"] = true
		} else {
			v.owned["book"] = true
		}
	}
	s.numbered["1"].copies = M{"book": M{"id": "ebook", "title": "Le port"}, "audio": M{"id": "lecture", "title": "Le port"}}
	s.numbered["1"].owned["audio"] = true
	rows := volumeWindow(s.describe()["volumes"].([]M), 4, "book", false, 0)
	if len(rows) != 5 || rows[1]["number"] != "1.5" || rows[2]["number"] != "2" || !yes(rows[2]["provisional"]) {
		t.Fatal("interlude or gap")
	}
	s.slot("2").editions = M{"book": M{"title": "La rade"}, "audio": M{"title": "La rade sonore"}}
	search := str(s.browserSummary(false), "search")
	assertTaskOutput(t, search, "Archipel", "La rade sonore")
	html := func(format string, deny bool) string {
		return str(s.volumeDisplay("fr", volumeDisplay{format: format, blocked: deny, provider: true}), "html")
	}
	assertTaskOutput(t, html("book", false), "Déjà demandé", "total inconnu", "Demander les manquants (1)", "Les îles &lt;3", "La rade", "!La rade sonore", "https://hardcover.app/series/iles", "!seriesRefresh", `data-id="ebook"`, `!data-id="lecture"`)
	assertTaskOutput(t, html("audio", true), "Demandes bloquées", "!seriesRequest", "!findVolume", "La rade sonore", `data-id="lecture"`)
	s.metadata["slug"] = "../other"
	if strings.Contains(html("audio", false), "https://hardcover") {
		t.Fatal("invalid provider slug")
	}
}

func TestSeriesBrowserSparseWindow(t *testing.T) {
	rows := []M{{"number": "0"}, {"number": "1", "book": "pending"}, {"number": "1.5", "book": "owned"}, {"number": "49", "book": "owned"}}
	page := volumeWindow(rows, 2000, "book", true, seriesVolumePageSize)
	if len(page) != seriesVolumePageSize || page[0]["number"] != "50" {
		t.Fatal("filtered page boundary", page[0])
	}
	tail := volumeWindow(rows, 2000, "book", false, 2000)
	if len(tail) != 2 || tail[1]["number"] != "2000" {
		t.Fatal("last page")
	}
}
