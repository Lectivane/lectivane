package core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTorrentSeriesBoundaries(t *testing.T) {
	b := M{"title": "One Piece Tome 1", "author": "Eiichiro Oda", "genre": "Manga", "seriesName": "One Piece", "seriesNumber": "1"}
	for _, item := range []struct{ label, reason string }{
		{"Oda Eiichiro 2026 One Piece C1176 French CBZ TREAST cbz", "chapter"},
		{"One Piece Ch.001 Eiichiro Oda FR CBZ", "chapter"},
		{"One Piece T01 chapitre 3 Eiichiro Oda FR CBZ", "chapter"},
		{"One Piece Episode 01 Eiichiro Oda FR CBZ", "chapter"},
		{"One Piece DOORS T01 Eiichiro Oda 2020 FR CBZ NOTAG", "derivative"},
		{"One Piece hors-série T01 Eiichiro Oda FR CBZ", "derivative"},
		{"One Piece Tome 1 a 100 3 HS FR CBZ", "pack"},
		{"One Piece 1 à 41 Oda Eiichiro FR CBZ", "pack"},
		{"One Piece T01–T04 Eiichiro Oda FR CBZ", "pack"},
	} {
		r := releaseFixture(item.label)
		if _, reason := manualCandidate(b, r, "book", "", "fr", true); reason != item.reason {
			t.Errorf("%s : %q attendu %q", item.label, reason, item.reason)
		}
		if _, ok := assess(b, r, "book", "", "fr"); ok {
			t.Errorf("sélection automatique possible %s", item.label)
		}
	}
	for _, title := range []string{"One Piece Doors Tome 1", "One Piece Tome 1", "One Piece Chapitre 1176", "One Piece Intégrale"} {
		r := releaseFixture(title + " Eiichiro Oda FR CBZ")
		if _, why := manualCandidate(combine(b, M{"title": title}), r, "book", "", "fr", false); why != "" {
			t.Error(title, why)
		}
	}
}

func TestTorrentPublicationMetadata(t *testing.T) {
	b := M{"title": "Eragon", "author": "Christopher Paolini"}
	label := "Cycle de l'Héritage T01 Eragon Christopher Paolini 2019 FR MP3 128kbps LIESKEY"
	for _, tc := range []struct {
		book                  M
		label, format, volume string
		confirmed             bool
		variant               string
	}{
		{b, label, "audio", "1", false, ""},
		{combine(b, M{"seriesName": "L’Héritage", "seriesNumber": "1"}), label, "audio", "1", true, ""},
		{b, "Eragon Christopher Paolini FR MP3 128kbps LIESKEY", "audio", "", false, ""},
		{M{"title": "L’Attaque des Titans T01", "genre": "Manga", "author": "Hajime Isayama"}, "L Attaque des Titans T001 Hajime Isayama FR CBZ BIBLIOBULLES", "book", "1", true, ""},
		{M{"title": "Tintin au pays des Soviets", "author": "Hergé", "genre": "BD"}, "Tintin T01 Tintin au pays des Soviets Hergé Noir et Blanc Moulinsart 2021 FR CBZ TONER", "book", "1", false, "Noir et blanc"},
		{M{"title": "Tintin au pays des Soviets", "author": "Hergé", "genre": "BD"}, "Tintin T01 Tintin au pays des Soviets Couleur Moulinsart Hergé 2021 FR CBZ TONER", "book", "1", false, "Couleur"},
		{b, "Eragon Edition Collector Christopher Paolini FR EPUB", "book", "", false, "Édition collector"},
		{b, "Eragon Christopher Paolini Edition Originale FR EPUB", "book", "", false, "Édition originale"},
	} {
		r := releaseFixture(tc.label)
		c, why := manualCandidate(tc.book, r, tc.format, "", "fr", true)
		if why != "" || c.strict || yes(c.row["distant"]) || !yes(c.row["review"]) || str(c.row, "detectedVolume") != tc.volume || yes(c.row["volumeConfirmed"]) != tc.confirmed || str(c.row, "editionHint") != tc.variant || str(c.row, "language") != "fr" {
			t.Errorf("%s : %s %+v", tc.label, why, c)
			continue
		}
		if r["title"] != tc.label {
			t.Fatal("libellé modifié")
		}
		if auto, ok := assess(tc.book, r, tc.format, "", "fr"); ok && auto.strict {
			t.Error("automatisation élargie", tc.label)
		}
		c.row["comparison"] = comparison(tc.book, r, tc.format, c.row)
		c.row["source"] = "torrent"
		for _, lang := range []string{"fr", "en", "it", "es", "pt"} {
			card := (offerView{lang: lang}).card(c.row)
			s := str(card, "match") + " " + str(card, "comparison")
			if strings.Contains(s, "{n}") || tc.confirmed && strings.Contains(s, "Tome à vérifier") || lang == "fr" && !strings.Contains(s, tc.variant) {
				t.Error(lang, s)
			}
		}
	}
	for _, bad := range []string{
		"Cycle de l'Héritage T02 Eragon Christopher Paolini FR MP3 LIESKEY",
		"Autre cycle T01 Eragon Christopher Paolini FR MP3 LIESKEY",
		"Cycle de l'Héritage T01 Eragon C Paolini FR MP3 LIESKEY",
		"Cycle de l'Héritage T01 Eragon Christopher Paolini FR MP3 extrait LIESKEY",
		"Cycle de l'Héritage T01 Eragon Christopher Paolini FR MP3 T02 LIESKEY",
		"Eragon La suite Christopher Paolini FR MP3 LIESKEY",
		"Eragon Christopher Paolini FR MP3 LIESKEY EPUB",
	} {
		if _, why := manualCandidate(combine(b, M{"seriesName": "L’Héritage", "seriesNumber": "1"}), releaseFixture(bad), "audio", "", "fr", false); why == "" {
			t.Error(bad)
		}
	}
}

