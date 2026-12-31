package core

import (
	"fmt"
	"strings"
	"testing"
)

func TestOfferVolumeSeriesPrefix(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	audio := M{"id": "hce:audio", "title": "Iron Flame", "author": "Rebecca Yarros", "language": "fr", "preferred": "audio", "formats": []string{"audio"}}
	book := M{"id": "grimmory:book", "title": "The Empyrean T2 : Iron Flame", "seriesName": "The Empyrean", "seriesNumber": "2", "author": "Yarros, Rebecca", "language": "Français", "formats": []string{"book"}}
	storeVolumePair(t, a, audio, book)
	label := "The.Empyrean.2.Iron.Flame.Rebecca.Yarros.FR.[MP3.64.KBPS]-NOTAG"
	r := releaseFixture(label)
	check := func(expected bool) {
		t.Helper()
		c, why := a.offerMatcher(ctx, audio, "audio")(r, "", "fr", true)
		if why != "" || c.strict || !yes(c.row["review"]) || yes(c.row["volumeConfirmed"]) != expected || expected && (c.row["volumeSource"] != "Grimmory" || c.row["detectedVolume"] != "2") {
			t.Fatalf("prefix confirmed=%v: %s %+v", expected, why, c)
		}
	}
	check(true)
	if audio["seriesNumber"] != nil || r["title"] != label {
		t.Fatal("notice ou annonce modifiée")
	}
	if old, ok := assess(audio, r, "audio", "", "fr"); ok && old.strict {
		t.Fatal("automatic candidate")
	}
	for _, bad := range []string{"The.Empyrean.3.", "Other.Series.2."} {
		c, why := a.offerMatcher(ctx, audio, "audio")(releaseFixture(strings.Replace(label, "The.Empyrean.2.", bad, 1)), "", "fr", true)
		if why == "" && yes(c.row["volumeConfirmed"]) {
			t.Fatal(bad)
		}
	}
	for _, change := range []M{
		{"seriesName": "Autre cycle"}, {"seriesNumber": "3"}, {"language": "en"}, {"author": "R. Yarros"},
		{"title": "The Empyrean T2 : Iron Flame La suite"}, {"title": "The Empyrean T2-T3 : Iron Flame"},
		{"title": "The Empyrean 2 : Iron Flame"}, {"title": "The Empyrean T2 : Iron Flame, adaptation"},
		{"title": "The Empyrean T2 : Iron Flame", "genre": "Manga"},
	} {
		if err := a.saveBooks(ctx, []M{combine(book, change)}); err != nil {
			t.Fatal(err)
		}
		check(false)
	}
}

func eragonEditions(t *testing.T, a *App) (M, M, M) {
	t.Helper()
	target := M{"id": "hc:work", "title": "Eragon", "author": "Christopher Paolini", "formats": []string{"book", "audio"}, "preferred": "book"}
	book := combine(target, M{"id": "grimmory:print", "language": "fr", "seriesName": "L'Héritage", "seriesNumber": "1", "formats": []string{"book"}})
	audio := combine(target, M{"id": "hce:spoken", "title": "Eragon: Eragon 1", "language": "Français", "preferred": "audio", "formats": []string{"audio"}})
	storeVolumePair(t, a, target, book)
	if err := a.put(t.Context(), "hardcover", M{"enabled": true}); err != nil {
		t.Fatal(err)
	}
	return target, book, audio
}

const eragonSpoken = "Cycle de l'Héritage T01 Eragon Christopher Paolini 2019 FR MP3 128kbps LIESKEY"

