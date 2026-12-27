package core

import (
	"strings"
	"testing"
)

func TestAdminRoutingSimulation(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	args := M{"user": 2, "source": "torrent", "filename": "Livre.epub"}
	call(t, a, "Alice", "routing/preview", args, 403)
	call(t, a, "", "routing/preview", args, 401)
	call(t, a, "Admin", "routing/preview", combine(args, M{"user": 9999}), 404)
	for k, c := range map[string]M{
		"classification": {"enabled": true, "cbz": "review", "cbr": "review"},
		"prowlarr":       {"enabled": true}, "torrent": {"enabled": true},
		"sendgrimmory": {"enabled": true, "mode": "upload", "password": "server-secret", "libraryId": "1", "pathId": "2", "pathLabel": "Livres", "formats": []string{"book", "bd", "manga"}, "routes": M{
			"bd":    M{"mode": "library", "libraryId": "3", "pathId": "2", "pathLabel": "Albums"},
			"manga": M{"mode": "library", "libraryId": "2", "pathId": "3", "pathLabel": "Mangas"}}},
	} {
		if err := a.put(ctx, k, c); err != nil {
			t.Fatal(err)
		}
	}
	call(t, a, "Admin", "policies/2", M{"book": "auto", "manga": "auto", "bd": "request", "audio": "deny", "torrent": "request", "delivery": "all"}, 200)
	for _, x := range []struct{ file, genre, kind, mode, path string }{
		{"Titre.epub", "Roman", "book", "auto", "Livres"},
		{"T01.cbz", "Manga", "manga", "auto", "Mangas"},
		{"T01.cbz", "BD", "bd", "request", "Albums"},
		{"T01.cbz", "", "review", "request", ""},
		{"Archive BD.cbr", "Manga", "review", "request", ""},
		{"Lecture.m4b", "", "audio", "deny", ""},
	} {
		r := call(t, a, "Admin", "routing/preview", combine(args, M{"filename": x.file, "genre": x.genre}), 200)
		routes := asList(r["targets"])
		if r["kind"] != x.kind || r["mode"] != x.mode || x.path == "" && len(routes) != 0 || x.path != "" && (len(routes) != 1 || obj(routes[0])["path"] != x.path) || strings.Contains(encoded(r), "server-secret") {
			t.Errorf("%s %s => %v", x.file, x.genre, r)
		}
	}
	call(t, a, "Admin", "policies/2", M{"torrent": "deny", "delivery": "none"}, 200)
	if r := call(t, a, "Admin", "routing/preview", args, 200); len(asList(r["issues"])) == 0 || len(asList(r["targets"])) > 0 {
		t.Fatal(r)
	}
	var n int
	if err := a.db.QueryRow("SELECT (SELECT COUNT(*) FROM requests)+(SELECT COUNT(*) FROM imports)").Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}
