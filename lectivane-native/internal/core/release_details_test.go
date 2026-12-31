package core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func releaseFixture(label string) M {
	return M{"provider": "prowlarr", "source": "torrent", "title": label, "seeds": 10, "size": 150000000}
}

const inlineAudioLabel = "Harry.Potter.T1.A.l.ecole.des.sorciers.J.K.Rowling.2017.FR.[M4B.126kbps]-NOTAG"

func TestSeriesReleaseInlineVolume(t *testing.T) {
	b := M{"title": "Harry Potter à L'école des Sorciers", "author": "J.K. Rowling", "year": "2017", "formats": []string{"audio"}}
	known := combine(b, M{"seriesName": "Harry Potter", "seriesNumber": "01"})
	for _, tc := range []struct {
		book                  M
		label, format, volume string
		confirmed             bool
	}{
		{b, inlineAudioLabel, "audio", "1", false},
		{known, inlineAudioLabel, "audio", "1", true},
		{b, "Rowling J K Harry Potter vol. I à lécole des sorciers FR MP3 64 kbps", "audio", "1", false},
		{combine(b, M{"formats": []string{"book"}}), "Harry Potter tome 001 à l'école des Sorciers J.K. Rowling FR EPUB", "book", "1", false},
		{M{"title": "Les Veilleurs du large", "author": "Léa Dumas", "genre": "BD"}, "Les Veilleurs T02 du large Léa Dumas FR CBZ", "book", "2", false},
		{M{"title": "Les Veilleurs du large", "author": "Léa Dumas", "genre": "Manga", "seriesNumber": "1", "bookEdition": M{"seriesNumber": "2", "seriesName": "Les Veilleurs"}}, "Les Veilleurs Volume II du large Léa Dumas FR EPUB3", "book", "2", true},
	} {
		r := releaseFixture(tc.label)
		q := str(tc.book, "title")
		for _, allow := range []bool{false, true} {
			got, why := manualCandidate(tc.book, r, tc.format, q, "fr", allow)
			if why != "" || got.strict || !yes(got.row["review"]) || yes(got.row["distant"]) || yes(got.row["otherFormat"]) || got.row["detectedVolume"] != tc.volume || yes(got.row["volumeConfirmed"]) != tc.confirmed || got.row["language"] != "fr" {
				t.Errorf("%s : %s %+v", tc.label, why, got)
				continue
			}
			evidence := comparison(tc.book, r, tc.format, got.row)
			if !strings.Contains(evidence, "Titre retrouvé · auteur retrouvé · tome "+tc.volume) || strings.Contains(evidence, "confirmé") != tc.confirmed {
				t.Error(evidence)
			}
		}
		if auto, ok := assess(tc.book, r, tc.format, q, "fr"); ok && auto.strict || r["title"] != tc.label {
			t.Error("automatisation ou libellé modifié", tc.label)
		}
	}
}

func TestSeriesReleaseInlineConflicts(t *testing.T) {
	b := M{"title": "Harry Potter à l’école des sorciers", "author": "J. K. Rowling", "seriesName": "Harry Potter", "seriesNumber": "1", "formats": []string{"audio"}, "isbn": "9782221127483"}
	for _, change := range [][2]string{
		{"T1", "T2"}, {"T1", "T0"}, {"T1", "T1.T2"}, {"T1", "T01-03"}, {"T1", "T1.5"}, {"T1", "T1.Ch.02"},
		{"T1", "Integrale.1"}, {"T1", "Partie.1"}, {"T1", "1"}, {"T1", "T1.Hors.Serie"}, {"T1", "T1.Pack"},
		{"T1", "T1.9782266320481"}, {"J.K.Rowling", "John.Rowling"}, {"J.K.Rowling", "Rowling"},
		{"des.sorciers", "des.mages"}, {"ecole", "ecoles"}, {"M4B", "EPUB"}, {"M4B", "M4B.exe"},
	} {
		label := strings.Replace(inlineAudioLabel, change[0], change[1], 1)
		if got, why := manualCandidate(b, releaseFixture(label), "audio", str(b, "title"), "fr", true); why == "" && !yes(got.row["distant"]) {
			t.Errorf("proposition inattendue %s : %+v", label, got)
		}
	}
	for _, changes := range []M{
		{"audioEdition": M{"seriesNumber": "2"}},
		{"seriesName": "Un autre cycle"},
		{"title": "Harry Potter à l’école des sorciers, tome 2"},
	} {
		if got, why := manualCandidate(combine(b, changes), releaseFixture(inlineAudioLabel), "audio", "", "fr", false); why == "" {
			t.Errorf("%v : %+v", changes, got)
		}
	}
}