func TestOfferVolumeLanguageEvidence(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	target, book, audio := eragonEditions(t, a)
	check := func(b M, label string, expected bool) {
		t.Helper()
		c, why := a.offerMatcher(ctx, b, "audio")(releaseFixture(label), "", "fr", true)
		if (why == "" && yes(c.row["volumeConfirmed"])) != expected || expected && (c.strict || !yes(c.row["review"]) || yes(c.row["distant"]) || str(c.row, "volumeSource") == "" || c.row["language"] != "fr") {
			t.Fatalf("confirmed=%v for %v: %s %+v", expected, b["title"], why, c)
		}
	}
	check(target, eragonSpoken, false)
	if err := a.saveBooks(ctx, []M{audio}); err != nil {
		t.Fatal(err)
	}
	check(target, eragonSpoken, true)
	check(audio, eragonSpoken, true)
	selection := ticket{data: releaseFixture(eragonSpoken), format: "audio", volume: "1"}
	if _, why := a.matchTicket(ctx, target, selection, "fr"); why != "" {
		t.Fatal("valid selection rejected")
	}
	if target["language"] != nil || audio["title"] != "Eragon: Eragon 1" {
		t.Fatal("catalogue changed")
	}
	for _, label := range []string{strings.Replace(eragonSpoken, " FR ", " EN ", 1), strings.Replace(eragonSpoken, " FR ", " ", 1), strings.Replace(eragonSpoken, "T01", "T02", 1), strings.Replace(eragonSpoken, "Christopher", "Chris", 1)} {
		check(target, label, false)
		check(audio, label, false)
	}
	for _, lang := range []string{"en", "fr/en", "non pris en charge"} {
		check(combine(target, M{"language": lang}), eragonSpoken, false)
	}
	for _, change := range []M{{"title": "Eragon 1"}, {"title": "Eragon: Eragon 2"}, {"title": "Eragon: Suite 1"}, {"language": "de"}, {"genre": "Manga"}, {"author": "X Paolini"}, {"language": ""}, {"provisional": true}} {
		if err := a.saveBooks(ctx, []M{combine(audio, change)}); err != nil {
			t.Fatal(err)
		}
		check(target, eragonSpoken, false)
	}
	if err := a.saveBooks(ctx, []M{audio}); err != nil {
		t.Fatal(err)
	}
	if err := a.put(ctx, "hardcover", M{"enabled": false}); err != nil {
		t.Fatal(err)
	}
	check(target, eragonSpoken, false)
	if _, why := a.matchTicket(ctx, target, selection, "fr"); why == "" {
		t.Fatal("missing language evidence did not invalidate ticket")
	}
	if err := a.put(ctx, "hardcover", M{"enabled": true}); err != nil {
		t.Fatal(err)
	}
	if err := a.saveBooks(ctx, []M{combine(book, M{"id": "apple:translation", "language": "de"})}); err != nil {
		t.Fatal(err)
	}
	check(target, eragonSpoken, false)
}

func TestOfferVolumeIndependentProviders(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	target, book, audio := eragonEditions(t, a)
	write := func(list ...M) {
		t.Helper()
		if err := a.saveBooks(ctx, list); err != nil {
			t.Fatal(err)
		}
	}
	duplicate := combine(book, M{"id": "grimmory:second"})
	write(duplicate)
	if err := a.exec(ctx, "INSERT INTO library(origin,book_id,format) VALUES('grimmory',?,'book')", duplicate["id"]); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		if h := a.catalogueVolume(ctx, target, "audio"); h.number != want {
			t.Fatalf("expected %q, got %+v", want, h)
		}
	}
	check("")
	write(audio)
	check("1")
	write(combine(audio, M{"seriesNumber": "2"}))
	check("")
	write(audio)
	var tooMany []M
	for i := range 65 {
		tooMany = append(tooMany, combine(book, M{"id": fmt.Sprintf("hce:copy%02d", i)}))
	}
	write(tooMany...)
	check("")
}

func TestTorrentProbableNeedsReview(t *testing.T) {
	b := M{"title": "Eragon", "author": "Christopher Paolini", "language": "fr"}
	for _, tt := range []struct {
		suffix string
		ack    bool
	}{
		{"EPUB", false}, {"EPUB NOTAG", true}, {"Edition collector FR EPUB", true},
	} {
		c, why := manualCandidate(b, releaseFixture("Eragon Christopher Paolini FR "+tt.suffix), "book", "", "fr", false)
		if why != "" || needsReviewAck(c, true) != tt.ack || needsReviewAck(c, false) {
			t.Errorf("%s: %s %+v", tt.suffix, why, c)
		}
	}
}
