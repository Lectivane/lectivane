package core

import (
	"net/url"
	"strings"
	"testing"
)

func TestVolumeFormScopeAndAvailability(t *testing.T) {
	a := testApp(t)
	id := createTestSeries(t, a)
	path := "forms/volumes?id=" + url.QueryEscape(id) + "&format="
	call(t, a, "", path+"book", nil, 401)
	call(t, a, "Alice", path+"bad", nil, 400)
	call(t, a, "Alice", path+"book&number=invalid", nil, 400)
	call(t, a, "Alice", path+"book&number=1", nil, 409)
	call(t, a, "Alice", path+"book&number=6", nil, 409)
	call(t, a, "Admin", "policies/2", M{"book": "request", "audio": "deny", "daily": 1}, 200)
	call(t, a, "Alice", path+"audio", nil, 403)
	page := str(call(t, a, "Alice", path+"book", nil, 200), "html")
	for _, want := range []string{`name="numbers" value="2" checked`, `name="numbers" value="4"`, "Titre à confirmer", "checkAll", "name=\"note\"", "data-volume-delivery", "seriesRequest"} {
		if !strings.Contains(page, want) {
			t.Error("missing", want)
		}
	}
	if strings.Count(page, `name="numbers"`) != 2 || strings.Contains(page, "personal:") || strings.Contains(page, "Le port") {
		t.Fatal("already owned or personal copy")
	}
	other := str(call(t, a, "Bob", path+"book", nil, 200), "html")
	if strings.Contains(other, `name="numbers" value="2"`) {
		t.Fatal("personal copy proposed")
	}
	single := str(call(t, a, "Alice", path+"book&number=2", nil, 200), "html")
	if strings.Contains(single, "checkAll") || strings.Count(single, `name="numbers"`) != 1 {
		t.Fatal("single volume")
	}
	call(t, a, "Alice", "series/request", M{"id": id, "format": "book", "numbers": []string{"2"}}, 200)
	call(t, a, "Alice", path+"book&number=2", nil, 409)
}

func TestVolumeFormInterludesAndLimits(t *testing.T) {
	s := &shelfSeries{name: "<Test>", id: "s", numbered: map[string]*shelfVolume{}, through: 55}
	s.slot("1.5").book = M{"title": "<interlude>"}
	s.slot("2").pending = map[string]bool{"book": true}
	s.slot("3").editions = M{"book": M{"title": "Texte"}, "audio": M{"title": "Lecture"}}
	rows := s.requestableVolumes("book", "")
	if len(rows) != 55 || rows[0].position != "1" || rows[1].position != "1.5" || rows[2].title != "Texte" {
		t.Fatal("gaps and interludes")
	}
	if audio := s.requestableVolumes("audio", "3"); len(audio) != 1 || audio[0].title != "Lecture" {
		t.Fatal("wrong edition")
	}
	for _, daily := range []int{0, 3, 100} {
		p := panel{lang: "fr"}
		p.volumeSelection(s, "book", "manga", "auto", daily, rows, false)
		want := 50
		if daily == 3 {
			want = 3
		}
		html := p.String()
		if strings.Count(html, " checked") != want+1 || !strings.Contains(html, "Approbation automatique") || !strings.Contains(html, "Tome 1,5") || strings.Contains(html, "<interlude>") || !strings.Contains(html, "&lt;Test&gt;") {
			t.Fatal("limits and escaping", daily)
		}
	}
}
