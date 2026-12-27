package core

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func getLibraryFile(t *testing.T, a *App, name, query string, want int) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("GET", "/api/library/file?"+query, nil)
	w := httptest.NewRecorder()
	if name != "" {
		r.Header.Set("X-Lectivane-Proxy", a.cfg.Proxy)
		r.Header.Set("X-Lectivane-User", name)
	}
	a.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("HTTP %d attendu %d %q", w.Code, want, limit(w.Body.String(), 120))
	}
	return w
}

func TestLibraryDelivery(t *testing.T) {
	a := testApp(t)
	const data = "PK\x03\x04test epub"
	var count atomic.Int32
	var redirect atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pwd, ok := r.BasicAuth()
		if !ok || user != "reader" || pwd != "secret" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/api/v1/opds/catalog", "/opds/new":
			fmt.Fprint(w, `<feed><entry><id>urn:grimmory:book:916</id><title>Le phare</title><author><name>Test</name></author>
   <link rel="http://opds-spec.org/acquisition" href="/api/v1/opds/916/download?proof=hidden" type="application/epub+zip"/>
   <link rel="http://opds-spec.org/acquisition/sample" href="/sample.pdf" type="application/pdf"/>
   <link rel="http://opds-spec.org/acquisition" href="https://elsewhere.invalid/file.pdf" type="application/pdf"/>
   </entry></feed>`)
		case "/api/v1/opds/916/download":
			if r.URL.Query().Get("proof") != "hidden" {
				w.WriteHeader(400)
				return
			}
			count.Add(1)
			if redirect.Load() {
				http.Redirect(w, r, "/other", http.StatusFound)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			fmt.Fprint(w, data)
		default:
			t.Errorf("chemin imprévu %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	c := M{"enabled": true, "url": srv.URL, "username": "reader", "password": "secret"}
	origins := []string{"calibre", "bookorbit", "grimmory"}
	for _, origin := range origins {
		call(t, a, "Admin", "services/"+origin, c, 200)
		call(t, a, "Admin", "sync/"+origin, M{}, 200)
		id := origin + ":" + digest("urn:grimmory:book:916")
		query := url.Values{"origin": {origin}, "id": {id}, "format": {"book"}}
		path := "library/files?" + query.Encode()
		call(t, a, "", path, nil, 401)
		if rows := asList(call(t, a, "Alice", path, nil, 200)["files"]); len(rows) > 0 {
			t.Fatal("accès sans autorisation")
		}
		list := call(t, a, "Admin", path, nil, 200)
		rows := asList(list["files"])
		if len(rows) != 1 || strings.Contains(encoded(list), "proof") {
			t.Fatal(list)
		}
		file := obj(rows[0])
		query.Set("ref", str(file, "ref"))
		getLibraryFile(t, a, "", query.Encode(), 401)
		getLibraryFile(t, a, "Alice", query.Encode(), 404)
		call(t, a, "Admin", "services/"+origin, combine(c, M{"shareFiles": true}), 200)
		resp := getLibraryFile(t, a, "Alice", query.Encode(), 200)
		if resp.Body.String() != data || !strings.Contains(resp.Header().Get("Content-Disposition"), ".epub") {
			t.Fatal("fichier différent")
		}
	}
	if int(count.Load()) != len(origins) {
		t.Fatal(count.Load())
	}
	if strings.Contains(encoded(call(t, a, "Alice", "state", nil, 200)), "proof=hidden") {
		t.Fatal("fuite OPDS")
	}
	id := "grimmory:" + digest("urn:grimmory:book:916")
	query := url.Values{"origin": {"grimmory"}, "id": {id}, "format": {"book"}}
	files := asList(call(t, a, "Alice", "library/files?"+query.Encode(), nil, 200)["files"])
	ref := str(obj(files[0]), "ref")
	query.Set("ref", ref)
	t.Run("Reading", func(t *testing.T) {
		checkReading(t, a, M{"origin": "grimmory", "id": id, "ref": ref, "format": "book"}, c)
	})
	getLibraryFile(t, a, "Alice", query.Encode()+"-invented", 404)
	redirect.Store(true)
	getLibraryFile(t, a, "Alice", query.Encode(), 502)
	redirect.Store(false)
	cfg, sent, messages := mailSink(t)
	cfg["test"] = false
	call(t, a, "Admin", "smtp", cfg, 200)
	call(t, a, "Alice", "profile", M{"theme": "dark", "color": "sunset", "format": "book", "language": "fr", "address": "alice@example.org"}, 200)
	mail := M{"id": id, "format": "book", "origin": "grimmory", "ref": ref, "mailAddress": "alice@example.org", "address": "other@example.org"}
	call(t, a, "Bob", "library/mail", mail, 400)
	call(t, a, "Alice", "library/mail", combine(mail, M{"mailAddress": "bob@example.org"}), 409)
	call(t, a, "Alice", "library/mail", mail, 200)
	msg := <-messages
	if sent.Load() != 1 || !strings.Contains(msg, "To: alice@example.org") || strings.Contains(msg, "other@example.org") || !strings.Contains(msg, base64.StdEncoding.EncodeToString([]byte(data))) ||
		!strings.Contains(msg, "<mark@lectivane>") || strings.Contains(msg, "pequod@lectivane") {
		t.Fatal("message inattendu")
	}
	call(t, a, "Alice", "profile", M{"theme": "dark", "color": "sunset", "format": "book", "language": "fr", "address": "alice@example.org", "device": "reader@kindle.com"}, 200)
	device := combine(mail, M{"sendToDevice": true, "mailAddress": "reader@kindle.com"})
	if _, err := a.librarySMTP(user{ID: 2}, combine(device, M{"mailAddress": "another@kindle.com"})); err == nil {
		t.Fatal("un destinataire de liseuse non enregistré a été autorisé")
	}
	call(t, a, "Alice", "library/mail", device, 200)
	plain := <-messages
	if sent.Load() != 2 || !strings.Contains(plain, "To: reader@kindle.com") || !strings.Contains(plain, "text/plain") ||
		strings.Contains(plain, "text/html") || strings.Contains(plain, "image/") || strings.Contains(plain, "alice@example.org") ||
		strings.Count(plain, "Content-Disposition: attachment") != 1 || !strings.Contains(plain, "application/epub+zip") || !strings.Contains(plain, base64.StdEncoding.EncodeToString([]byte(data))) {
		t.Fatal("le message destiné à la liseuse doit être en texte simple avec un seul EPUB")
	}
	if contents, e := os.ReadDir(a.cfg.Downloads); e != nil || len(contents) > 0 {
		t.Fatal("copie temporaire non retirée", contents, e)
	}
	call(t, a, "Admin", "policies/2", M{"book": "deny", "audio": "request"}, 200)
	getLibraryFile(t, a, "Alice", query.Encode(), 403)
	call(t, a, "Alice", "library/mail", mail, 403)
	call(t, a, "Admin", "services/grimmory", M{"enabled": false}, 200)
	getLibraryFile(t, a, "Admin", query.Encode(), 404)
}

func TestAPILibraryFiles(t *testing.T) {
	a := testApp(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "testkey" {
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/api/Series/all-v2":
			fmt.Fprint(w, `[{"id":2,"name":"Série","libraryId":1}]`)
		case "/api/Series/volumes":
			fmt.Fprint(w, `[{"minNumber":1,"chapters":[{"id":42,"titleName":"Chapitre","writers":[{"name":"Test"}]}]}]`)
		case "/api/v1/libraries":
			fmt.Fprint(w, `[{"id":"lib1","name":"Ma bibliothèque"}]`)
		case "/api/v1/series/list":
			fmt.Fprint(w, `{"number":0,"last":true,"content":[]}`)
		case "/api/v1/books/list":
			fmt.Fprint(w, `{"number":0,"last":true,"content":[{"id":"abc123","name":"Mon livre","media":{"mediaType":"application/pdf"}}]}`)
		case "/api/Download/chapter", "/api/v1/books/abc123/file":
			if r.URL.Path == "/api/Download/chapter" && r.URL.Query().Get("chapterId") != "42" {
				t.Error("chapitre incorrect")
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", "attachment; filename=livre.pdf")
			fmt.Fprint(w, "%PDF-document")
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	for _, origin := range []string{"kavita", "komga"} {
		call(t, a, "Admin", "services/"+origin, M{"url": srv.URL, "enabled": true, "key": "testkey", "shareFiles": true}, 200)
		call(t, a, "Admin", "sync/"+origin, M{}, 200)
		row, e := a.one(t.Context(), "SELECT book_id FROM library WHERE origin=?", origin)
		if e != nil {
			t.Fatal(e)
		}
		query := url.Values{"origin": {origin}, "id": {str(row, "book_id")}, "format": {"book"}}
		files := asList(call(t, a, "Alice", "library/files?"+query.Encode(), nil, 200)["files"])
		if len(files) != 1 {
			t.Fatal(files)
		}
		query.Set("ref", str(obj(files[0]), "ref"))
		resp := getLibraryFile(t, a, "Alice", query.Encode(), 200)
		if resp.Body.String() != "%PDF-document" || !strings.Contains(resp.Header().Get("Content-Disposition"), ".pdf") {
			t.Fatal("document incorrect")
		}
	}
}