func TestTorrentResultIdentity(t *testing.T) {
	a := testApp(t)
	hash := strings.Repeat("a", 40)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/v1/search" {
			t.Error("requête inattendue")
			w.WriteHeader(403)
			return
		}
		fmt.Fprint(w, "[")
		for i, h := range []string{hash, strings.ToUpper(hash), strings.Repeat("b", 40), "", "", strings.Repeat("0", 40)} {
			if i > 0 {
				fmt.Fprint(w, ",")
			}
			fmt.Fprintf(w, `{"protocol":"torrent","title":"Eragon Christopher Paolini FR EPUB","downloadUrl":"https://test.invalid/%d","seeders":%d,"infoHash":"%s"}`, i, i+2, h)
		}
		fmt.Fprint(w, "]")
	}))
	defer server.Close()
	call(t, a, "Admin", "services/prowlarr", M{"url": server.URL, "enabled": true, "key": "index"}, 200)
	b := M{"id": "sample-eragon", "title": "Eragon", "author": "Christopher Paolini", "formats": []string{"book"}, "language": "Français", "preferred": "book"}
	if err := a.saveBooks(t.Context(), []M{b}); err != nil {
		t.Fatal(err)
	}
	res := call(t, a, "Admin", "suggestions", M{"id": b["id"], "format": "book", "view": "cards"}, 200)
	rows := asList(res["rows"])
	if len(rows) != 5 || strings.Contains(encoded(res), hash) || strings.Contains(encoded(res), "test.invalid") {
		t.Fatal("dédoublonnage des cartes", len(rows))
	}
	for _, e := range rows {
		row := obj(e)
		if number(row["seeds"]) == 2 || !yes(row["strongMatch"]) || row["match"] != "Correspondance fiable" {
			t.Fatal(row["seeds"], row["match"])
		}
	}
}

func TestTorrentIdentityEvidence(t *testing.T) {
	h := strings.Repeat("a", 40)
	v2 := h + strings.Repeat("b", 24)
	magnet := "magnet:?xt=urn:btih:" + h + "&xt=urn:btmh:1220" + v2
	for _, item := range []struct {
		r    M
		want string
	}{
		{M{"source": "torrent", "url": magnet}, h},
		{M{"source": "torrent", "url": "magnet:?xt=urn:btmh:1220" + v2}, v2},
		{M{"source": "torrent", "url": magnet, "infoHash": strings.Repeat("c", 40)}, ""},
		{M{"source": "torrent", "infoHash": "abc"}, ""},
		{M{"source": "torrent", "infoHash": strings.Repeat("0", 40)}, ""},
		{M{"source": "usenet", "infoHash": h}, ""},
	} {
		if got := torrentIdentity(item.r); got != item.want {
			t.Error("identité", got)
		}
	}
	row := M{"source": "torrent", "infoHash": h}
	options := []proposedOffer{
		{row: M{"seeds": 300}, ticket: ticket{data: row, distant: true, direct: true}},
		{row: M{"seeds": 1}, ticket: ticket{data: row, direct: false}},
		{row: M{"seeds": 900, "otherFormat": true}, ticket: ticket{data: row, direct: true}},
	}
	distinct := distinctOffers(options)
	if len(distinct) != 1 || distinct[0].ticket.direct || number(distinct[0].row["seeds"]) != 1 {
		t.Fatal("fusion de droits ou de métadonnées")
	}
}

func TestTorrentCardEvidenceLanguages(t *testing.T) {
	for _, lang := range []string{"fr", "en", "es", "it", "pt"} {
		v := offerView{lang: lang}
		label := v.comparison(M{"title": "Nuit T02", "author": "Jean Soleil", "year": "2020"}, releaseFixture("Nuit T02 Jean Soleil FR 2020 EPUB"), "book", nil)
		card := v.card(M{"source": "torrent", "comparison": label, "reliable": false, "editionHint": "Édition limitée"})
		body := str(card, "comparison") + " " + str(card, "match") + " " + v.message(map[string]int{"chapter": 2, "derivative": 1}, false)
		if !strings.Contains(body, "2020") || strings.Contains(body, "{n}") || lang != "fr" && strings.Contains(body, "retrouvé") {
			t.Fatal(lang, body)
		}
	}
}