func TestSeriesReleaseInlineCards(t *testing.T) {
	a := testApp(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/v1/search" {
			t.Error("appel inattendu")
			http.Error(w, "refus", http.StatusForbidden)
			return
		}
		fmt.Fprintf(w, `[
		  {"protocol":"torrent","title":%q,"downloadUrl":"https://test.invalid/audio","seeders":53},
		  {"protocol":"torrent","title":%q,"downloadUrl":"https://test.invalid/en","seeders":54},
		  {"protocol":"torrent","title":%q,"downloadUrl":"https://test.invalid/print","seeders":90}
		]`, inlineAudioLabel, strings.Replace(inlineAudioLabel, ".FR.", ".EN.", 1), strings.Replace(inlineAudioLabel, "M4B", "EPUB", 1))
	}))
	defer server.Close()
	call(t, a, "Admin", "services/prowlarr", M{"url": server.URL, "enabled": true, "key": "index"}, 200)
	call(t, a, "Admin", "policies/2", M{"audio": "auto", "distantResults": "deny"}, 200)
	b := M{"id": "inline-audio", "title": "Harry Potter à L'école des Sorciers", "author": "J.K. Rowling", "formats": []string{"audio"}, "preferred": "audio", "language": "Français", "year": "2017"}
	if err := a.saveBooks(t.Context(), []M{b}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Alice", "Admin"} {
		call(t, a, name, "discovery/preferences", M{"language": "fr"}, 200)
		result := call(t, a, name, "suggestions", M{"id": b["id"], "format": "audio", "view": "cards"}, 200)
		rows := asList(result["rows"])
		if len(rows) != 1 || strings.Contains(encoded(result), "test.invalid") {
			t.Fatalf("%s : %d propositions", name, len(rows))
		}
		card := obj(rows[0])
		if card["title"] != inlineAudioLabel || card["type"] != "M4B" || card["match"] != "Tome 1 à vérifier" || !yes(card["partial"]) || !strings.Contains(str(card, "comparison"), "Titre et auteur retrouvés") || yes(card["direct"]) && (name == "Alice" || !yes(card["requireAck"])) {
			t.Error("carte ou droits incorrects", name, card["match"], card["comparison"])
		}
	}
}

