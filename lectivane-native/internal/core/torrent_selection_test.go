package core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTorrentReview(t *testing.T) {
	manager := user{ID: 8, Role: "manager"}
	v := torrentReview{scope: downloadScope{manager: 8, revision: 2, active: true}, direct: true, primary: true}
	book := M{"title": "Série T04"}
	r := M{"responsible": 8, "resource_revision": 2, "format": "book", "status": "pending"}
	for _, tc := range []struct {
		change  M
		allowed bool
	}{
		{M{}, true}, {M{"unassigned": true}, false}, {M{"responsible": 7}, false}, {M{"resource_revision": 1}, false},
		{M{"filename": "Album.pdf"}, false}, {M{"format": "audio"}, false}, {M{"category": "review"}, false},
		{M{"releasedAt": 1}, false}, {M{"status": "waiting", "selection": "searching"}, false},
		{M{"status": "waiting", "selection": "review"}, true},
		{M{"status": "failed", "error": qbMissing, "source": "torrent"}, true},
		{M{"status": "failed", "error": qbMissing, "source": "web"}, false},
		{M{"status": "failed", "error": "Autre", "source": "torrent"}, false},
	} {
		if v.allows(manager, combine(r, tc.change), book, false) != tc.allowed {
			t.Errorf("review with %v", tc.change)
		}
	}
	if v.allows(user{ID: 7, Role: "manager"}, r, book, false) || v.allows(user{ID: 1, Admin: 1}, r, book, false) || v.allows(manager, r, book, true) || v.allows(manager, r, combine(book, M{"provisional": true}), false) {
		t.Fatal("invalid review")
	}
	v.scope.active = false
	if v.allows(manager, r, book, false) {
		t.Fatal("suspended")
	}
	v = torrentReview{scope: downloadScope{active: true}, direct: true}
	owner := user{ID: 1, Admin: 1}
	done := M{"responsible": 0, "format": "book", "status": "done", "external": 1, "source": "torrent", "torrentClient": "qbittorrent", "remote": qbPrefix + strings.Repeat("a", 40)}
	if !v.allows(owner, done, book, false) || v.allows(owner, combine(done, M{"torrentClient": "transmission"}), book, false) || v.allows(owner, combine(done, M{"status": "pending"}), book, false) {
		t.Fatal("only the original qBittorrent transfer can use the retained profile")
	}
	if torrentRank("ete bleu", "4", "T04 L’été bleu.pdf", false) != 3 || torrentRank("autre", "4", "T04.pdf", false) != 1 || torrentRank("autre", "4", "T04-06.pdf", false) != 0 {
		t.Fatal("ranking of manual suggestions")
	}
}

