package core

import (
	"slices"
	"testing"
)

func TestDailyCarousel(t *testing.T) {
	makeBook := func(id, title, kind string) M {
		return M{"id": id, "title": title, "language": "fr", "formats": []string{"book"}, "genre": kind}
	}
	a, b, c := makeBook("a", "Premier", "Manga"), makeBook("b", "Deuxième", "Roman"), makeBook("c", "Troisième", "Roman")
	second := combine(a, M{"id": "a2", "seriesNumber": "2"})
	other := combine(a, M{"id": "other", "language": "en"})
	audio := combine(c, M{"id": "sound", "title": "Lecture", "formats": []string{"audio"}})
	local := combine(b, M{"id": "classic", "title": "Classique", "illustration": "alice"})
	entries := []M{other, a, a, b, c, second, audio}
	d := M{"books": entries, "language": "fr", "rows": M{"new": entries, "requested": []M{local}, "personal": []M{local}}}
	check := func(day int64, kind string, expected ...string) {
		t.Helper()
		result := dailyCarousel(d, []M{local}, day)
		if !slices.Equal(stringsOf(result[kind]), expected) {
			t.Fatalf("day %d, %s: %v", day, kind, result)
		}
	}
	check(0, "all", "a", "b", "classic")
	check(4, "all", "sound", "a", "classic")
	check(5, "all", "a", "b", "classic")
	check(2, "book", "b", "c", "classic")
	check(1, "manga", "a", "a2")
	check(1, "audio", "sound")
	check(1, "bd")
	if len(dailyCarousel(M{}, []M{local}, 1)) > 0 {
		t.Fatal("empty charts must trigger fallback")
	}
	if got := dailyCandidates(d, nil).picks("all", 4); len(got) != 2 || got[0].id != "sound" || got[1].id != "a" {
		t.Fatal("art rotation differs")
	}
}

func TestDailyCarouselEligibility(t *testing.T) {
	dual := M{"id": "dual", "title": "Test", "language": "fr", "audioEdition": M{"language": "en"}, "formats": []string{"book", "audio"}}
	d := M{"language": "en", "books": []M{dual}, "rows": M{"sales": []M{dual}}}
	plan := dailyCarousel(d, nil, 1)
	if len(stringsOf(plan["audio"])) != 1 || plan["book"] != nil || len(stringsOf(dual["formats"])) != 2 {
		t.Fatal("edition language or mutated source")
	}
}

func TestDailyCarouselExcludesPersonalRows(t *testing.T) {
	private := M{"id": "personal", "title": "En cours", "formats": []string{"book"}}
	rows := M{"requested": []M{private}, "personal": []M{private}, "sales": []M{{"id": "absent"}}}
	d := M{"books": []M{private}, "rows": rows}
	classics := []M{{"id": "classic", "title": "Classique", "illustration": "alice", "formats": []string{"book"}}}
	if got := dailyCandidates(d, classics); len(got.rows) != 0 || len(got.classics) != 0 || len(got.picks("all", 1)) != 0 {
		t.Fatal("absent or personal editions must not activate the rotation")
	}
}
