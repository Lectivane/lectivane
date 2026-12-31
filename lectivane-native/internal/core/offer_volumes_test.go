package core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func volumePair() (M, M) {
	audio := M{"id": "apple:audio", "title": "Harry Potter à L'école des Sorciers", "author": "J.K. Rowling",
		"language": "Français", "formats": []string{"audio"}, "year": "2017", "isbn": "9780000000001"}
	print := M{"id": "grimmory:print", "title": "Harry Potter à l’Ecole des Sorciers", "author": "Rowling, J. K.",
		"language": "fr", "formats": []string{"book"}, "seriesName": "Harry Potter", "seriesNumber": "01", "isbn": "9780000000002"}
	return audio, print
}

func storeVolumePair(t *testing.T, a *App, audio, book M) {
	t.Helper()
	ctx := t.Context()
	if err := a.saveBooks(ctx, []M{audio, book}); err != nil {
		t.Fatal(err)
	}
	if err := a.put(ctx, "grimmory", M{"enabled": true, "serverLabel": "private-server", "shareFiles": false}); err != nil {
		t.Fatal(err)
	}
	if err := a.exec(ctx, "INSERT INTO library(origin,book_id,format) VALUES('grimmory',?,'book')", book["id"]); err != nil {
		t.Fatal(err)
	}
}

func TestSeriesReleaseCrossCatalogue(t *testing.T) {
	a := testApp(t)
	audio, book := volumePair()
	storeVolumePair(t, a, audio, book)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/search" || strings.Contains(r.URL.RawQuery, "9780000000002") {
			t.Error("unexpected request to indexer")
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		fmt.Fprintf(w, `[{"protocol":"torrent","title":%q,"downloadUrl":"https://test.invalid/audio","size":478988800,"seeders":53},
			{"protocol":"torrent","title":%q,"downloadUrl":"https://test.invalid/sequel","size":478988800,"seeders":99}]`,
			inlineAudioLabel, strings.Replace(inlineAudioLabel, ".T1.", ".T2.", 1))
	}))
	defer server.Close()
	call(t, a, "Admin", "services/prowlarr", M{"url": server.URL, "enabled": true, "key": "index"}, 200)
	if err := a.put(t.Context(), "torrent", M{"enabled": true, "url": server.URL}); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Admin", "policies/2", M{"audio": "auto", "distantResults": "deny"}, 200)
	var selected ticket
	for _, name := range []string{"Admin", "Alice"} {
		call(t, a, name, "discovery/preferences", M{"language": "fr"}, 200)
		result := call(t, a, name, "suggestions", M{"id": audio["id"], "format": "audio", "view": "cards", "refresh": true}, 200)
		rows := asList(result["rows"])
		if len(rows) != 1 || obj(rows[0])["title"] != inlineAudioLabel {
			t.Fatalf("%s: expected only T1 in main results, got %d", name, len(rows))
		}
		card := obj(rows[0])
		if card["match"] != "Correspondance probable" || !strings.Contains(str(card, "comparison"), "Tome 1 confirmé (Grimmory)") ||
			!yes(card["partial"]) || yes(card["strongMatch"]) || yes(card["direct"]) != (name == "Admin") || name == "Admin" && !yes(card["requireAck"]) {
			t.Fatal("manual confirmation and permissions", name, card["match"], card["comparison"], card["partial"], card["direct"], card["requireAck"])
		}
		for _, hidden := range []string{"private-server", "grimmory:print", "9780000000002", "test.invalid"} {
			if strings.Contains(encoded(result), hidden) {
				t.Fatal("private metadata exposed")
			}
		}
		if name == "Admin" {
			selected = a.tickets[str(card, "ticket")]
			call(t, a, name, "select", M{"ticket": card["ticket"]}, 403)
		}
	}
	if _, why := a.matchTicket(t.Context(), audio, selected, "fr"); selected.volume != "1" || why != "" || selected.data["volumeSource"] != nil {
		t.Fatal("ticket lost evidence or leaked the providing library")
	}
	if err := a.put(t.Context(), "grimmory", M{"enabled": false}); err != nil {
		t.Fatal(err)
	}
	if _, why := a.matchTicket(t.Context(), audio, selected, "fr"); why == "" {
		t.Fatal("stale confirmation after revocation")
	}
	if c, ok := assess(audio, releaseFixture(inlineAudioLabel), "audio", "", "fr"); ok && c.strict {
		t.Error("cross-reference allowed automatic selection")
	}
	if got, err := a.book(t.Context(), str(audio, "id")); err != nil || encoded(got) != encoded(audio) {
		t.Error("selected edition changed")
	}
}

