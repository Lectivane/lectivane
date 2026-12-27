package core

import (
	"context"
	"crypto/tls"
	"net"
	"net/url"
	"strings"
	"syscall"
	"testing"
)

func TestUnifiedImportEditor(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	const host = "https://library.example.org"
	inventory := M{"enabled": true, "url": host, "username": "opds", "password": "catalog-secret", "allowLogin": true, "shelfTypes": M{"2": M{"name": "Mangas", "kind": "manga"}}}
	old := M{"enabled": true, "url": host, "username": "Uploader", "password": "import-secret", "mode": "upload", "libraryId": "1", "pathId": "12", "pathLabel": "Livres", "formats": []string{"book"}}
	for name, c := range map[string]M{"grimmory": inventory, "sendgrimmory": old, "classification": {"enabled": false, "cbz": "review", "cbr": "review"}} {
		if err := a.put(ctx, name, c); err != nil {
			t.Fatal(err)
		}
	}
	prior := func() string {
		return encoded([]M{a.config("classification"), a.config("sendgrimmory"), a.config("grimmory")})
	}
	before := prior()
	rules := M{"enabled": true, "cbz": "review", "cbr": "bd"}
	catalog := M{"detectShelves": true, "url": host, "username": "opds", "shelfTypes": M{"3": M{"name": "Albums", "kind": "bd"}, "2": M{"name": "Mangas", "kind": "manga"}}}
	routes := M{"bd": M{"mode": "library", "libraryId": "3", "pathId": "19", "pathLabel": "BD"}, "manga": M{"mode": "library", "libraryId": "2", "pathId": "18", "pathLabel": "Mangas"}}
	draft := combine(old, M{"id": "grimmory", "password": "", "classification": rules, "inventory": catalog, "formats": []string{"book", "bd", "manga"}, "routes": routes})
	call(t, a, "Alice", "imports/grimmory", draft, 403)
	call(t, a, "Admin", "imports/grimmory", combine(draft, M{"classification": M{"enabled": true, "cbz": "audio", "cbr": "bd"}}), 400)
	call(t, a, "Admin", "imports/grimmory", combine(draft, M{"routes": M{"bd": M{"mode": "library", "libraryId": "3"}}}), 400)
	call(t, a, "Admin", "imports/grimmory", combine(draft, M{"inventory": combine(catalog, M{"url": "https://other.invalid"})}), 409)
	// The inventory is the last write. Its validation must roll back both earlier writes.
	call(t, a, "Admin", "imports/grimmory", combine(draft, M{"inventory": combine(catalog, M{"shelfTypes": M{"3": M{"name": "BD", "kind": "audio"}}})}), 400)
	if before != prior() {
		t.Fatal("partial settings persisted")
	}
	call(t, a, "Admin", "policies/2", M{"book": "auto", "manga": "auto", "bd": "request", "audio": "deny", "torrent": "request", "delivery": "all"}, 200)
	sample := M{"user": 2, "filename": "Album.cbz", "source": "torrent", "genre": "BD", "draft": draft}
	call(t, a, "Alice", "routing/preview", sample, 403)
	for _, tc := range []struct{ file, genre, kind, path string }{
		{"Titre.epub", "Roman", "book", "Livres"}, {"Album.cbz", "Bande dessinée", "bd", "BD"}, {"Album.cbr", "", "bd", "BD"},
		{"Album.cbz", "Manga", "manga", "Mangas"}, {"Album.cbz", "", "review", ""},
	} {
		r := call(t, a, "Admin", "routing/preview", combine(sample, M{"filename": tc.file, "genre": tc.genre}), 200)
		rows := asList(r["targets"])
		if r["kind"] != tc.kind || tc.path != "" && (len(rows) != 1 || obj(rows[0])["path"] != tc.path) || tc.path == "" && len(rows) > 0 || strings.Contains(encoded(r), "secret") {
			t.Fatalf("unexpected preview %v", r)
		}
	}
	if before != prior() {
		t.Fatal("preview modified settings")
	}
	call(t, a, "Admin", "imports/grimmory", draft, 200)
	cfg := a.config("grimmory")
	if !unchanged(cfg, inventory, "password", "username", "allowLogin", "url") || libraryKind(cfg, "3", "Albums") != "bd" || libraryKind(cfg, "2", "Mangas") != "manga" {
		t.Fatal("catalog settings lost")
	}
	dest := a.config("sendgrimmory")
	if dest["password"] != "import-secret" || !yes(a.config("classification")["enabled"]) {
		t.Fatal("lost settings or password")
	}
	delete(sample, "draft")
	got := call(t, a, "Admin", "routing/preview", sample, 200)
	if list := asList(got["targets"]); len(list) != 1 || obj(list[0])["path"] != "BD" {
		t.Fatal(got)
	}
	call(t, a, "Admin", "imports/grimmory", M{"keepDestination": true, "classification": combine(rules, M{"enabled": false})}, 200)
	if yes(a.config("classification")["enabled"]) || encoded(dest) != encoded(a.config("sendgrimmory")) {
		t.Fatal("global change rewrote the destination")
	}
	call(t, a, "Admin", "imports/grimmory", M{"enabled": false, "formats": []string{"book"}}, 200)
	if encoded(a.config("classification")) != encoded(combine(rules, M{"enabled": false})) {
		t.Fatal("legacy update reset rules")
	}
}

func TestConnectionErrorsDontExposeURLs(t *testing.T) {
	for _, tc := range []struct {
		err     error
		message string
	}{
		{&net.DNSError{Name: "private-host"}, "DNS"},
		{&tls.CertificateVerificationError{}, "Certificat HTTPS"},
		{context.DeadlineExceeded, "Délai"},
		{syscall.ECONNREFUSED, "refusée"},
		{syscall.ECONNRESET, "fermée"},
	} {
		got := safeError(connectionFailure(&url.Error{Op: "Get", URL: "https://private-host/?key=secret", Err: tc.err}))
		if !strings.Contains(got, tc.message) || strings.Contains(got, "private-host") || strings.Contains(got, "secret") {
			t.Fatal(got)
		}
	}
}
