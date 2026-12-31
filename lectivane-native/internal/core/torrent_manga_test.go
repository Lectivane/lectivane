package core

import (
	"slices"
	"testing"
)

func TestTorrentManualTerms(t *testing.T) {
	b := M{"title": "One Piece Tome 1", "author": "Eiichiro Oda", "genre": "Manga", "seriesName": "One Piece", "seriesNumber": "1"}
	if terms := manualSearchTerms(b, str(b, "title"), "book"); len(terms) != 3 || canonical(terms[1]) != "one piece t01" || canonical(terms[2]) != "one piece" {
		t.Error(terms)
	}
	if terms := manualSearchTerms(b, "Une recherche libre", "book"); !slices.Equal(terms, []string{"Une recherche libre"}) {
		t.Error(terms)
	}
	if terms := searchTerms(b, str(b, "title"), "book"); !slices.Contains(terms, "Eiichiro Oda") {
		t.Error("automatic terms changed", terms)
	}
	b = M{"title": "Eragon: Eragon 1", "author": "Christopher Paolini"}
	if terms := manualSearchTerms(b, str(b, "title"), "audio"); len(terms) > 3 || terms[1] != "Eragon" {
		t.Error(terms)
	}
}

func TestTorrentMangaVolumes(t *testing.T) {
	b := M{"title": "Berserk - Tome 02", "author": "Kentaro Miura", "genre": "Manga", "language": "fr", "seriesName": "Berserk", "seriesNumber": "2"}
	for _, tc := range []struct {
		label   string
		certain bool
	}{
		{"Berserk Vol. n° 02 Kentaro Miura FR CBZ", true},
		{"Miura Kentaro Berserk Tome N°002 2019 French CBR", true},
		{"Berserk V02 Kentaro Miura FR [CBZ]-NOTAG", false},
		{"Berserk 002 Kentaro Miura FR CBZ", false},
	} {
		r := releaseFixture(tc.label)
		c, why := manualCandidate(b, r, "book", "", "fr", false)
		if why != "" || c.strict || yes(c.row["distant"]) || !yes(c.row["review"]) || c.row["detectedVolume"] != "2" || yes(c.row["volumeConfirmed"]) != tc.certain {
			t.Errorf("%s: %s %+v", tc.label, why, c)
		}
		if a, ok := assess(b, r, "book", "", "fr"); ok && a.strict {
			t.Error("automatic", tc.label)
		}
	}
	for _, part := range []string{"V03", "003", "V02 T01", "V02-04", "V02 V03", "V02 1/2", "C002", "Chapters 1-3", "V02 Chapter 2", "V02 Extrait", "V02 Special", "T02 Artbook", "T02 spin-off", "T02 Light Novel", "T02-T03", "T02.5", "V02 9782221127483", "002-003", "V02 Scans chapitres 1-5", "T02 Omnibus", "T02 à T06", "V02 Livre audio", "V02 Volume II", "V02 EN", "V02 autre auteur"} {
		r := releaseFixture("Berserk " + part + " Kentaro Miura FR CBZ")
		if c, why := manualCandidate(b, r, "book", "", "fr", true); why == "" && !yes(c.row["distant"]) {
			t.Errorf("wrong volume promoted %s %+v", part, c)
		}
	}
	for _, raw := range []string{"Berserk V02 FR CBZ", "Berserk 002 K. Miura FR CBZ", "Berserk 002 Kentaro Miura CBZ", "Berserk V02 Kentaro Miura EN CBZ"} {
		if c, why := manualCandidate(b, releaseFixture(raw), "book", "", "fr", true); why == "" && !yes(c.row["distant"]) {
			t.Error("incomplete", raw)
		}
	}
}

func TestTorrentMangaKinds(t *testing.T) {
	b := M{"title": "One Piece Tome 1", "author": "Eiichiro Oda", "genre": "Manga", "seriesName": "One Piece", "seriesNumber": "1"}
	for label, want := range map[string]string{
		"Chapters 001-080": "chapter", "Chapitres 1 à 9": "chapter", "Chapter #001": "chapter", "Scan 1176": "chapter",
		"V01-V40": "pack", "Volumes 01 à 20": "pack", "V01 et V02": "pack", "T.01 T.02": "pack", "T01 à T05": "pack",
		"Light Novel T01": "derivative", "Guide officiel T01": "derivative", "Artbook T01": "derivative", "T01 Spin-Off": "derivative",
	} {
		r := releaseFixture("One Piece " + label + " Eiichiro Oda FR CBZ")
		if _, why := manualCandidate(b, r, "book", "", "fr", true); why != want {
			t.Errorf("%s: got %q want %q", label, why, want)
		}
		if c, ok := assess(b, r, "book", "", "fr"); ok && c.strict {
			t.Error("automatic", label)
		}
	}
}