func TestOfferVolumeAudioToPrint(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	target, other := volumePair()
	target["formats"], other["formats"] = []string{"book"}, []string{"audio"}
	other["seriesNumber"] = "123"
	storeVolumePair(t, a, target, other)
	if err := a.exec(ctx, "UPDATE library SET format='audio' WHERE book_id=?", other["id"]); err != nil {
		t.Fatal(err)
	}
	match := a.offerMatcher(ctx, target, "book")
	for _, lang := range []string{"FR", "EN", ""} {
		label := "Harry Potter T123 à l'école des Sorciers J.K. Rowling " + lang + " EPUB"
		c, why := match(releaseFixture(label), "", "any", false)
		if why != "" || c.strict || !yes(c.row["review"]) || yes(c.row["volumeConfirmed"]) != (lang == "FR") {
			t.Errorf("language %q: %s %+v", lang, why, c.row)
		}
	}
	if err := a.exec(ctx, `INSERT INTO library_editions(origin,book_id,format,revision,data)
		VALUES('grimmory',?,'audio','1',?)`, other["id"], encoded(M{"id": "ol:corrected", "title": "Un autre titre"})); err != nil {
		t.Fatal(err)
	}
	if got := a.catalogueVolume(ctx, target, "book"); got.number != "" {
		t.Error("stored title used instead of the corrected edition")
	}
}

func TestOfferVolumeIdentity(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	audio, book := volumePair()
	storeVolumePair(t, a, audio, book)
	for _, tt := range []struct {
		name        string
		target, ref M
		want        string
	}{
		{"same work across formats", nil, nil, "1"},
		{"edition title", M{"title": "Autre", "audioEdition": M{"title": audio["title"]}}, nil, "1"},
		{"edition in other language", M{"audioEdition": M{"language": "en"}}, nil, ""},
		{"unknown language", nil, M{"language": ""}, ""},
		{"translation", nil, M{"language": "en"}, ""},
		{"unknown author", M{"author": "Auteur inconnu"}, M{"author": "Auteur inconnu"}, ""},
		{"other author", nil, M{"author": "A. Rowling"}, ""},
		{"subtitle", nil, M{"title": str(book, "title") + " — Le retour"}, ""},
		{"adaptation", M{"title": "Une adaptation"}, M{"title": "Une adaptation"}, ""},
		{"omnibus", M{"title": "Les portes, intégrale"}, M{"title": "Les portes, intégrale"}, ""},
		{"number is part of title", M{"title": "Harry Potter T2"}, M{"title": "Harry Potter T2"}, ""},
		{"series title alone", M{"title": "Harry Potter"}, M{"title": "Harry Potter"}, ""},
		{"different cycle", M{"seriesName": "Un autre cycle"}, nil, ""},
		{"explicit edition wins", M{"audioEdition": M{"seriesNumber": "2"}}, nil, ""},
		{"explicit book wins", M{"seriesNumber": "3"}, nil, ""},
		{"provisional", nil, M{"provisional": true}, ""},
		{"comic adaptation", nil, M{"genre": "Manga"}, ""},
		{"fraction", nil, M{"seriesNumber": "1.5"}, ""},
		{"invalid position", nil, M{"seriesNumber": "1-3"}, ""},
		{"source edition author", nil, M{"bookEdition": M{"author": "Other writer"}}, ""},
		{"source edition number", nil, M{"bookEdition": M{"seriesNumber": "123"}}, "123"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			target, ref := combine(audio, tt.target), combine(book, tt.ref)
			if err := a.saveBooks(ctx, []M{target, ref}); err != nil {
				t.Fatal(err)
			}
			if got := a.catalogueVolume(ctx, target, "audio"); got.number != tt.want {
				t.Errorf("expected %q, got %+v", tt.want, got)
			}
		})
	}
}