func TestSeriesReleaseSuggestions(t *testing.T) {
	a := testApp(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/v1/search" {
			t.Errorf("requête inattendue : %s", r.Method)
			http.Error(w, "refus", http.StatusForbidden)
			return
		}
		fmt.Fprint(w, `[
		  {"protocol":"torrent","title":"Iron Flame FR MP3","downloadUrl":"https://test.invalid/incomplete","seeders":100},
		  {"protocol":"torrent","title":"The.Empyrean.2.Iron.Flame.Rebecca.Yarros.FR.[MP3.64.KBPS]-NOTAG","downloadUrl":"https://test.invalid/series","seeders":4},
		  {"protocol":"torrent","title":"The.Empyrean.T02.Iron.Flame.Rebecca.Yarros.FR.[EPUB]-NOTAG","downloadUrl":"https://test.invalid/print"},
		  {"protocol":"torrent","title":"The.Empyrean.T02.Iron.Flame.Rebecca.Yarros.EN.[MP3.64.KBPS]-NOTAG","downloadUrl":"https://test.invalid/other"},
		  {"protocol":"torrent","title":"The.Empyrean.T02.Iron.Flame.Rebecca.Yarros.[MP3.64.KBPS]-NOTAG","downloadUrl":"https://test.invalid/unknown"},
		  {"protocol":"torrent","title":"Iron Flame Rebecca Yarros FR M4B","downloadUrl":"https://test.invalid/exact","seeders":3}
		]`)
	}))
	defer server.Close()
	call(t, a, "Admin", "services/prowlarr", M{"url": server.URL, "enabled": true, "key": "index"}, 200)
	call(t, a, "Admin", "policies/2", M{"audio": "auto", "distantResults": "deny"}, 200)
	b := M{"id": "sample-iron", "title": "Iron Flame", "author": "Rebecca Yarros", "formats": []string{"audio"}, "language": "Français", "preferred": "audio"}
	if err := a.saveBooks(t.Context(), []M{b}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Alice", "Admin"} {
		call(t, a, name, "discovery/preferences", M{"language": "fr"}, 200)
		result := call(t, a, name, "suggestions", M{"id": b["id"], "format": "audio", "view": "cards"}, 200)
		rows := asList(result["rows"])
		if len(rows) != 3 || !strings.Contains(str(obj(rows[0]), "title"), "M4B") || !strings.Contains(str(obj(rows[1]), "title"), "MP3.64") || strings.Contains(encoded(result), "test.invalid") {
			t.Fatalf("%s : %d propositions, ordre ou projection incorrect", name, len(rows))
		}
		if got := obj(rows[1]); got["match"] != "Tome 2 à vérifier" || yes(got["distant"]) || !strings.Contains(str(got, "comparison"), "Titre et auteur retrouvés") || name == "Alice" && yes(got["direct"]) {
			t.Fatal("classement ou droits sur la proposition", name, got["match"])
		}
	}
}

func TestSeriesReleaseLabels(t *testing.T) {
	book := M{"title": "Iron Flame", "author": "Rebecca Yarros"}
	for _, tt := range []struct{ label, format, ext, position string }{
		{"The.Empyrean.2.Iron.Flame.Rebecca.Yarros.FR.[MP3.64.KBPS]-NOTAG", "audio", "mp3", "2"},
		{"The.Empyrean.T02.Iron.Flame.Rebecca.Yarros.FR.[EPUB]-NOTAG", "book", "epub", "2"},
		{"Rebecca Yarros - The Empyrean - T2 - Iron Flame - epub.epub", "book", "epub", "2"},
		{"Yarros Rebecca - The Empyrean vol. II - Iron Flame FR M4B 96kbps", "audio", "m4b", "2"},
		{"Iron.Flame.Rebecca.Yarros.FR.[MP3.64.KBPS]-NOTAG", "audio", "mp3", ""},
	} {
		row := releaseFixture(tt.label)
		for _, allow := range []bool{false, true} {
			got, reason := manualCandidate(book, row, tt.format, str(book, "title"), "fr", allow)
			if reason != "" || got.strict || yes(got.row["distant"]) || got.row["ext"] != tt.ext || str(got.row, "detectedVolume") != tt.position || yes(got.row["volumeConfirmed"]) || !yes(got.row["review"]) {
				t.Errorf("%s => %q %+v", tt.label, reason, got)
			}
			if strings.Contains(tt.label, "FR") && got.row["language"] != "fr" {
				t.Errorf("langue perdue %v", got.row)
			}
			if !strings.Contains(tt.label, "FR") && str(got.row, "language") != "" {
				t.Error("langue inventée")
			}
		}
		if info, ok := assess(book, row, tt.format, "", "fr"); ok && info.strict {
			t.Error("sélection automatique indue")
		}
		if str(row, "title") != tt.label || row["match"] != nil {
			t.Error("original modifié")
		}
	}
}

