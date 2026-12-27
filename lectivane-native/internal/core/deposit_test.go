package core

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func uploadFixture(t *testing.T, a *App, who, name string, buf []byte, want int) M {
	t.Helper()
	r := httptest.NewRequest("POST", "/api/deposits/upload", bytes.NewReader(buf))
	r.Header.Set("X-Lectivane", "1")
	r.Header.Set("Content-Type", "application/octet-stream")
	r.Header.Set("X-File-Name", url.PathEscape(name))
	if who != "" {
		r.Header.Set("X-Lectivane-Proxy", a.cfg.Proxy)
		r.Header.Set("X-Lectivane-User", who)
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	var out M
	if w.Code != want || json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Fatalf("dépôt %s %s => %d, attendu %d: %s", who, name, w.Code, want, limit(w.Body.String(), 220))
	}
	return out
}
func fixtureArchive(t *testing.T, epub bool) []byte {
	t.Helper()
	var buf, pic bytes.Buffer
	if e := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 180, 270))); e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(&buf)
	write := func(name, content string) {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if epub {
		write("mimetype", "application/epub+zip")
		write("META-INF/container.xml", `<container><rootfiles><rootfile full-path="OPS/package.opf"/></rootfiles></container>`)
		write("OPS/package.opf", `<package><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>La plage</dc:title><dc:creator>Camille Martin</dc:creator><dc:language>fr</dc:language><dc:identifier>urn:isbn:9782070368228</dc:identifier></metadata><manifest><item id="cover" href="cover.png" media-type="image/png" properties="cover-image"/><item href="chapter.xhtml" media-type="application/xhtml+xml"/></manifest></package>`)
		write("OPS/chapter.xhtml", "<html><body>Bonjour</body></html>")
		write("OPS/cover.png", pic.String())
	} else {
		write("ComicInfo.xml", "<ComicInfo><Series>Les marins</Series><Number>7</Number><Title>Tempête</Title><Writer>Camille Martin</Writer><Manga>Yes</Manga><Summary>Une aventure en mer.</Summary></ComicInfo>")
		write("001.png", pic.String())
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}
func TestDepositRightsAndPrivacy(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	file := fixtureArchive(t, true)
	grant := M{"user": 4, "extensions": []string{"epub"}}
	call(t, a, "Alice", "deposits/grant", grant, 403)
	call(t, a, "Local", "deposits/grant", grant, 403)
	call(t, a, "Admin", "deposits/grant", M{"user": 4, "extensions": []string{"exe"}}, 400)
	uploadFixture(t, a, "", "roman.epub", file, 401)
	uploadFixture(t, a, "Alice", "roman.epub", file, 403)
	call(t, a, "Admin", "deposits/grant", grant, 200)
	uploadFixture(t, a, "Local", "essai.pdf", file, 403)
	uploadFixture(t, a, "Local", "roman.epub", fixtureArchive(t, false), 400)
	if e := a.saveBooks(ctx, []M{shape(M{"id": "gb:abc", "title": "La plage", "author": "Camille Martin", "language": "fr", "preferred": "book", "isbn": "9782070368228", "year": "2024", "description": "Une île paisible.", "provider": "Google Books"})}); e != nil {
		t.Fatal(e)
	}
	draft := uploadFixture(t, a, "Local", "À lire.epub", file, 200)
	if !yes(draft["embedded"]) || obj(draft["book"])["year"] != "2024" || obj(draft["book"])["description"] != "Une île paisible." {
		t.Fatal(draft)
	}
	uploadFixture(t, a, "Local", "encore.epub", file, 409)
	check := func(who, id string, want int) {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/deposits/cover/"+id, nil)
		r.Header.Set("X-Lectivane-Proxy", a.cfg.Proxy)
		r.Header.Set("X-Lectivane-User", who)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != want || want == 200 && !bytes.HasPrefix(w.Body.Bytes(), []byte{0xff, 0xd8}) {
			t.Fatal(w.Code)
		}
	}
	token := str(draft, "token")
	check("Local", token, 200)
	check("Bob", token, 404)
	check("Admin", token, 404)
	post := M{"token": token, "book": draft["book"], "kind": "book", "cover": "embedded"}
	call(t, a, "Admin", "deposits/confirm", post, 404)
	call(t, a, "Local", "deposits/confirm", combine(post, M{"kind": "audio"}), 403)
	call(t, a, "Local", "deposits/confirm", combine(post, M{"cover": "https://example.org/a.jpg"}), 400)
	call(t, a, "Admin", "deposits/grant", M{"user": 4, "extensions": []string{}}, 200)
	call(t, a, "Local", "deposits/confirm", post, 404)
	check("Local", token, 404)
	a.maintainDeposits(ctx)
	if files, e := os.ReadDir(a.cfg.Downloads); e != nil || len(files) > 0 {
		t.Fatal(files, e)
	}
	call(t, a, "Admin", "deposits/grant", M{"user": 2, "extensions": []string{"epub", "cbz"}}, 200)
	d := uploadFixture(t, a, "Alice", "roman.epub", file, 200)
	post["token"] = d["token"]
	pub := call(t, a, "Alice", "deposits/confirm", post, 200)
	check("Admin", str(pub, "id"), 200)
	call(t, a, "Alice", "deposits/confirm", post, 404)
	uploadFixture(t, a, "Admin", "autre nom.epub", file, 409)
	local, err := a.localCopies(ctx)
	if err != nil || !local["book:"+str(pub, "id")] {
		t.Fatal(local, err)
	}
	if n := len(asList(call(t, a, "Alice", "state", nil, 200)["requests"])); n != 0 {
		t.Fatal("dépôt compté comme une demande", n)
	}
	fields := call(t, a, "Alice", "library/files?origin=local&format=book&id="+str(pub, "id"), nil, 200)
	if len(asList(fields["files"])) != 1 {
		t.Fatal(fields)
	}
	d = uploadFixture(t, a, "Alice", "dessins.cbz", fixtureArchive(t, false), 200)
	if d["kind"] != "manga" || obj(d["book"])["seriesNumber"] != "7" || !yes(d["embedded"]) {
		t.Fatal(d)
	}
	call(t, a, "Alice", "deposits/confirm", M{"token": d["token"], "book": d["book"], "kind": "book"}, 403)
	result := call(t, a, "Alice", "deposits/confirm", M{"token": d["token"], "book": d["book"], "kind": "manga"}, 200)
	b, e := a.book(ctx, str(result, "id"))
	if e != nil || b["archiveShelf"] != "manga" {
		t.Fatal(e, b)
	}
}
func TestDepositDistribution(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	left := registerMock(t, a, "Alice", mockReadingServer(t, "a").URL, "a", 2, true)
	right := registerMock(t, a, "Bob", mockReadingServer(t, "b").URL, "b", 3, true)
	a.cancel()
	a.wg.Wait()
	folder := t.TempDir()
	for who, target := range map[string]string{"Alice": left, "Bob": right} {
		t.Setenv(strings.ToUpper(strings.ReplaceAll(target, "-", "_"))+"_DROP_DIR", folder)
		call(t, a, who, "community/receive", M{"id": target, "decisions": M{"book": "ask"}, "ownOnly": false, "config": M{"mode": "folder", "template": "{titre}"}}, 200)
	}
	if e := a.exec(ctx, "DELETE FROM library WHERE origin=?", left); e != nil {
		t.Fatal(e)
	}
	if e := a.exec(ctx, "INSERT INTO recipients(user_id,address,automatic) VALUES(1,'dev@example.org',1)"); e != nil {
		t.Fatal(e)
	}
	file := []byte("%PDF-1.6\n/Title(Le phare) /Author(Test)\n%%EOF\n")
	d := uploadFixture(t, a, "Admin", "le-phare.pdf", file, 200)
	if obj(d["book"])["title"] != "Le phare" {
		t.Fatal(d)
	}
	var n int
	if e := a.db.QueryRow("SELECT count(*) FROM imports").Scan(&n); e != nil || n != 0 {
		t.Fatal(e, n)
	}
	p := M{"token": d["token"], "book": d["book"], "kind": "book"}
	res := call(t, a, "Admin", "deposits/confirm", p, 200)
	if str(res, "id") == "" || yes(res["pending"]) {
		t.Fatal(res)
	}
	check := func() {
		t.Helper()
		rows, e := a.query(ctx, "SELECT target,status FROM imports ORDER BY target")
		states := map[string]any{}
		for _, row := range rows {
			states[str(row, "target")] = row["status"]
		}
		if e != nil || len(rows) != 2 || states[left] != "offered" || states[right] != "present" {
			t.Fatal(e, rows)
		}
	}
	check()
	a.maintainDeposits(ctx)
	check()
	selection := asList(obj(call(t, a, "Alice", "state", nil, 200)["community"])["deliveries"])
	if len(selection) != 1 || obj(selection[0])["status"] != "offered" {
		t.Fatal(selection)
	}
	var quota int
	if e := a.db.QueryRow(requestsInWindow, 1, 0).Scan(&quota); e != nil || quota != 0 {
		t.Fatal(e, quota)
	}
	d2 := uploadFixture(t, a, "Admin", "v2.pdf", append(file, ' '), 200)
	p["token"] = d2["token"]
	if res = call(t, a, "Admin", "deposits/confirm", p, 200); res["duplicate"] == nil {
		t.Fatal(res)
	}
	check()
	p["also"] = obj(res["duplicate"])["reference"]
	if res = call(t, a, "Admin", "deposits/confirm", p, 200); res["id"] == nil {
		t.Fatal(res)
	}
}
func TestDepositIntegrityAndRace(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	a.cancel()
	a.wg.Wait()
	call(t, a, "Admin", "deposits/grant", M{"user": 4, "extensions": []string{"txt", "pdf"}}, 200)
	t.Setenv("MAX_FILE_MB", "1")
	uploadFixture(t, a, "Local", "grand.pdf", make([]byte, 1<<20+1), 413)
	uploadFixture(t, a, "Local", "../danger.pdf", []byte("x"), 400)
	uploadFixture(t, a, "Local", "a.pdf", []byte("abc"), 400)
	uploadFixture(t, a, "Local", "roman.txt", []byte("%PDF-1.6\n%%EOF"), 400)
	b := []byte("Le livre.")
	d := uploadFixture(t, a, "Local", "Martin - Rivages.txt", b, 200)
	if err := os.WriteFile(filepath.Join(a.cfg.Downloads, depositName(str(d, "token"), "txt")), []byte("Le livrE."), 0600); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Local", "deposits/confirm", M{"token": d["token"], "book": d["book"], "kind": "book"}, 409)
	call(t, a, "Local", "deposits/discard", M{"token": d["token"]}, 200)
	var wg sync.WaitGroup
	results := make(chan error, 2)
	start := make(chan struct{})
	for _, u := range []user{{ID: 1, Admin: 1}, {ID: 4}} {
		row := uploadFixture(t, a, map[int64]string{1: "Admin", 4: "Local"}[u.ID], "Martin - Rivages.txt", b, 200)
		wg.Go(func() {
			<-start
			_, err := a.confirmDeposit(ctx, u, M{"token": row["token"], "book": row["book"], "kind": "book"})
			results <- err
		})
	}
	close(start)
	wg.Wait()
	close(results)
	var ok int
	for e := range results {
		if e == nil {
			ok++
		} else if e != depositAlready {
			t.Error(e)
		}
	}
	if ok != 1 {
		t.Fatal(ok)
	}
}
func TestDepositCatalogue(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	a.cfg.Offline = false
	for _, p := range []string{"google", "applebooks", "bnf", "hardcover", "openlibrary"} {
		if e := a.put(t.Context(), p, M{"enabled": p == "google", "key": "fixture-only"}); e != nil {
			t.Fatal(e)
		}
	}
	var calls atomic.Int32
	a.client.Transport = artTransport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.URL.Host != "www.googleapis.com" || r.URL.Query().Get("q") != "isbn:9782070368228" || r.Method != "GET" {
			t.Error("unexpected catalogue request")
		}
		return artReply([]byte(`{"items":[{"id":"fixture","volumeInfo":{"title":"Les embruns","authors":["Lou Petit"],"publishedDate":"2024","description":"Une île paisible.","imageLinks":{"thumbnail":"https://books.google.com/books/content?id=fixture&img=1&key=secret"},"industryIdentifiers":[{"type":"ISBN_13","identifier":"9782070368228"}]}}]}`)), nil
	})
	d := uploadFixture(t, a, "Admin", "9782070368228.pdf", []byte("%PDF-1.6\n/Title(Les embruns) /Author(Lou Petit)\n%%EOF"), 200)
	choices := asList(d["choices"])
	if calls.Load() != 1 || len(choices) != 1 || number(d["selected"]) != 0 || obj(d["book"])["description"] != "Une île paisible." || strings.Contains(encoded(d), "secret") {
		t.Fatal(calls.Load(), d)
	}
	c := obj(choices[0])
	if str(c, "cover") == "" {
		t.Fatal(c)
	}
	p := M{"token": d["token"], "kind": "book", "book": d["book"], "cover": "https://books.google.com/books/content?img=1&id=wrong"}
	call(t, a, "Admin", "deposits/confirm", p, 400)
	p["cover"] = c["cover"]
	call(t, a, "Admin", "deposits/confirm", p, 200)
	b := combine(obj(d["book"]), M{"seriesNumber": "4"})
	for _, other := range []M{{"isbn": "9782221127483"}, {"seriesNumber": "5"}, {"author": "Une autre personne"}} {
		if m, _ := depositCandidate(b, combine(c, other, M{"preferred": "book"}), "book"); m != nil {
			t.Error(m)
		}
	}
}
