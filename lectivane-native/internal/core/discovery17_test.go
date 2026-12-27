package core

import (
	"bytes"
	"database/sql"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"strings"
	"testing"
)

func TestBNFRealCreditsAndRelease(t *testing.T) {
	raw := `<searchRetrieveResponse><records><record><recordIdentifier>ark:/12148/cb488007199</recordIdentifier><recordData><dc><title>Les nouveaux voisins</title><creator>Douglas, Claire (Auteur du texte)</creator><creator>Souillac, Anna (Traducteur)</creator><type>texte imprimé</type><identifier>ISBN 9782749965123</identifier><date>2026</date><language>fre</language></dc></recordData></record></records></searchRetrieveResponse>`
	rows, err := bnfBooks([]byte(raw), "any")
	if err != nil || len(rows) != 1 {
		t.Fatal(err, rows)
	}
	b := rows[0]
	if b["author"] != "Claire Douglas" || b["translator"] != "Anna Souillac" {
		t.Fatal(b)
	}
	title := "Les.Nouveaux.Voisins.Claire.Douglas.2026.FR.[EPUB]-G11"
	for _, book := range []M{b, {"title": `Les Nouveaux Voisins - "Tout simplement brillant !" Andrea Mara, l'autrice du bestseller Toutes ses fautes - Thriller domestique - Nouveauté 2026`, "author": "Claire Douglas"}} {
		c, ok := assess(book, M{"title": title, "source": "torrent", "provider": "prowlarr", "seeds": 182}, "book", "", "fr")
		if !ok || !c.strict || c.row["language"] != "fr" {
			t.Errorf("fichier écarté %v", c)
		}
		for _, wrong := range []string{"Anna.Souillac", "Marc.Douglas", "Claire.Douglas.Tome.2", "Claire.Douglas.Extrait"} {
			if c, ok := assess(book, M{"title": strings.Replace(title, "Claire.Douglas", wrong, 1), "source": "torrent"}, "book", "", "fr"); ok && c.strict {
				t.Errorf("faux positif %s", wrong)
			}
		}
	}
	a := testApp(t)
	err = a.write(t.Context(), func(tx *sql.Tx) error {
		if e := saveBooks(tx, []M{combine(b, M{"author": "Claire (Auteur du texte) Douglas, Anna (Traducteur) Souillac"})}); e != nil {
			return e
		}
		if e := saveBooks(tx, []M{{"id": "apple:6761878232", "title": `Les Nouveaux Voisins - "Tout simplement brillant !" Andrea Mara, l'autrice du bestseller Toutes ses fautes`, "author": "Claire Douglas"}}); e != nil {
			return e
		}
		return repairDiscoveryMetadata(tx)
	})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := a.book(t.Context(), str(b, "id"))
	if err != nil || saved["author"] != "Claire Douglas" {
		t.Fatal(err, saved)
	}
	apple, err := a.book(t.Context(), "apple:6761878232")
	if err != nil || apple["title"] != "Les Nouveaux Voisins" || workKey(apple) != workKey(saved) {
		t.Fatal(err, apple, saved)
	}
	for _, title := range []string{"Dune - Tome 2", "Dune - Le Messie de Dune", `Dune Tome 2 - « Très bien » Nouveauté 2026`} {
		if shape(M{"id": "apple:1", "title": title})["title"] != title {
			t.Fatal("titre tronqué", title)
		}
	}
}
func testPoster(t *testing.T, w, h, n int) []byte {
	t.Helper()
	var buf bytes.Buffer
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range w {
		for j := range h {
			im.SetRGBA(i, j, color.RGBA{R: uint8(n * 20), G: 65, B: 90, A: 255})
		}
	}
	if e := jpeg.Encode(&buf, im, nil); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}