func TestGastonPack(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tag := "lectivane-" + strings.Repeat("a", 28)
	hash := strings.Repeat("e", 40)
	const pdf = "%PDF-1.6 test"
	var reads, adds atomic.Int32
	var unlinked, stale atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/torrents/info":
			tags := tag
			if unlinked.Load() {
				tags = ""
			}
			send(w, 200, []M{{"name": "Gaston Lagaffe FR", "hash": hash, "tags": tags, "state": "stalledUP", "progress": 1, "completed": 6009813917}})
		case "/api/v2/torrents/files":
			if r.URL.Query().Get("hash") != hash {
				t.Error("wrong hash")
			}
			parts := []M{}
			for i, name := range []string{"Tome 09 - Le cas Lagaffe.pdf", "Tome 12 - Le cas Lagaffe.pdf", "Tome 04 - Le bureau des gaffes en gros.pdf", "Tome R4 - En direct de la gaffe.pdf", "Tome 07 - Gaffes.pdf", "Tome 07 - Gags.pdf", "Tome 02 - Partiel.pdf", "Tome 05 - Ignoré.pdf", "Tome 11 - Hors limite.pdf"} {
				p := M{"index": i, "priority": 1, "progress": 1, "size": len(pdf), "name": "chemin privé/" + name}
				switch i {
				case 0:
					if stale.Load() {
						p["name"] = "autre.pdf"
					}
				case 6:
					p["progress"] = 0.3
				case 7:
					p["priority"] = 0
				case 8:
					p["size"] = maxBytes() + 1
				}
				parts = append(parts, p)
			}
			send(w, 200, parts)
		case "/api/v2/torrents/downloadFile":
			if r.URL.Query().Get("hash") != hash || !among(r.URL.Query().Get("file"), "0", "2", "4") {
				t.Error("fichier inattendu")
			}
			reads.Add(1)
			fmt.Fprint(w, pdf)
		default:
			adds.Add(1)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	call(t, a, "Admin", "services/torrent", M{"enabled": true, "url": srv.URL, "auth": "none"}, 200)
	makeBook := func(n, title string) M {
		return shape(M{"id": "test:gaston" + n, "title": "Gaston, Tome " + n + " : " + title, "author": "André Franquin", "genre": "Comics", "seriesName": "Gaston", "seriesNumber": n, "provider": "Test", "formats": []string{"book"}})
	}
	books := []M{makeBook("9", "Le Cas Lagaffe"), makeBook("4", "Le bureau des gaffes en gros"), makeBook("7", "Gaffes")}
	if e := a.saveBooks(ctx, books); e != nil {
		t.Fatal(e)
	}
	call(t, a, "Alice", "requests", M{"id": books[0]["id"], "format": "book"}, 200)
	if e := a.exec(ctx, "UPDATE requests SET source='torrent',remote=?,options='{}',category='bd' WHERE id=1", tag); e != nil {
		t.Fatal(e)
	}
	r, _ := a.requestRow(ctx, 1)
	if e := a.finish(ctx, r, transfer{external: true, bytes: 6009813917}); e != nil {
		t.Fatal(e)
	}
	check := func(want int) {
		var n int
		if e := a.db.QueryRow("SELECT count(*) FROM library WHERE origin='local' AND book_id=?", books[0]["id"]).Scan(&n); e != nil || n != want {
			t.Fatal("pastille", n, e)
		}
	}
	check(0)
	if e := a.exec(ctx, "INSERT INTO library(origin,book_id,format) VALUES('local',?,'book')", books[0]["id"]); e != nil {
		t.Fatal(e)
	}
	migration, e := migrations.ReadFile("migrations/026_external_holdings.sql")
	if e != nil {
		t.Fatal(e)
	}
	if e = a.exec(ctx, string(migration)); e != nil {
		t.Fatal(e)
	}
	check(0)
	for _, who := range []string{"Alice", "Admin"} {
		row := obj(asList(call(t, a, who, "state", nil, 200)["requests"])[0])
		if yes(row["canPickTorrent"]) != (who == "Admin") || row["remote"] != nil || row["resource_revision"] != nil || strings.Contains(encoded(row), tag) {
			t.Fatalf("Unexpected torrent access for %s", who)
		}
	}
	call(t, a, "Alice", "torrent/files?request=1", nil, 403)
	for _, view := range []string{"available", "choice"} {
		op := "torrent/files?request=1&view=" + view
		call(t, a, "Alice", op, nil, 403)
		result := call(t, a, "Admin", op, nil, 200)
		if len(result) != 1 || strings.Contains(encoded(result), hash) || strings.Contains(encoded(result), "privé") {
			t.Fatal("unexpected data in torrent dialog")
		}
		if view == "available" && !yes(result["available"]) {
			t.Fatal("available parts not found")
		}
		if view == "choice" {
			body := str(result, "html")
			if strings.Count(body, `name="ref"`) != 6 || !strings.Contains(body, "data-file-filter") || strings.Contains(body, " checked") {
				t.Fatal("missing filter or incorrect selection")
			}
		}
	}
	resp := call(t, a, "Admin", "torrent/files?request=1", nil, 200)
	list := asList(resp["files"])
	if len(list) != 6 || strings.Contains(encoded(resp), "privé") || strings.Contains(encoded(resp), hash) {
		t.Fatalf("fichiers %+v", list)
	}
	if number(obj(list[0])["rank"]) != 3 || number(obj(list[1])["rank"]) != 2 || number(obj(list[2])["rank"]) != 0 {
		t.Fatal("wrong ranking of title and volume")
	}
	body := M{"request": "1", "ref": obj(list[0])["ref"]}
	call(t, a, "Alice", "torrent/keep", body, 403)
	stale.Store(true)
	call(t, a, "Admin", "torrent/keep", body, 409)
	stale.Store(false)
	call(t, a, "Admin", "torrent/keep", body, 200)
	call(t, a, "Admin", "torrent/keep", body, 404)
	check(1)
	if e = a.exec(ctx, string(migration)); e != nil {
		t.Fatal(e)
	}
	check(1)
	verify := func(id int64) {
		row, e := a.requestRow(ctx, id)
		if e != nil || row["status"] != "done" || number(row["bytes"]) != int64(len(pdf)) {
			t.Fatalf("état %d %v %v", id, row["status"], e)
		}
		f, e := a.verified(ctx, row)
		if e != nil {
			t.Fatal(e)
		}
		_ = f.Close()
	}
	verify(1)
	call(t, a, "Alice", "library/files?origin=local&id=test:gaston9&format=book", nil, 200)
	probe := combine(r, M{"data": encoded(books[1]), "category": "bd", "book_id": books[1]["id"], "status": "waiting", "language": "fr"})
	candidates := func(b M) []torrentChoice {
		s, e := a.packCandidates(ctx, b)
		if e != nil {
			t.Fatal(e)
		}
		return s.choices
	}
	if items := candidates(probe); len(items) != 1 || !items[0].exact {
		t.Fatal("numéro 4", len(items))
	}
	for _, change := range []M{{"language": "en"}, {"category": "manga"}, {"data": encoded(combine(books[1], M{"author": "Autre personne"}))}, {"data": encoded(combine(books[1], M{"seriesNumber": "40"}))}} {
		if len(candidates(combine(probe, change))) != 0 {
			t.Fatal("faux positif", change)
		}
	}
	unlinked.Store(true)
	if items := candidates(probe); len(items) != 1 || items[0].exact {
		t.Fatal("lot externe à confirmer")
	}
	// Once pinned by ID the pack remains identifiable even if tags change.
	if e := a.exec(ctx, "UPDATE requests SET remote=? WHERE id=1", qbPrefix+hash); e != nil {
		t.Fatal(e)
	}
	if items := candidates(probe); len(items) != 1 || !items[0].exact {
		t.Fatal("lot identifié par son hash")
	}
	call(t, a, "Admin", "policies/2", M{"book": "auto", "bd": "auto", "audio": "deny", "torrent": "request"}, 200)
	call(t, a, "Alice", "requests", M{"id": books[1]["id"], "format": "book"}, 200)
	waitFor(t, func() bool { row, _ := a.requestRow(ctx, 2); return row["phase"] != "searching" })
	verify(2)
	call(t, a, "Alice", "requests", M{"id": books[2]["id"], "format": "book"}, 200)
	waitFor(t, func() bool { row, _ := a.requestRow(ctx, 3); return row["phase"] == "review" })
	row, _ := a.requestRow(ctx, 3)
	if row["selection_label"] != packReview || reads.Load() != 2 {
		t.Fatal("vérification requise", row["selection_label"], reads.Load())
	}
	opts := asList(call(t, a, "Admin", "torrent/files?request=3", nil, 200)["files"])
	if len(opts) != 2 {
		t.Fatal(len(opts))
	}
	call(t, a, "Admin", "torrent/keep", M{"request": 3, "ref": body["ref"]}, 409)
	call(t, a, "Admin", "torrent/keep", M{"request": 3, "ref": obj(opts[0])["ref"]}, 200)
	verify(3)
	if reads.Load() != 3 || adds.Load() != 0 {
		t.Fatal("lecture ou envoi inattendu", reads.Load(), adds.Load())
	}
}

func TestGastonNumbers(t *testing.T) {
	for s, want := range map[string]string{"Tome 04 - Le bureau": "4", "Tome R4 - En direct": "", "T04": "4", "Tome 4.5": "", "Tome 04 à 06": "", "Tome 04-06": "", "tome 40": "40", "Tome 4b": "", "Volume 2": "2", "tome 04 et 05": ""} {
		if got, _ := packPosition(s); got != want {
			t.Errorf("%q => %q", s, got)
		}
	}
	if !releasePack("gaston tome 9", "gaston lagaffe franquin integrale fr pdf") || releasePack("le fou integrale 3", "le fou integrale 3 fr epub") {
		t.Fatal("intégrales")
	}
}
