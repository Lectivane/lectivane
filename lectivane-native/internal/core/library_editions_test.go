package core

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func libraryEditionIn(t *testing.T, state M, origin string) M {
	t.Helper()
	for _, raw := range asList(state["library"]) {
		c := obj(raw)
		if c["origin"] == origin && c["format"] == "book" {
			return obj(c["book"])
		}
	}
	t.Fatal("missing copy", origin)
	return nil
}

func TestEditionCorrectionsAndIssuesScoped(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	left := registerMock(t, a, "Alice", mockReadingServer(t, "a").URL, "a", 2, true)
	right := registerMock(t, a, "Bob", mockReadingServer(t, "b").URL, "b", 3, true)
	state := func(name string) M { return call(t, a, name, "state", nil, 200) }
	first := state("Local")
	b := libraryEditionIn(t, first, left)
	other := libraryEditionIn(t, first, right)
	key := M{"id": b["id"], "origin": left, "format": "book"}
	update := combine(key, M{"action": "year", "year": "2012"})
	for _, who := range []string{"Lecteur", "Bob"} {
		call(t, a, who, "library/edition", update, 403)
		call(t, a, who, "library/editions", key, 403)
	}
	call(t, a, "Alice", "library/edition", combine(update, M{"origin": right, "id": other["id"]}), 403)
	call(t, a, "Alice", "library/edition", combine(update, M{"year": "/tmp"}), 400)
	call(t, a, "Alice", "library/edition", combine(update, M{"format": "audio"}), 404)
	call(t, a, "Alice", "library/edition", combine(update, M{"origin": "personal:2"}), 400)
	issue := M{"origin": left, "book": b["id"], "format": "book", "category": "edition", "message": "Réédition de 2012"}
	report := call(t, a, "Lecteur", "issues", issue, 200)
	if err := a.exec(ctx, "INSERT INTO library_accounts VALUES(5,?,'url','u','Lou')", left); err != nil {
		t.Fatal(err)
	}
	op := "issues/" + str(report, "id")
	call(t, a, "Local", "issues", combine(issue, M{"category": "file"}), 200)
	if n := len(asList(state("Bob")["issues"])); n != 0 {
		t.Fatal("unrelated report leaked", n)
	}
	list := asList(state("Alice")["issues"])
	if len(list) != 1 || !yes(obj(list[0])["delegated"]) || obj(list[0])["category"] != "edition" {
		t.Fatal(list)
	}
	call(t, a, "Bob", op, nil, 404)
	call(t, a, "Bob", op, M{"message": "non"}, 404)
	call(t, a, "Alice", op, nil, 200)
	call(t, a, "Alice", "library/edition", update, 200)
	call(t, a, "Alice", "library/edition", update, 409)
	nowState := state("Local")
	changed := libraryEditionIn(t, nowState, left)
	if changed["year"] != "2012" || changed["id"] != b["id"] || nowState["libraryVersion"] == first["libraryVersion"] ||
		libraryEditionIn(t, nowState, right)["year"] != other["year"] || str(changed, "editionRevision") == "" {
		t.Fatal(changed)
	}
	if _, e := a.syncInventory(ctx, left); e != nil {
		t.Fatal(e)
	}
	if newData := libraryEditionIn(t, state("Local"), left); newData["year"] != "2012" {
		t.Fatal(newData)
	}
	call(t, a, "Alice", op, M{"status": "resolved", "updated": obj(list[0])["updated"]}, 200)
	if err := a.exec(ctx, "UPDATE community_servers SET manager=3 WHERE id=?", left); err != nil {
		t.Fatal(err)
	}
	restore := combine(key, M{"action": "restore", "revision": changed["editionRevision"]})
	call(t, a, "Alice", "library/edition", restore, 403)
	call(t, a, "Alice", op, nil, 404)
	call(t, a, "Admin", "library/edition", restore, 200)
	if restored := libraryEditionIn(t, state("Local"), left); restored["year"] != b["year"] || restored["editionRevision"] != nil {
		t.Fatal(restored)
	}
}

func TestEditionProviderVariants(t *testing.T) {
	a := communityApp(t)
	work := M{"id": 123, "contributions": []M{{"author": M{"name": "Franquin"}}}}
	printing := func(id int, day string) M {
		return M{"id": id, "book": work, "title": "Gaston - Tome 7", "release_date": day, "language": M{"code2": "fr"}, "reading_format_id": 1}
	}
	items := []any{printing(1, "1970-01-01"), printing(2, "2012-01-01")}
	if len(hardcoverBooks(items, "search", "fr", "")) != 1 {
		t.Fatal("normal search must still group results")
	}
	if list := hardcoverBooks(items, "variants", "fr", ""); len(list) != 2 || list[0]["year"] != "1970" || list[1]["year"] != "2012" {
		t.Fatal(list)
	}
	a.client.Transport = artTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"docs":[{"key":"/works/OL1W","title":"Gaston","first_publish_year":1957,"author_name":["Franquin"],"editions":{"docs":[{"key":"/books/OL1M","title":"Gaston - Tome 7","language":["fre"],"publish_date":"mai 1970"},{"key":"/books/OL2M","title":"Gaston - Tome 7","language":["fre"],"publish_date":"2012"}]}}]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})
	if list, e := a.metadataResults(t.Context(), "openlibrary", M{}, "Gaston", "fr", true); e != nil || len(list) != 2 || list[0]["year"] != "1970" || list[1]["year"] != "2012" {
		t.Fatal(list, e)
	}
}

