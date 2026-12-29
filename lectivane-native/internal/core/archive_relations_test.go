package core

import "testing"

func TestArchiveRelationsSameServerOnly(t *testing.T) {
	archive := func(source, group, title, series string) archiveHint {
		return archiveKeys(source, M{"archiveGroup": group, "title": title, "seriesName": series, "archiveShelf": "book"})
	}
	entries := []archiveHint{
		archive("grimmory", "g", "Les voyageurs T08", "Les voyageurs"),
		archive("grimmory", "one", "Les Voyageurs 01", ""),
		archive("komga", "two", "Les voyageurs 01", ""),
		archive("grimmory", "z", "Les voyageurs du temps 01", ""),
		archive("grimmory", "art", "Les voyageurs Artbook", ""),
		archive("grimmory", "date", "Les voyageurs 2020", ""),
		archive("grimmory", "h", "Les voyageurs T09", "Les voyageurs"),
	}
	for _, test := range []struct {
		labels   M
		one, art string
	}{
		{M{"g": "manga"}, "manga", "manga"},
		{M{"g": "manga", "one": "bd"}, "", "manga"},
		{M{"g": "manga", "h": "bd"}, "review", "review"},
		{M{}, "", ""},
	} {
		got := M{}
		archiveRelations(entries, test.labels, got)
		if str(got, "one") != test.one || str(got, "art") != test.art || got["two"] != nil || got["z"] != nil || got["date"] != nil || got["g"] != nil || got["h"] != nil {
			t.Errorf("labels %v: got %v", test.labels, got)
		}
	}
}

func TestArchiveRelationsIdentityAndLegacy(t *testing.T) {
	entry := func(group, author, kind string, volume int) archiveHint {
		return archiveKeys("komga", M{"archiveGroup": group, "archiveLegacyGroup": group + "-old", "author": author, "title": "Les îles", "seriesNumber": volume, "copyCategory": kind})
	}
	entries := []archiveHint{entry("a", "Éric", "", 1), entry("b", "Eric", "", 1), entry("c", "Eric", "", 2),
		entry("d", "Auteur inconnu", "bd", 1), entry("e", "Auteur inconnu", "", 1)}
	got := M{}
	archiveRelations(entries, M{"a-old": "manga"}, got)
	if len(got) != 1 || got["b"] != "manga" {
		t.Fatal(got)
	}
	got = M{}
	archiveRelations(append(entries, entry("x", "Eric", "bd", 1)), M{"a-old": "manga"}, got)
	if len(got) != 1 || got["b"] != "review" {
		t.Fatal(got)
	}
}