func TestOfferVolumeConsensus(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	audio, book := volumePair()
	storeVolumePair(t, a, audio, book)
	check := func(want string) {
		t.Helper()
		if got := a.catalogueVolume(ctx, audio, "audio"); got.number != want {
			t.Fatalf("want %q, got %+v", want, got)
		}
	}
	second := combine(book, M{"id": "ol:public", "seriesNumber": "1"})
	store := func(b M) {
		t.Helper()
		if err := a.saveBooks(ctx, []M{b}); err != nil {
			t.Fatal(err)
		}
	}
	store(second)
	check("1")
	store(combine(second, M{"seriesNumber": "2"}))
	check("")
	got, why := a.offerMatcher(ctx, audio, "audio")(releaseFixture(inlineAudioLabel), "", "fr", false)
	if why != "" || got.row["match"] != "Tome à vérifier" || yes(got.row["volumeConfirmed"]) || got.strict {
		t.Fatal("conflicting positions", got.row)
	}
	store(combine(second, M{"seriesName": "Autre cycle"}))
	check("")
	if err := a.put(ctx, "openlibrary", M{"enabled": false}); err != nil {
		t.Fatal(err)
	}
	check("1")
	if err := a.exec(ctx, "INSERT INTO series_catalog(id,name,author,total) VALUES('cycle','Harry Potter','J.K. Rowling',7)"); err != nil {
		t.Fatal(err)
	}
	if err := a.exec(ctx, "INSERT INTO series_links(book_id,series_id,position) VALUES(?,'cycle','2')", book["id"]); err != nil {
		t.Fatal(err)
	}
	check("2")
	if err := a.exec(ctx, "INSERT INTO series_links(book_id,series_id,position) VALUES(?,'cycle','3')", audio["id"]); err != nil {
		t.Fatal(err)
	}
	check("3")
	if got, err := a.book(ctx, str(book, "id")); err != nil || got["seriesNumber"] != "01" {
		t.Error("overwrote imported number")
	}
}

func TestOfferVolumeRights(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	audio, book := volumePair()
	storeVolumePair(t, a, audio, book)
	exec := func(q string, args ...any) {
		t.Helper()
		if err := a.exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string) {
		t.Helper()
		if got := a.catalogueVolume(ctx, audio, "audio"); got.source != want {
			t.Fatalf("want %q, got %+v", want, got)
		}
	}
	check("Grimmory")
	if err := a.put(ctx, "grimmory", M{"enabled": false}); err != nil {
		t.Fatal(err)
	}
	check("")
	exec("DELETE FROM library WHERE book_id=?", book["id"])
	if err := a.put(ctx, "grimmory", M{"enabled": true}); err != nil {
		t.Fatal(err)
	}
	check("")
	exec("INSERT INTO library(origin,book_id,format) VALUES('personal:2',?,'book')", book["id"])
	check("")
	const origin = "kavita-0123456789ab"
	ref := combine(book, M{"id": origin + ":copy"})
	if err := a.saveBooks(ctx, []M{ref}); err != nil {
		t.Fatal(err)
	}
	if err := a.put(ctx, origin, M{"enabled": true, "serverLabel": "private-server"}); err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO library(origin,book_id,format) VALUES(?,?,'book')", origin, ref["id"])
	exec("INSERT INTO community_servers(id,provider,label,manager,url) VALUES(?,'kavita','private-server',2,'https://library.invalid')", origin)
	check("")
	exec("UPDATE community_servers SET approved=1 WHERE id=?", origin)
	check("Kavita")
	exec("UPDATE users SET enabled=0 WHERE id=2")
	check("")
	exec("UPDATE community_servers SET manager=3 WHERE id=?", origin)
	check("Kavita")
	exec("UPDATE community_servers SET retired=1 WHERE id=?", origin)
	check("")
}
