package core

import (
	"database/sql"
	"strings"
	"sync"
	"testing"
)

func TestSeriesMetadata(t *testing.T) {
	feed := `<feed>
 <entry><title>L'archipel</title><meta property="group-position" refines="#x">9</meta>
 <meta property="group-position" refines="#series">01.50</meta>
 <meta property="belongs-to-collection" id="series"> Les Îles </meta></entry>
 <entry><title>Le large</title><meta name="calibre:series" content="Les îles"/><meta name="calibre:series_index" content="3.0"/></entry>
 <entry><title>Les îles — Tome 2 : L'eau</title></entry>
 <entry><title>Année 1984</title></entry>
 <entry><title>Les îles T. 1-3</title></entry>
 <entry><title>Les îles tome 1 à 3</title></entry>
 </feed>`
	rows, _, _, e := parseFeed("grimmory", "https://library.invalid/", []byte(feed))
	if e != nil || len(rows) != 6 {
		t.Fatal(e, len(rows))
	}
	for i, pos := range []string{"1.5", "3", "2", "", "", ""} {
		if str(rows[i], "seriesNumber") != pos || pos != "" && rows[i]["seriesId"] != collectionID("Les iles") {
			t.Fatal(i, rows[i])
		}
	}
	for _, pos := range []string{"-1", "1/2", "2001", "0e1", "NaN", "2.1.5", "3-6"} {
		if volumeNumber(pos) != "" {
			t.Fatal(pos)
		}
	}
}

func createTestSeries(t *testing.T, a *App) string {
	t.Helper()
	ctx := t.Context()
	if e := a.saveBooks(ctx, []M{
		shape(M{"id": "a:1", "title": "Le port", "author": "A. Test", "seriesName": "Les Îles", "seriesNumber": "1", "seriesTotal": 4}),
		shape(M{"id": "b:3", "title": "Le phare", "author": "A. Test", "seriesName": "les iles", "seriesNumber": "03"}),
		shape(M{"id": "c:2", "title": "L’escale", "author": "A. Test", "seriesName": "Les Îles", "seriesNumber": "2"}),
	}); e != nil {
		t.Fatal(e)
	}
	if _, e := a.writer.Exec(`INSERT INTO library VALUES('grimmory','a:1','book'),('calibre','b:3','book'),('personal:3','c:2','book'),('grimmory','c:2','audio')`); e != nil {
		t.Fatal(e)
	}
	return collectionID("Les Îles")
}

func TestSeriesRequestFormatsAndVisibility(t *testing.T) {
	a := testApp(t)
	id := createTestSeries(t, a)
	call(t, a, "", "series", nil, 401)
	call(t, a, "Alice", "series", M{"name": "Non"}, 403)
	call(t, a, "Alice", "policies/2", M{"audio": "auto"}, 403)
	list := asList(call(t, a, "Alice", "series", nil, 200)["series"])
	if len(list) != 1 || number(obj(list[0])["through"]) != 4 {
		t.Fatal(list)
	}
	vol := obj(asList(obj(list[0])["volumes"])[1])
	if vol["book"] != nil || vol["audio"] != "owned" || vol["number"] != "2" {
		t.Fatal(vol)
	}
	call(t, a, "Admin", "policies/2", M{"book": "request", "audio": "deny"}, 200)
	payload := M{"id": id, "format": "book", "numbers": []string{"1", "2", "3", "4", "2.0"}, "mail": false}
	call(t, a, "Alice", "series/request", combine(payload, M{"format": "audio"}), 403)
	call(t, a, "Alice", "series/request", combine(payload, M{"numbers": []string{"2", "6"}}), 400)
	call(t, a, "Alice", "series/request", combine(payload, M{"numbers": []string{"1.5"}}), 400)
	call(t, a, "Alice", "series/request", combine(payload, M{"numbers": []string{"2"}, "mail": true}), 400)
	result := call(t, a, "Alice", "series/request", payload, 200)
	if number(result["created"]) != 2 || number(result["skipped"]) != 3 {
		t.Fatal(result)
	}
	if n := call(t, a, "Bob", "series/request", payload, 200); number(n["created"]) != 0 {
		t.Fatal(n)
	}
	var count int
	if err := a.db.QueryRow("SELECT count(*) FROM requests WHERE format='book' AND status='pending' AND user_id=2").Scan(&count); err != nil || count != 2 {
		t.Fatal(err, count)
	}
	if data := encoded(call(t, a, "Bob", "series", nil, 200)); strings.Contains(data, "Alice") || strings.Contains(data, "personal:") {
		t.Fatal(data)
	}
}

