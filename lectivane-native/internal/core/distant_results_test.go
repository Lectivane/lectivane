package core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDistantResultsPermissionsAndReview(t *testing.T) {
	a := testApp(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[
 {"protocol":"torrent","title":"Cormoran Strike T07 Robert Galbraith FR M4B","downloadUrl":"https://test.invalid/a","seeders":4},
 {"protocol":"torrent","title":"Titre différent PT M4B","downloadUrl":"https://test.invalid/b"},
 {"protocol":"torrent","title":"Autre livre FR EPUB","downloadUrl":"https://test.invalid/c"},
 {"protocol":"torrent","title":"Autre fichier FR M4B exe","downloadUrl":"https://test.invalid/d"},
 {"protocol":"torrent","title":"Un pack de livres FR M4B","downloadUrl":"https://test.invalid/e"},
 {"protocol":"torrent","title":"Extrait audio FR MP3","downloadUrl":"https://test.invalid/f"},
 {"protocol":"usenet","title":"Autre titre FR MP3","downloadUrl":"https://test.invalid/g"}
 ]`)
	}))
	defer srv.Close()
	cfg := M{"enabled": true, "key": "index", "url": srv.URL}
	call(t, a, "Admin", "services/prowlarr", cfg, 200)
	call(t, a, "Admin", "policies/2", M{"audio": "auto", "usenet": "deny"}, 200)
	call(t, a, "Admin", "services/torrent", M{"enabled": true, "url": srv.URL, "auth": "password", "username": "u", "password": "p"}, 200)
	call(t, a, "Alice", "discovery/preferences", M{"language": "fr"}, 200)
	b := M{"id": "galbraith", "title": "Tombeau ouvert", "author": "Robert Galbraith", "formats": []string{"audio"}, "language": "Français", "preferred": "audio"}
	if err := a.saveBooks(t.Context(), []M{b}); err != nil {
		t.Fatal(err)
	}
	search := func(user string, expected int) M {
		res := call(t, a, user, "suggestions", M{"id": "galbraith", "format": "audio", "distantResults": true}, 200)
		rows := asList(res["distant"])
		if len(asList(res["rows"])) != 0 || len(rows) != expected || strings.Contains(encoded(res), "test.invalid") {
			t.Fatalf("liste incorrecte pour %s %v", user, res)
		}
		if expected == 0 {
			if strings.Contains(encoded(res), "Cormoran") {
				t.Fatal("titre exposé")
			}
			return nil
		}
		row := obj(rows[0])
		if !yes(row["review"]) || !yes(row["distant"]) || user == "Alice" && yes(row["direct"]) {
			t.Fatal(row)
		}
		return M{"ticket": row["ticket"], "acknowledge": true}
	}
	search("Alice", 0)
	call(t, a, "Admin", "discovery/preferences", M{"language": "fr"}, 200)
	search("Admin", 2)
	call(t, a, "Alice", "policies/2", M{"distantResults": "allow"}, 403)
	call(t, a, "Admin", "policies/2", M{"distantResults": "allow"}, 200)
	stale := search("Alice", 1)
	call(t, a, "Admin", "policies/2", M{"distantResults": "deny"}, 200)
	call(t, a, "Alice", "select", stale, 403)
	cfg["distantResults"] = true
	call(t, a, "Admin", "services/prowlarr", cfg, 200)
	search("Alice", 0)
	call(t, a, "Admin", "policies/2", M{"distantResults": "inherit"}, 200)
	unconfirmed := search("Alice", 1)
	delete(unconfirmed, "acknowledge")
	call(t, a, "Alice", "select", unconfirmed, 403)
	call(t, a, "Alice", "select", search("Alice", 1), 200)
	row, e := a.one(t.Context(), "SELECT r.id,r.status,p.data FROM requests r JOIN proposals p ON p.request_id=r.id WHERE book_id='galbraith'")
	if e != nil || row["status"] != "pending" || !yes(decode(row["data"])["distant"]) {
		t.Fatal(row, e)
	}
	call(t, a, "Admin", "requests/"+str(row, "id")+"/approve", M{"proposal": true}, 400)
	call(t, a, "Admin", "policies/2", M{"audio": "deny"}, 200)
	call(t, a, "Alice", "suggestions", M{"id": "galbraith", "format": "audio"}, 403)
}
func TestDistantDoesNotChangeAutomaticMatching(t *testing.T) {
	b := M{"title": "Insoumise", "author": "Michèle Schueller"}
	r := M{"source": "torrent", "title": "Jean Michel Riou Insoumise Du Roi Soleil FR EPUB", "provider": "prowlarr"}
	if info, reason := manualCandidate(b, r, "book", "Insoumise", "fr", true); reason != "" || !yes(info.row["distant"]) || info.strict {
		t.Fatal(info, reason)
	}
	if _, ok := assess(b, r, "book", "", "fr"); ok {
		t.Fatal("automatic match")
	}
	if _, reason := manualCandidate(b, r, "book", "Insoumise", "fr", false); reason != "edition" {
		t.Fatal(reason)
	}
	r["provider"] = "jackett"
	if _, reason := manualCandidate(b, r, "book", "Insoumise", "fr", true); reason == "" {
		t.Fatal("wrong provider")
	}
}
