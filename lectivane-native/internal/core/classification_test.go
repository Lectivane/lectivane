package core

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCategoryDecisions(t *testing.T) {
	settings := M{"enabled": true, "cbz": "manga", "cbr": "bd"}
	for _, tt := range []struct{ genre, label, file, want string }{
		{"Mangas", "Tome 2", "album.cbr", "manga"},
		{"Bandes dessinées", "Titre", "album.cbz", "bd"},
		{"Roman graphique", "", "livre.pdf", "bd"},
		{"", "Une oeuvre [MANGA]", "", "manga"},
		{"", "Le cycle.BD.T02.PDF", "", "bd"},
		{"", "Album [CBR]", "", "bd"},
		{"", "Album [CBR]", "livre.CBZ", "manga"},
		{"", "", "album.CBR", "bd"},
		{"BD et mangas", "", "album.cbz", "manga"},
		{"Manga", "Album.BD", "", "review"},
		{"Roman", "Dune.Tome.1.Frank.Herbert.FR.EPUB", "Dune.epub", "book"},
		{"", "Abdication", "tome.pdf", "book"},
	} {
		got, _ := classify(M{"genre": tt.genre}, M{"chosenLabel": tt.label}, settings, nil, "bd", tt.file)
		if got != tt.want {
			t.Errorf("%+v => %v", tt, got)
		}
	}
}

func TestCategoryPermissionsAndReview(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	call(t, a, "Admin", "scheduler", M{"paused": true, "parallel": 1}, 200)
	state := call(t, a, "Alice", "state", nil, 200)
	if yes(obj(state["classification"])["enabled"]) {
		t.Fatal("automatic by default")
	}
	for _, reader := range []string{"Alice", "Bob"} {
		call(t, a, reader, "classification", M{"enabled": true}, 403)
	}
	call(t, a, "Admin", "classification", M{"enabled": true, "cbz": "audio"}, 400)
	call(t, a, "Admin", "classification", M{"enabled": true, "cbz": "review", "cbr": "bd"}, 200)
	call(t, a, "Admin", "policies/2", M{"bd": "wrong"}, 400)
	call(t, a, "Admin", "policies/2", M{"book": "deny", "audio": "deny", "bd": "request", "manga": "auto"}, 200)
	if err := a.saveBooks(ctx, []M{
		shape(M{"id": "test:manga", "genre": "Shônen", "author": "Test", "title": "Horizons"}),
		shape(M{"id": "test:bd", "genre": "BD", "author": "Test", "title": "Rivages"}),
		shape(M{"id": "test:cbz", "title": "Une archive", "author": "Test", "release": M{"ext": "cbz"}}),
	}); err != nil {
		t.Fatal(err)
	}
	// Client categories cannot override the metadata, even on direct proposals.
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book", "category": "manga"}, 403)
	call(t, a, "Alice", "requests", M{"id": "test:manga", "format": "audio", "category": "manga"}, 400)
	call(t, a, "Alice", "requests", M{"id": "test:manga", "format": "audio"}, 403)
	call(t, a, "Alice", "requests", M{"id": "test:manga", "format": "book", "category": "bd"}, 200)
	call(t, a, "Alice", "requests", M{"id": "test:bd", "format": "book", "category": "manga"}, 200)
	call(t, a, "Alice", "requests", M{"id": "test:cbz", "format": "book", "category": "book"}, 200)
	for i, want := range []string{"manga/waiting", "bd/pending", "review/pending"} {
		r, e := a.requestRow(ctx, int64(i+1))
		if e != nil || str(r, "category")+"/"+str(r, "status") != want {
			t.Fatal(want, r["category"], r["status"], e)
		}
	}
	r, _ := a.requestRow(ctx, 3)
	b := M{"category": "bd", "updated": r["updated"]}
	call(t, a, "Alice", "requests/3/classify", b, 403)
	call(t, a, "Admin", "requests/3/classify", combine(b, M{"category": "book"}), 403)
	call(t, a, "Admin", "requests/3/classify", b, 200)
	row, _ := a.requestRow(ctx, 3)
	if row["category"] != "bd" || row["classified_by"] != "admin" {
		t.Fatal("classification lost")
	}
	call(t, a, "Admin", "policies/2", M{"manga": "deny", "bd": "auto", "book": "auto"}, 200)
	r, _ = a.requestRow(ctx, 1)
	if e := a.write(ctx, func(tx *sql.Tx) error { return allowTransfer(tx, r, M{"source": "web"}, true) }); e != forbidden {
		t.Fatal("revocation", e)
	}
	call(t, a, "Admin", "classification", M{"enabled": false}, 200)
	call(t, a, "Bob", "requests", M{"id": "dune", "format": "book", "category": "bd"}, 200)
	r, _ = a.requestRow(ctx, 4)
	if r["category"] != "bd" || r["classification"] != "" {
		t.Fatal("manual fallback")
	}
	call(t, a, "Admin", "users", M{"name": "Lecteur", "password": "aFixturePassword!123", "mangaRule": "deny", "bdRule": "auto"}, 200)
	call(t, a, "Lecteur", "requests", M{"id": "test:manga", "format": "book", "category": "book"}, 403)
	rules := obj(obj(call(t, a, "Lecteur", "state", nil, 200)["policy"])["rules"])
	if rules["bd"] != "auto" || rules["manga"] != "deny" {
		t.Fatal(rules)
	}
}