func TestEditionGastonSelectionNoTransfer(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	const content = "%PDF-1.6 original\n%%EOF"
	filename := filepath.Join(a.cfg.Downloads, "album.pdf")
	if e := os.WriteFile(filename, []byte(content), 0600); e != nil {
		t.Fatal(e)
	}
	original := shape(M{"id": "hc:70", "title": "Gaston - Tome 7 - Ancienne édition", "author": "André Franquin", "genre": "BD", "seriesName": "Gaston", "seriesNumber": "7", "year": "1970", "formats": []string{"book"}, "provider": "Hardcover"})
	if e := a.saveBooks(ctx, []M{original}); e != nil {
		t.Fatal(e)
	}
	if e := a.exec(ctx, `INSERT INTO library VALUES('local','hc:70','book')`); e != nil {
		t.Fatal(e)
	}
	if e := a.exec(ctx, `INSERT INTO requests(id,user_id,book_id,format,status,created,updated,filename,bytes,category,classified_by) VALUES(103,4,'hc:70','book','done',1,1,'album.pdf',?,'bd','admin')`, len(content)); e != nil {
		t.Fatal(e)
	}
	if e := a.exec(ctx, "INSERT INTO checksums VALUES(103,?)", digest(content)); e != nil {
		t.Fatal(e)
	}
	if e := a.put(ctx, "applebooks", M{"enabled": true}); e != nil {
		t.Fatal(e)
	}
	a.client.Transport = artTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Hostname() != "itunes.apple.com" || r.Method != "GET" {
			return nil, forbidden
		}
		data := `{"results":[{"trackId":707,"trackName":"Gaston - Tome 7 - Nouvelle édition","releaseDate":"2012-01-02","artistName":"André Franquin"},
  {"trackId":708,"trackName":"Gaston - Tome 8 - Autre tome","artistName":"André Franquin"},
  {"trackId":806,"trackName":"Autre série - Tome 7 - Autre album","artistName":"André Franquin"}]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data)), Header: http.Header{}}, nil
	})
	key := M{"origin": "local", "id": "hc:70", "format": "book", "provider": "applebooks"}
	call(t, a, "Alice", "library/editions", key, 403)
	call(t, a, "", "library/editions", key, 401)
	preview := call(t, a, "Admin", "library/editions", key, 200)
	if rows := asList(preview["books"]); len(rows) != 1 || obj(rows[0])["id"] != "apple:707" {
		t.Fatal(preview)
	}
	payload := combine(key, M{"action": "select", "lookup": preview["lookup"], "choice": "apple:707", "title": "fake", "opdsCover": "private", "year": "1991"})
	call(t, a, "Admin", "library/edition", combine(payload, M{"choice": "apple:708"}), 400)
	call(t, a, "Admin", "library/edition", combine(payload, M{"lookup": "fake"}), 409)
	call(t, a, "Alice", "library/edition", payload, 403)
	call(t, a, "Admin", "library/edition", payload, 200)
	call(t, a, "Admin", "library/edition", payload, 409)
	state := call(t, a, "Admin", "state", nil, 200)
	after := libraryEditionIn(t, state, "local")
	if after["id"] != "hc:70" || after["year"] != "2012" || !strings.Contains(str(after, "title"), "Nouvelle") || after["seriesNumber"] != "7" || after["opdsCover"] != nil || after["genre"] != "BD" {
		t.Fatal(after)
	}
	raw, err := a.book(ctx, "hc:70")
	if err != nil || raw["year"] != "1970" {
		t.Fatal(raw, err)
	}
	if _, e := a.book(ctx, "apple:707"); e == nil {
		t.Fatal("global catalogue changed")
	}
	row, err := a.one(ctx, "SELECT status,filename,(SELECT count(*) FROM imports) AS deliveries FROM requests WHERE id=103")
	if err != nil || row["status"] != "done" || row["filename"] != "album.pdf" || number(row["deliveries"]) != 0 {
		t.Fatal(row, err)
	}
	if blob, err := os.ReadFile(filename); err != nil || string(blob) != content {
		t.Fatal(err)
	}
	call(t, a, "Admin", "library/edition", combine(key, M{"action": "restore", "revision": after["editionRevision"]}), 200)
	if recovered := libraryEditionIn(t, call(t, a, "Admin", "state", nil, 200), "local"); recovered["year"] != "1970" {
		t.Fatal(recovered)
	}
}