func TestSeriesReleaseEdition(t *testing.T) {
	book := M{"title": "La traversée du lac", "author": "Nina Roche", "seriesNumber": "12",
		"bookEdition": M{"seriesName": "Les aventures", "seriesNumber": "123"}}
	r := releaseFixture("Les aventures T123 La traversée du lac Nina Roche FR EPUB")
	c, why := manualCandidate(book, r, "book", "", "fr", false)
	if why != "" || !yes(c.row["volumeConfirmed"]) || c.row["detectedVolume"] != "123" || c.strict {
		t.Fatal("numéro propre à l’édition ignoré", why, c.row)
	}
	r["title"] = "Les aventures T12 La traversée du lac Nina Roche FR EPUB"
	if _, why := manualCandidate(book, r, "book", "", "fr", false); why == "" {
		t.Error("le tome du catalogue ne doit pas masquer celui de l’édition")
	}
}

func TestSeriesReleaseCertainty(t *testing.T) {
	b := M{"title": "Sous les étoiles", "author": "Léa Dumas", "seriesName": "Les chemins", "seriesNumber": "2"}
	r := releaseFixture("Les.Chemins.02.Sous.les.etoiles.Dumas.Lea.FR.[MP3.64.kbps]-NOTAG")
	got, reason := manualCandidate(b, r, "audio", "", "fr", false)
	if reason != "" || !yes(got.row["volumeConfirmed"]) || got.strict {
		t.Fatalf("tome connu : %s %+v", reason, got)
	}
	got.row["comparison"] = comparison(b, r, "audio", got.row)
	if !strings.Contains(str(got.row, "comparison"), "tome 2 confirmé") {
		t.Fatal(got.row)
	}
	for _, lang := range []string{"en", "it", "es", "pt"} {
		v := offerView{lang: lang}
		for _, known := range []bool{false, true} {
			card := v.card(combine(got.row, M{"volumeConfirmed": known}))
			body := str(card, "match") + " " + str(card, "comparison")
			if strings.Contains(body, "{n}") || strings.Contains(body, "retrouvés") || !strings.Contains(body, "2") {
				t.Error(lang, body)
			}
		}
	}
	for _, label := range []string{
		"Les chemins 3 Sous les étoiles Léa Dumas FR MP3 64 kbps",
		"Les chemins T01 Sous les étoiles Léa Dumas FR MP3",
		"Les autres 2 Sous les étoiles Léa Dumas FR MP3",
		"Les chemins T02 T03 Sous les étoiles Léa Dumas FR MP3",
		"Les chemins 1.2 Sous les étoiles Léa Dumas FR MP3",
		"Les chemins 2 Sous les étoiles T03 Léa Dumas FR MP3",
		"Les chemins 2 Sous les étoiles Léa Dupont FR MP3",
		"Les chemins 2 Sous les étoiles Léa Dumas FR EPUB",
		"Les chemins 2 Sous les étoiles Léa Dumas FR MP3 pack",
		"Les chemins 2 Sous les étoiles Léa Dumas FR MP3 extrait",
		"Les chemins 2 Sous les étoiles Léa Dumas FR MP3.exe",
		"Les chemins 2 Sous les étoiles Léa Dumas FR MP3 9782266320481",
	} {
		row := releaseFixture(label)
		other := combine(b, M{"isbn": "9782221127483", "formats": []string{"audio"}})
		if info, why := manualCandidate(other, row, "audio", "", "fr", false); why == "" {
			t.Errorf("%s => %+v", label, info)
		}
	}
	for _, label := range []string{
		"Sous les étoiles 2 Léa Dumas FR MP3 64 kbps",
		"Sous les étoiles Tome 64 kbps Léa Dumas FR MP3",
		"Les chemins 1 2 Sous les étoiles Léa Dumas FR MP3",
		"Les chemins 2 Sous les étoiles Léa Dumas FR MP3 64",
		"Les chemins 2 Sous les étoiles Léa Dumas FR MP3 64 kbps tome 3",
		"Les chemins 2 Sous les étoiles Léa Dumas FR MP3 64 kbps 2",
	} {
		if info, why := manualCandidate(M{"title": b["title"], "author": b["author"]}, releaseFixture(label), "audio", "", "fr", false); why == "" {
			t.Errorf("%s => %+v", label, info)
		}
	}
}
