package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
)

func testApp(t *testing.T) *App {
	t.Helper()
	s := startDB(t)
	app, e := Start(t.Context(), s, Config{Offline: true, Proxy: random(), Version: "test", Downloads: t.TempDir()}, fstest.MapFS{"index.html": {Data: []byte("Lectivane")}})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(app.Close)
	return app
}

// Tests may switch from offline checks to a simulated service. Stop the
// background workers before changing the configuration they read on each tick.
func enableMockRequests(a *App) {
	a.cancel()
	a.wg.Wait()
	a.cfg.Offline = false
}

func call(t *testing.T, a *App, name, op string, b M, want int) M {
	t.Helper()
	return callWithAuth(t, a, name, "", op, b, want)
}
func callWithAuth(t *testing.T, a *App, name, key, op string, b M, want int) M {
	t.Helper()
	method := "GET"
	if b != nil {
		method = "POST"
	}
	r := httptest.NewRequest(method, "/api/"+op, strings.NewReader(encoded(b)))
	w := httptest.NewRecorder()
	r.Header.Set("X-Lectivane", "1")
	r.Header.Set("Content-Type", "application/json")
	if key != "" {
		r.AddCookie(&http.Cookie{Name: cookie, Value: key})
	} else if name != "" {
		r.Header.Set("X-Lectivane-Proxy", a.cfg.Proxy)
		r.Header.Set("X-Lectivane-User", name)
	}
	a.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s => %d (attendu %d), %s", method, op, w.Code, want, limit(w.Body.String(), 180))
	}
	var out M
	if json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Fatalf("JSON invalide pour %s", op)
	}
	return out
}
func waitFor(t *testing.T, fn func() bool) {
	t.Helper()
	end := time.Now().Add(10 * time.Second)
	for time.Now().Before(end) {
		if fn() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("délai dépassé")
}
func TestHTTPReaders(t *testing.T) {
	a := testApp(t)
	g := call(t, a, "", "state?lang=fr", nil, 200)
	if g["user"] != nil || g["services"] != nil || len(asList(g["catalogue"])) != len(defs.Catalogue) || len(asList(obj(g["discovery"])["layout"])) != 7 {
		t.Fatal("accueil public")
	}
	call(t, a, "", "requests", M{"id": "dune", "format": "book"}, 401)
	call(t, a, "Alice", "services/torrent", M{}, 403)
	call(t, a, "Admin", "policies/2", M{"book": "request", "audio": "deny", "daily": "1"}, 200)
	call(t, a, "Alice", "profile", M{"displayName": "Alicia", "format": "audio", "color": "ocean", "theme": "dark", "language": "fr"}, 403)
	call(t, a, "Alice", "profile", M{"displayName": "Alicia", "format": "book", "color": "ocean", "theme": "dark", "language": "fr"}, 200)
	call(t, a, "Alice", "discovery/preferences", M{"layout": defs.Layout}, 200)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "audio"}, 403)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	call(t, a, "Bob", "requests", M{"id": "dune", "format": "book"}, 409)
	call(t, a, "Alice", "requests", M{"id": "moby", "format": "book"}, 429)
	call(t, a, "Bob", "requests/1/approve", M{}, 403)
	call(t, a, "Admin", "requests/1/approve", M{}, 200)
	call(t, a, "Admin", "requests/1/complete", M{}, 200)
	s := call(t, a, "Alice", "state", nil, 200)
	if obj(s["profile"])["format"] != "book" || obj(s["profile"])["displayName"] != "Alicia" || len(asList(s["requests"])) != 1 {
		t.Fatal("profil ou demandes")
	}
	bob := call(t, a, "Bob", "state", nil, 200)
	if bob["services"] != nil || bob["users"] != nil || len(asList(bob["requests"])) != 0 || len(asList(bob["library"])) != 1 {
		t.Fatal("isolation des comptes")
	}
	call(t, a, "Bob", "requests", M{"id": "dune", "format": "book"}, 409)
	if call(t, a, "Bob", "state?libraryVersion="+str(bob, "libraryVersion"), nil, 200)["library"] != nil {
		t.Fatal("cache")
	}
}
func TestOPDSPaginationAndRollback(t *testing.T) {
	a := testApp(t)
	var denied atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pw, ok := r.BasicAuth()
		if !ok || user != "svc" || pw != "secretOPDS" || denied.Load() {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/api/v1/opds/catalog":
			fmt.Fprint(w, `<feed xmlns="http://www.w3.org/2005/Atom" xmlns:dc="urn:dc"><link rel="next" href="/suite"/><entry><id>urn:booklore:book:44</id><title>Le Phare</title><author><name>Test</name></author><dc:language>fr</dc:language><link rel="http://opds-spec.org/image" href="/cover?key=private"/><link rel="http://opds-spec.org/acquisition" type="application/epub+zip"/></entry><entry><title> </title></entry></feed>`)
		case "/suite":
			fmt.Fprint(w, `<feed><entry><id>urn:booklore:book:55</id><title>Lune</title><link rel="http://opds-spec.org/acquisition" type="audio/mp4"/></entry></feed>`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c := M{"enabled": true, "url": strings.TrimPrefix(srv.URL, "http://"), "username": "svc", "password": "secretOPDS", "public": "livres.exemple.fr"}
	call(t, a, "Admin", "test/library/grimmory", c, 200)
	call(t, a, "Admin", "services/grimmory", c, 200)
	if number(call(t, a, "Admin", "sync/grimmory", M{}, 200)["count"]) != 2 {
		t.Fatal("pagination")
	}
	s := call(t, a, "Alice", "state", nil, 200)
	lib := asList(s["library"])
	if len(lib) != 2 || obj(lib[1])["readerPath"] != "book/44" || obj(lib[0])["format"] != "audio" || strings.Contains(encoded(s), "private") || strings.Contains(encoded(s), "secretOPDS") {
		t.Fatal("inventaire privé")
	}
	admin := call(t, a, "Admin", "state", nil, 200)
	if strings.Contains(encoded(admin), "secretOPDS") || len(asList(admin["services"])) != len(defs.Services) {
		t.Fatal("champs secrets")
	}
	v := str(s, "libraryVersion")
	call(t, a, "Admin", "sync/grimmory", M{}, 200)
	if call(t, a, "Alice", "state?libraryVersion="+v, nil, 200)["library"] != nil {
		t.Fatal("révision d’un inventaire inchangé")
	}
	denied.Store(true)
	msg := call(t, a, "Admin", "sync/grimmory", M{}, 502)
	if !strings.Contains(str(msg, "error"), "401") || len(asList(call(t, a, "Bob", "state", nil, 200)["library"])) != 2 {
		t.Fatal("dernière copie valide perdue")
	}
	c["url"] = "autre.exemple.fr"
	delete(c, "password")
	call(t, a, "Admin", "services/grimmory", c, 400)
}
func TestProwlarrAndQBittorrent(t *testing.T) {
	a := testApp(t)
	key := "qbt_" + strings.Repeat("X", 28)
	var sent atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/search" {
			if r.Header.Get("X-Api-Key") != "indexSecret" || r.URL.Query().Get("categories") != "7000" {
				w.WriteHeader(403)
				return
			}
			fmt.Fprint(w, `[{"protocol":"torrent","title":"Frank Herbert Dune 2 FR EPUB","seeders":90,"downloadUrl":"https://index.invalid/wrong"},{"protocol":"torrent","title":"Frank Herbert Dune FR EPUB","seeders":4,"infoHash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","downloadUrl":"https://index.invalid/right"},{"protocol":"torrent","title":"Frank Herbert Dune Portuguese epub","seeders":80,"downloadUrl":"https://index.invalid/pt"}]`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/api/v2/app/version":
			fmt.Fprint(w, "v5.2.0")
		case "/api/v2/torrents/add":
			if r.FormValue("urls") != "https://index.invalid/right" || r.FormValue("tags") != "lectivane" {
				w.WriteHeader(400)
				return
			}
			sent.Add(1)
			fmt.Fprint(w, "Ok.")
		case "/api/v2/torrents/info":
			if sent.Load() == 0 {
				send(w, 200, []M{})
				return
			}
			send(w, 200, []M{{"hash": strings.Repeat("a", 40), "tags": "lectivane", "name": "Dune.epub", "added_on": now() / 1000, "state": "uploading", "progress": 1, "completed": 1234, "content_path": "/incoming/test.epub"}})
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c := M{"enabled": true, "url": srv.URL, "auth": "token", "token": key}
	call(t, a, "Admin", "test/torrent", c, 200)
	call(t, a, "Admin", "services/torrent", c, 200)
	call(t, a, "Admin", "services/prowlarr", M{"enabled": true, "url": srv.URL, "key": "indexSecret"}, 200)
	call(t, a, "Alice", "discovery/preferences", M{"language": "fr"}, 200)
	result := call(t, a, "Alice", "suggestions", M{"id": "dune", "format": "book"}, 200)
	rows := asList(result["rows"])
	if len(rows) != 1 || strings.Contains(encoded(result), "index.invalid") || obj(rows[0])["match"] != "Titre et auteur" {
		t.Fatalf("suggestions %v", rows)
	}
	choice := M{"ticket": obj(rows[0])["ticket"]}
	call(t, a, "Bob", "select", choice, 400)
	call(t, a, "Alice", "select", choice, 200)
	call(t, a, "Alice", "select", choice, 400)
	if sent.Load() != 0 {
		t.Fatal("transfert avant approbation")
	}
	call(t, a, "Admin", "requests/1/approve", M{"proposal": true}, 200)
	waitFor(t, func() bool { a.wake(); r, _ := a.requestRow(t.Context(), 1); return r["status"] == "done" })
	if sent.Load() != 1 {
		t.Fatal("double transfert")
	}
}
func TestAutoSelectAndFolder(t *testing.T) {
	a := testApp(t)
	drop := t.TempDir()
	t.Setenv("GRIMMORY_DROP_DIR", drop)
	t.Setenv("WEB_HOSTS", "127.0.0.1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		fmt.Fprint(w, "%PDF-1.6 test document")
	}))
	defer srv.Close()
	b := shape(M{"id": "test:first", "title": "Un seul livre", "author": "Test", "formats": []string{"book"}, "release": M{"name": "Livre PDF", "format": "book", "language": "fr", "source": "web", "ext": "pdf", "url": srv.URL + "/book.pdf"}})
	if e := a.saveBooks(t.Context(), []M{b}); e != nil {
		t.Fatal(e)
	}
	call(t, a, "Admin", "imports/grimmory", M{"enabled": true, "mode": "folder", "formats": []string{"book"}}, 200)
	call(t, a, "Admin", "policies/2", M{"book": "auto", "audio": "deny"}, 200)
	call(t, a, "Alice", "requests", M{"id": b["id"], "format": "book"}, 200)
	waitFor(t, func() bool {
		a.wake()
		var status string
		_ = a.db.QueryRow("SELECT status FROM imports WHERE request_id=1 AND target='grimmory'").Scan(&status)
		if status == "failed" {
			var msg string
			_ = a.db.QueryRow("SELECT error FROM imports WHERE request_id=1").Scan(&msg)
			t.Fatal(msg)
		}
		if r, err := a.requestRow(t.Context(), 1); err == nil && (r["status"] == "failed" || r["phase"] == "review") {
			t.Fatal(r["status"], r["error"], r["phase"])
		}
		return status == "delivered"
	})
	files, _ := os.ReadDir(drop)
	if len(files) != 1 {
		t.Fatal("nombre de copies")
	}
	call(t, a, "Admin", "imports/grimmory", M{"request": 1}, 409)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/requests/1/file", nil)
	if a.serveDownload(w, req, user{ID: 3}, 1) == nil {
		t.Fatal("fichier accessible à un autre compte")
	}
	if e := a.serveDownload(w, req, user{ID: 2}, 1); e != nil || !strings.HasPrefix(w.Body.String(), "%PDF-") {
		t.Fatal("fichier non reçu", e)
	}
	r, _ := a.requestRow(t.Context(), 1)
	if e := os.WriteFile(filepath.Join(a.cfg.Downloads, str(r, "filename")), []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := a.verified(t.Context(), r); e == nil {
		t.Fatal("fichier modifié accepté")
	}
}
func TestMigrationPreservesOriginal(t *testing.T) {
	s := sqliteFixture(t)
	ctx := t.Context()
	if e := s.exec(ctx, "INSERT INTO sessions VALUES('test',1,1234567);INSERT INTO library VALUES('local','dune','book')"); e != nil {
		t.Fatal(e)
	}
	var name, source string
	var n int
	if e := s.db.QueryRow("PRAGMA database_list").Scan(&n, &name, &source); e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	if e := Migrate(ctx, source, dir); e != nil {
		t.Fatal(e)
	}
	if Migrate(ctx, source, dir) == nil {
		t.Fatal("destination écrasée")
	}
	dest, e := Open(ctx, dir)
	if e != nil {
		t.Fatal(e)
	}
	defer dest.Close()
	if e = s.db.QueryRow("SELECT count(*) FROM sessions").Scan(&n); e != nil || n != 1 {
		t.Fatal("original modifié")
	}
	if e = dest.db.QueryRow("SELECT count(*) FROM sessions").Scan(&n); e != nil || n != 0 {
		t.Fatal("session copiée")
	}
	if e = dest.db.QueryRow("SELECT count(*) FROM library").Scan(&n); e != nil || n != 1 {
		t.Fatal("inventaire perdu")
	}
}
func TestUploadAPI(t *testing.T) {
	a := testApp(t)
	var uploads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login":
			fmt.Fprint(w, `{"data":{"accessToken":"fake"}}`)
		case "/api/v1/libraries":
			fmt.Fprint(w, `[{"name":"Romans","id":9,"paths":[{"id":4,"path":"/romans"}]}]`)
		case "/api/v1/files/upload", "/api/v1/libraries/9/upload":
			f, _, err := r.FormFile("file")
			if err != nil {
				w.WriteHeader(400)
				return
			}
			defer f.Close()
			data, _ := io.ReadAll(f)
			if string(data) != "example" {
				w.WriteHeader(400)
				return
			}
			uploads.Add(1)
			if r.Header.Get("X-Api-Key") == "bok_key" && r.URL.Query().Get("folderId") == "4" {
				w.WriteHeader(201)
				fmt.Fprint(w, `{"bookId":19}`)
				return
			}
			if r.Header.Get("Authorization") == "Bearer fake" && r.URL.Query().Get("pathId") == "4" && r.URL.Query().Get("libraryId") == "9" {
				w.WriteHeader(204)
				return
			}
			w.WriteHeader(403)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	for _, id := range []string{"grimmory", "bookorbit"} {
		c := M{"mode": "upload", "enabled": true, "url": srv.URL, "formats": []string{"book"}, "username": "login", "password": "bok_key", "test": true}
		resp := call(t, a, "Admin", "imports/"+id, c, 200)
		paths := asList(resp["paths"])
		if len(paths) != 1 {
			t.Fatal("pas de dossier")
		}
		c["libraryId"] = obj(paths[0])["libraryId"]
		c["pathId"] = obj(paths[0])["pathId"]
		c["test"] = false
		call(t, a, "Admin", "imports/"+id, c, 200)
		f, e := os.CreateTemp(t.TempDir(), "example-*.epub")
		if e != nil {
			t.Fatal(e)
		}
		_, _ = io.WriteString(f, "example")
		_, _ = f.Seek(0, 0)
		_, e = a.upload(context.Background(), id, a.config("send"+id), f, "example.epub")
		_ = f.Close()
		if e != nil {
			t.Fatal(e)
		}
	}
	if uploads.Load() != 2 {
		t.Fatal("imports non confirmés")
	}
}
