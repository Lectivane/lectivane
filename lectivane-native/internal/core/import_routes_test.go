package core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMangaImportRules(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	for _, target := range []string{"grimmory", "bookorbit"} {
		password := "secret"
		if target == "bookorbit" {
			password = "bok_example"
		}
		c := M{"enabled": true, "url": "https://library.invalid", "username": "svc", "password": password, "mode": "upload", "libraryId": "1", "pathId": "2", "formats": []string{"book", "audio", "manga"}, "routes": M{"manga": M{"mode": "library", "libraryId": 3, "pathId": 4}, "audio": M{"mode": "library", "libraryId": 5, "pathId": 6}}}
		call(t, a, "Admin", "imports/"+target, c, 200)
		keys := map[string]bool{}
		for f, want := range map[string]string{"book": "1", "manga": "3", "audio": "5"} {
			format := "book"
			if f == "audio" {
				format = "audio"
			}
			dest, key, e := a.route(ctx, M{"user_id": 2, "format": format, "category": f}, target, true)
			if e != nil || str(dest, "libraryId") != want || keys[key] {
				t.Fatal(target, f, dest["libraryId"], e)
			}
			keys[key] = true
		}
		call(t, a, "Admin", "imports/"+target, combine(c, M{"routes": M{"manga": M{"mode": "library"}}}), 400)
		call(t, a, "Admin", "imports/"+target, combine(c, M{"formats": []string{"book"}}), 200)
		if _, _, e := a.route(ctx, M{"user_id": 2, "format": "book", "category": "manga"}, target, true); e == nil {
			t.Fatal("manga sent to default library")
		}
	}
	for _, target := range defs.Targets {
		tmp := t.TempDir()
		t.Setenv(strings.ToUpper(target)+"_DROP_DIR", tmp)
		settings := M{"enabled": true, "mode": "folder", "formats": []string{"manga"}, "routes": M{"manga": M{"mode": "folder", "folder": "Manga"}}}
		if target == "audiobookshelf" {
			call(t, a, "Admin", "imports/"+target, settings, 400)
			continue
		}
		call(t, a, "Admin", "imports/"+target, settings, 200)
		c, _, e := a.route(ctx, M{"user_id": 2, "format": "book", "category": "manga"}, target, true)
		if e != nil || importDir(target, c) != filepath.Join(tmp, "Manga") {
			t.Error(target, e)
		}
		if _, _, e := a.route(ctx, M{"user_id": 2, "format": "book", "category": "book"}, target, true); e == nil {
			t.Fatal("book allowed in manga-only destination")
		}
		call(t, a, "Admin", "imports/"+target, combine(settings, M{"routes": M{"manga": M{"mode": "folder", "folder": "../escape"}}}), 400)
	}
}
func TestAutomaticMangaDownload(t *testing.T) {
	a := testApp(t)
	drop := t.TempDir()
	t.Setenv("KAVITA_DROP_DIR", drop)
	t.Setenv("WEB_HOSTS", "127.0.0.1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.comicbook+zip")
		fmt.Fprint(w, "PK\x03\x04test comic")
	}))
	defer srv.Close()
	b := shape(M{"id": "test:manga", "title": "Le chat, tome 1", "author": "Test", "formats": []string{"book"}, "release": M{"name": "Livre CBZ", "format": "book", "language": "fr", "source": "web", "ext": "cbz", "url": srv.URL + "/comic.cbz"}})
	if e := a.saveBooks(t.Context(), []M{b}); e != nil {
		t.Fatal(e)
	}
	call(t, a, "Admin", "imports/kavita", M{"enabled": true, "mode": "folder", "formats": []string{"manga"}, "routes": M{"manga": M{"mode": "folder", "folder": "Manga"}}}, 200)
	call(t, a, "Admin", "policies/2", M{"book": "deny", "audio": "request"}, 200)
	input := M{"id": b["id"], "format": "book", "category": "manga"}
	call(t, a, "Alice", "requests", input, 403)
	call(t, a, "Admin", "policies/2", M{"book": "auto", "audio": "deny"}, 200)
	call(t, a, "Alice", "requests", combine(input, M{"category": "audio"}), 400)
	call(t, a, "Alice", "requests", input, 200)
	waitFor(t, func() bool {
		a.wake()
		var status string
		_ = a.db.QueryRow("SELECT status FROM imports WHERE request_id=1 AND target='kavita'").Scan(&status)
		if status == "failed" {
			t.Fatal("import failed")
		}
		return status == "delivered"
	})
	files, _ := filepath.Glob(filepath.Join(drop, "Manga", "*", "*.cbz"))
	if len(files) != 1 {
		t.Fatal("CBZ files", len(files))
	}
	if b, e := os.ReadFile(files[0]); e != nil || string(b) != "PK\x03\x04test comic" {
		t.Fatal("wrong file", e)
	}
}