func TestSeriesQuotaAndSimultaneousReaders(t *testing.T) {
	a := testApp(t)
	id := createTestSeries(t, a)
	call(t, a, "Admin", "policies/2", M{"daily": 1}, 200)
	payload := M{"id": id, "format": "book", "numbers": []string{"2", "4"}}
	call(t, a, "Alice", "series/request", payload, 429)
	var n int
	if err := a.db.QueryRow("SELECT count(*) FROM requests").Scan(&n); err != nil || n != 0 {
		t.Fatal(err, n)
	}
	// A new library item arrived after the selection dialog opened.
	call(t, a, "Admin", "library", M{"id": "c:2", "format": "book"}, 200)
	var wg sync.WaitGroup
	ctx := t.Context()
	for i := range 5 {
		wg.Go(func() {
			if _, err := a.requestVolumes(ctx, user{ID: int64(2 + i%2)}, payload); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if err := a.db.QueryRow("SELECT count(*) FROM requests").Scan(&n); err != nil || n != 1 {
		t.Fatal(err, n)
	}
}

func TestAnotherEditionBeforeTransfer(t *testing.T) {
	a := testApp(t)
	id := createTestSeries(t, a)
	call(t, a, "Alice", "series/request", M{"id": id, "format": "book", "numbers": []string{"4"}}, 200)
	if err := a.saveBooks(t.Context(), []M{shape(M{"id": "other:4", "title": "Le retour", "author": "Test", "seriesName": "Les îles", "seriesNumber": "4.0"})}); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Bob", "requests", M{"id": "other:4", "format": "book"}, 409)
	call(t, a, "Admin", "library", M{"id": "other:4", "format": "book"}, 200)
	row, err := a.one(t.Context(), requestSQL+" WHERE r.user_id=2")
	if err != nil {
		t.Fatal(err)
	}
	err = a.write(t.Context(), func(tx *sql.Tx) error { return allowTransfer(tx, row, M{"source": "web"}, false) })
	if f, ok := err.(fail); !ok || f.code != 409 {
		t.Fatalf("expected duplicate rejection, got %v", err)
	}
	call(t, a, "Bob", "requests", M{"id": "other:4", "format": "audio"}, 200)
}

func TestManageSeriesAndReview(t *testing.T) {
	a := testApp(t)
	call(t, a, "Admin", "scheduler", M{"paused": true, "parallel": 1}, 200)
	name := "Les mondes"
	edit := M{"name": name, "author": "A. Test", "total": 3}
	id := call(t, a, "Admin", "series", combine(edit, M{"bookId": "dune", "number": "1"}), 200)["id"]
	call(t, a, "Admin", "series", combine(edit, M{"title": "La mer", "number": "2"}), 200)
	call(t, a, "Admin", "series", combine(edit, M{"total": 1}), 400)
	call(t, a, "Admin", "library", M{"id": "dune", "format": "audio"}, 200)
	call(t, a, "Admin", "policies/3", M{"book": "deny", "audio": "auto"}, 200)
	payload := M{"id": id, "format": "audio", "numbers": []string{"1", "2", "3"}}
	call(t, a, "Bob", "series/request", combine(payload, M{"format": "book"}), 403)
	result := call(t, a, "Bob", "series/request", payload, 200)
	if number(result["created"]) != 2 {
		t.Fatal(result)
	}
	var n int
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM requests r JOIN autoselect a ON r.id=a.request_id WHERE r.status='waiting' AND r.format='audio'`).Scan(&n); err != nil || n != 2 {
		t.Fatal(err, n)
	}
	row, err := a.one(t.Context(), requestSQL+" WHERE json_extract(b.data,'$.provisional')=1")
	if err != nil {
		t.Fatal(err)
	}
	a.autoSelect(t.Context(), row)
	var phase string
	if err = a.db.QueryRow("SELECT phase FROM autoselect WHERE request_id=?", row["id"]).Scan(&phase); err != nil || phase != "review" {
		t.Fatal(err, phase)
	}
	call(t, a, "Admin", "series", combine(edit, M{"number": "3", "title": "Nouveau titre"}), 200)
	updated, err := a.requestRow(t.Context(), number(row["id"]))
	if err != nil || decode(updated["data"])["title"] != "Nouveau titre" || updated["phase"] != "review" {
		t.Fatal("correction de titre", err)
	}
	call(t, a, "Admin", "series", M{"name": name, "remove": true}, 200)
	call(t, a, "Admin", "requests", M{"id": "dune", "format": "audio"}, 409)
}

func TestNewAccountAndDirectApprovalModes(t *testing.T) {
	a := testApp(t)
	data := M{"name": "Camille", "password": "aFixturePassword!123", "bookRule": "auto", "audioRule": "deny"}
	call(t, a, "Alice", "users", data, 403)
	call(t, a, "Admin", "users", combine(data, M{"bookRule": "invalid"}), 400)
	call(t, a, "Admin", "users", data, 200)
	rules := obj(obj(call(t, a, "Camille", "state", nil, 200)["policy"])["rules"])
	if rules["book"] != "auto" || rules["audio"] != "deny" {
		t.Fatal(rules)
	}
	call(t, a, "Camille", "requests", M{"id": "dune", "format": "audio"}, 403)
	call(t, a, "Camille", "offers", M{"format": "audio", "q": "Dune"}, 403)
	call(t, a, "Admin", "policies/2", M{"book": "request", "audio": "deny", "torrent": "direct"}, 200)
	in := input{ID: "dune", Format: "book", Choice: &selection{direct: true, data: M{"source": "torrent", "chosenLabel": "Example.epub"}}}
	if err := a.changeBook(t.Context(), user{ID: 2}, "requests", in); err != nil || in.Choice.direct {
		t.Fatal("validation manuelle ignorée", err)
	}
	var status string
	if err := a.db.QueryRow("SELECT r.status FROM requests r JOIN proposals p ON p.request_id=r.id").Scan(&status); err != nil || status != "pending" {
		t.Fatal(err, status)
	}
	call(t, a, "Admin", "policies/2", M{"book": "deny", "audio": "auto"}, 200)
	if err := a.write(t.Context(), func(tx *sql.Tx) error {
		return allowTransfer(tx, M{"user_id": 2, "format": "book"}, M{"source": "torrent"}, false)
	}); err != forbidden {
		t.Fatal(err)
	}
}
