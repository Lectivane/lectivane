package core

import (
	"strings"
	"testing"
)

func TestReviewCardDifferences(t *testing.T) {
	for _, tc := range []struct{ old, next, prefix, before, after, suffix string }{
		{"Issac Asimov", "Isaac Asimov", "Is", "s", "a", "ac Asimov"},
		{"😃<x>", "😃<y>", "😃<", "x", "y", ">"},
		{"Aîné", "Aînée", "Aîné", "", "e", ""},
		{"aaab", "aab", "aa", "a", "", "b"},
		{"œuvre", "œuvre", "œuvre", "", "", ""},
	} {
		got := compareReviewText("Titre", tc.old, tc.next)
		if got.Prefix != tc.prefix || got.Before != tc.before || got.After != tc.after || got.Suffix != tc.suffix {
			t.Errorf("%q to %q: %+v", tc.old, tc.next, got)
		}
	}
}

func TestReviewCardFields(t *testing.T) {
	old := M{"archiveShelf": "bd", "hasCover": true, "title": "Un album", "narrator": "discard"}
	edits := M{"category": "manga", "pages": 88, "reason": "discard", "cover": "https://covers.openlibrary.org/b/id/1.jpg?default=false"}
	row := M{"current": old, "changes": edits, "valid": true, "evidence": M{"signal": "series", "support": 4, "neighbours": 5, "extra": "discard"}}
	for _, lang := range []string{"fr", "en", "es", "pt", "it"} {
		card := reviewCard(row, lang)
		fields := card["fields"].([]reviewChange)
		if strings.Contains(encoded(card), "discard") || !yes(card["selectable"]) || !strings.Contains(str(card, "explanation"), "4 / 5") ||
			len(fields) != 3 || fields[0].Label != interfaceText(lang, "Pages") || fields[1].Label != interfaceText(lang, "Classement") ||
			fields[1].Prefix+fields[1].Before+fields[1].Suffix != interfaceText(lang, "Bande dessinée") ||
			fields[2].Cover != "https://covers.openlibrary.org/b/id/1.jpg" || fields[2].Before != interfaceText(lang, "Jaquette actuelle") {
			t.Fatalf("%s: %v", lang, card)
		}
	}
	edits["cover"] = "https://example.invalid/private"
	if len(reviewChanges("fr", old, edits)) != 2 {
		t.Fatal("unexpected preview link")
	}
}

func TestReviewCardDecisions(t *testing.T) {
	row := M{"current": M{}, "changes": M{"reason": "Édition proche", "cover": "https://covers.openlibrary.org/b/id/1.jpg"}, "valid": true, "replaces": 1,
		"evidence": M{"signal": "illustration", "source": "Catalogue", "year": 2024}}
	card := reviewCard(row, "fr")
	if yes(card["selectable"]) || !yes(card["valid"]) || !yes(card["replaces"]) || card["edition"] != "Catalogue · 2024" || card["explanation"] != "Édition proche" {
		t.Fatal("individual confirmation required", card)
	}
	row["approved"] = 1
	if card = reviewCard(row, "fr"); !yes(card["selectable"]) || yes(card["replaces"]) {
		t.Fatal("undo selection", card)
	}
	row["approved"], row["valid"], row["placeholder"] = 0, false, true
	if card = reviewCard(row, "fr"); yes(card["selectable"]) || yes(card["stale"]) || !strings.Contains(str(card, "explanation"), "inconnu") {
		t.Fatal("unknown author", card)
	}
}