func TestBDTargets(t *testing.T) {
	a := testApp(t)
	for _, target := range defs.Targets {
		tmp := t.TempDir()
		t.Setenv(strings.ToUpper(target)+"_DROP_DIR", tmp)
		c := M{"enabled": true, "mode": "folder", "formats": []string{"book", "bd", "manga"}, "routes": M{"bd": M{"mode": "folder", "folder": "BD"}, "manga": M{"mode": "folder", "folder": "Mangas"}}}
		if target == "audiobookshelf" {
			call(t, a, "Admin", "imports/"+target, c, 400)
			continue
		}
		call(t, a, "Admin", "imports/"+target, c, 200)
		r := M{"user_id": 2, "format": "book", "category": "bd"}
		dest, _, err := a.route(t.Context(), r, target, true)
		if err != nil || importDir(target, dest) != filepath.Join(tmp, "BD") {
			t.Fatal(target, err)
		}
		if !among(target, "grimmory", "bookorbit") {
			continue
		}
		cfg := M{"enabled": true, "mode": "upload", "url": "https://library.invalid", "username": "svc", "password": "bok_test", "libraryId": "1", "pathId": "2", "formats": []string{"book", "bd", "manga"}, "routes": M{"manga": M{"mode": "library", "libraryId": "2", "pathId": "4"}, "bd": M{"mode": "library", "libraryId": "3", "pathId": "6"}}}
		call(t, a, "Admin", "imports/"+target, cfg, 200)
		dest, _, err = a.route(t.Context(), r, target, true)
		if err != nil || str(dest, "libraryId") != "3" || str(dest, "pathId") != "6" {
			t.Fatal(target, err)
		}
	}
}

func TestCategorySeries(t *testing.T) {
	a := testApp(t)
	call(t, a, "Admin", "classification", M{"enabled": true}, 200)
	call(t, a, "Admin", "policies/2", M{"book": "deny", "manga": "request", "bd": "deny"}, 200)
	b := shape(M{"id": "test:manga", "title": "Horizons tome 1", "author": "Test", "genre": "Manga", "seriesTotal": 2})
	if err := a.saveBooks(t.Context(), []M{b}); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Admin", "library", M{"id": b["id"], "format": "book"}, 200)
	call(t, a, "Alice", "series/request", M{"id": b["seriesId"], "format": "book", "numbers": []string{"2"}}, 200)
	r, e := a.requestRow(t.Context(), 1)
	if e != nil || requestKind(r) != "manga" {
		t.Fatal(e, r["category"])
	}
	if k, _ := transferKind(r, M{"chosenLabel": "Tome 2.epub"}, nil, ""); k != "manga" {
		t.Fatal(k)
	}
}

func TestCategoryDownloadAndDelivery(t *testing.T) {
	a := testApp(t)
	drop := t.TempDir()
	t.Setenv("KOMGA_DROP_DIR", drop)
	t.Setenv("WEB_HOSTS", "127.0.0.1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.comicbook+zip")
		fmt.Fprint(w, "PK\x03\x04test BD")
	}))
	defer srv.Close()
	call(t, a, "Admin", "classification", M{"enabled": true, "cbz": "bd", "cbr": "manga"}, 200)
	call(t, a, "Admin", "imports/komga", M{"enabled": true, "mode": "folder", "formats": []string{"bd"}, "routes": M{"bd": M{"mode": "folder", "folder": "Albums"}}}, 200)
	call(t, a, "Admin", "policies/2", M{"book": "deny", "bd": "auto", "manga": "deny"}, 200)
	b := shape(M{"id": "test:bd", "title": "Les deux chats", "author": "Test", "formats": []string{"book"}, "release": M{"name": "Livre CBZ", "format": "book", "language": "fr", "source": "web", "ext": "cbz", "url": srv.URL + "/comic.cbz"}})
	if e := a.saveBooks(t.Context(), []M{b}); e != nil {
		t.Fatal(e)
	}
	call(t, a, "Alice", "requests", M{"id": b["id"], "format": "book", "category": "manga"}, 200)
	waitFor(t, func() bool {
		a.wake()
		var status string
		_ = a.db.QueryRow("SELECT status FROM imports WHERE request_id=1 AND target='komga'").Scan(&status)
		if status == "failed" {
			t.Fatal("failed")
		}
		return status == "delivered"
	})
	files, _ := filepath.Glob(filepath.Join(drop, "Albums", "*", "*.cbz"))
	if len(files) != 1 {
		t.Fatal(files)
	}
	if data, e := os.ReadFile(files[0]); e != nil || string(data) != "PK\x03\x04test BD" {
		t.Fatal(e)
	}
}

func TestDuneEditions(t *testing.T) {
	a := testApp(t)
	ctx := context.Background()
	b := shape(M{"id": "grimmory:1", "title": "Dune", "author": "Frank Herbert", "seriesName": "Dune", "seriesNumber": "1", "isbn": "9782266155489"})
	apple := shape(M{"id": "apple:1", "title": "Dune - Tome 1", "author": "Herbert, Frank", "isbn": "9782221127483"})
	other := shape(M{"id": "test:2", "title": "Dune - Tome 1", "author": "Brian Herbert", "isbn": b["isbn"]})
	next := shape(M{"id": "test:3", "title": "Dune", "author": "Frank Herbert", "seriesName": "Dune", "seriesNumber": "2", "isbn": b["isbn"]})
	if e := a.saveBooks(ctx, []M{b, apple, other, next}); e != nil {
		t.Fatal(e)
	}
	call(t, a, "Admin", "library", M{"id": b["id"], "format": "book"}, 200)
	call(t, a, "Alice", "requests", M{"id": apple["id"], "format": "book"}, 409)
	call(t, a, "Alice", "requests", M{"id": apple["id"], "format": "audio"}, 200)
	call(t, a, "Alice", "requests", M{"id": other["id"], "format": "book"}, 200)
	call(t, a, "Alice", "requests", M{"id": next["id"], "format": "book"}, 200)
}