func TestOpenverseFiveLandscapesAndCache(t *testing.T) {
	a := &App{Store: startDB(t), runtimeState: newRuntime()}
	ctx := t.Context()
	if e := a.saveBooks(ctx, defs.Catalogue); e != nil {
		t.Fatal(e)
	}
	if e := a.exec(ctx, "UPDATE highlight_feed SET enabled=1,auto_art=1,source='local',max_titles=5"); e != nil {
		t.Fatal(e)
	}
	n := 0
	a.client.Transport = artTransport(func(r *http.Request) (*http.Response, error) {
		n++
		if !strings.Contains(r.URL.Query().Get("q"), "Autrice") || r.URL.Host != "api.openverse.org" || r.URL.Query().Get("license") != "cc0,pdm" {
			t.Errorf("unexpected query %s", r.URL)
		}
		row := M{"title": "Vue sur la mer", "width": 1600, "height": 700, "license": "cc0", "creator": "Anna", "url": fmt.Sprintf("https://images.example.org/%d", n), "foreign_landing_url": "https://photo.example.org/page"}
		return artReply([]byte(encoded(M{"results": []M{combine(row, M{"title": "Book cover"}), combine(row, M{"mature": true}), row}}))), nil
	})
	photos := 0
	a.artClient.Transport = artTransport(func(*http.Request) (*http.Response, error) {
		photos++
		return artReply(testPoster(t, 1600, 700, photos)), nil
	})
	a.cfg.Offline = false
	a.refreshAutomaticArt(ctx)
	if n != 0 || photos != 0 {
		t.Fatal("local originals must not trigger image search")
	}
	if e := a.put(ctx, "applebooks", M{"enabled": true}); e != nil {
		t.Fatal(e)
	}
	var items []M
	for i := range 5 {
		items = append(items, shape(M{"id": fmt.Sprint("apple:", i), "title": fmt.Sprint("Titre ", i), "author": "Autrice", "formats": []string{"book"}, "language": "Français"}))
	}
	cfg, ok := rankingChoice("applebooks", "sales")
	if !ok {
		t.Fatal("no apple books chart")
	}
	if err := a.write(ctx, func(tx *sql.Tx) error { return storeChart(tx, cfg.Feeds[0], items) }); err != nil {
		t.Fatal(err)
	}
	if err := a.exec(ctx, "UPDATE highlight_feed SET source='sales',provider='applebooks'"); err != nil {
		t.Fatal(err)
	}
	a.refreshAutomaticArt(ctx)
	a.refreshAutomaticArt(ctx)
	out := a.highlights(ctx, user{})
	if n != 5 || photos != 5 || len(asList(out["automatic"])) != 5 {
		t.Fatal(n, photos, len(asList(out["automatic"])))
	}
	var pic []byte
	if err := a.db.QueryRow("SELECT picture FROM automatic_art LIMIT 1").Scan(&pic); err != nil {
		t.Fatal(err)
	}
	if _, err := backgroundType(pic); err != nil {
		t.Fatal(err)
	}
}
func TestOpenverseCooldown(t *testing.T) {
	a := &App{Store: startDB(t), runtimeState: newRuntime()}
	n := 0
	a.client.Transport = artTransport(func(*http.Request) (*http.Response, error) {
		n++
		r := artReply(nil)
		r.StatusCode = 429
		r.Header.Set("Retry-After", "3600")
		return r, nil
	})
	for _, q := range []string{"Dune", "Le Petit Prince"} {
		if _, err := a.openPictures(t.Context(), q, false); err != verseLimited {
			t.Fatal(err)
		}
	}
	if n != 1 || a.openRetry(t.Context()) < now()+3500000 {
		t.Fatal(n)
	}
}
func TestJacketEditionOnly(t *testing.T) {
	a := &App{Store: startDB(t), runtimeState: newRuntime()}
	ctx := t.Context()
	for _, p := range []string{"openlibrary", "bnf", "applebooks", "google", "hardcover"} {
		if e := a.put(ctx, p, M{"enabled": p == "hardcover"}); e != nil {
			t.Fatal(e)
		}
	}
	a.cfg.Offline = false
	a.client.Transport = artTransport(func(*http.Request) (*http.Response, error) {
		return artReply([]byte(`{"data":{"editions":[{"isbn_13":"9782749965895","image":{"url":"https://assets.hardcover.app/wrong.jpg"}},{"isbn_13":"9782749965123","image":{"url":"https://assets.hardcover.app/right.jpg"}}]}}`)), nil
	})
	n := 0
	a.artClient.Transport = artTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/right.jpg" {
			t.Fatal("mauvaise édition")
		}
		n++
		return artReply(testPoster(t, 350, 525, 1)), nil
	})
	id := "9782749965123"
	b := M{"isbn": id, "formats": []string{"book", "audio"}}
	for range 2 {
		if len(a.jacketData(ctx, b, id, "book", true)) == 0 {
			t.Fatal("pas de couverture")
		}
	}
	if n != 1 || jacketISBN(b, "audio") != "" || validISBN("9782749965122") {
		t.Fatal(n)
	}
}
func TestIllustratedChartAndRequestCategory(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	if e := a.put(ctx, "applebooks", M{"enabled": true}); e != nil {
		t.Fatal(e)
	}
	list := []M{}
	for i := range 32 {
		genre := "Manga"
		if i == 30 {
			genre = "Roman graphique"
		}
		if i == 31 {
			genre = "BD et mangas"
		}
		list = append(list, shape(M{"id": fmt.Sprint("apple:", i), "title": fmt.Sprint("TEST ", i), "author": "A", "genre": genre, "formats": []string{"book"}, "language": "Français"}))
	}
	if err := a.write(ctx, func(tx *sql.Tx) error { return storeChart(tx, "illustrated", list) }); err != nil {
		t.Fatal(err)
	}
	if e := a.exec(ctx, `INSERT INTO requests(id,user_id,book_id,format,status,created,updated,category) VALUES(1,2,'apple:31','book','pending',?,1,'manga')`, now()); e != nil {
		t.Fatal(e)
	}
	d := obj(call(t, a, "Alice", "state", nil, 200)["discovery"])
	for kind, count := range map[string]int{"manga": 24, "bd": 1} {
		items := obj(obj(obj(d["special"])[kind])["trending"])
		if n := len(asList(items["rows"])); n != count {
			t.Error(kind, n)
		}
	}
	req := asList(obj(d["rows"])["requested"])
	if len(req) != 1 || obj(req[0])["category"] != "manga" {
		t.Fatal(req)
	}
}
