package core

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommunityBDReceptionSetup(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	const pdf = "%PDF-1.4\nAlbum de test\n%%EOF"
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/file" {
			w.Header().Set("Content-Type", "application/pdf")
			io.WriteString(w, pdf)
			return
		}
		io.WriteString(w, `<feed><entry><id>urn:grimmory:book:916</id><title>Le phare</title><author><name>Test</name></author>
<link rel="http://opds-spec.org/acquisition" href="/file" type="application/pdf"/></entry></feed>`)
	}))
	defer source.Close()
	src := registerMock(t, a, "Bob", source.URL, "b", 3, true)
	const base = "https://kavita.example.org"
	dst := str(call(t, a, "Alice", "community/server", M{"provider": "kavita", "url": base, "label": "Kavita Toto"}, 200), "id")
	call(t, a, "Admin", "community/access", M{"id": dst, "manager": 2, "receive": true, "revision": 1}, 200)
	a.cancel()
	a.wg.Wait()
	if err := a.put(ctx, dst, M{"enabled": true, "url": base, "key": "mock", "serverLabel": "Kavita Toto"}); err != nil {
		t.Fatal(err)
	}
	book := str(libraryEditionIn(t, call(t, a, "Alice", "state", nil, 200), src), "id")
	if err := a.exec(ctx, "UPDATE books SET data=json_set(data,'$.archiveShelf','bd') WHERE id=?", book); err != nil {
		t.Fatal(err)
	}
	options := func(who string) M {
		t.Helper()
		files := asList(call(t, a, who, "library/files?origin="+src+"&format=book&id="+book, nil, 200)["files"])
		if len(files) != 1 || obj(files[0])["ext"] != "pdf" {
			t.Fatal("expected a shared PDF")
		}
		return obj(files[0])
	}
	for _, who := range []string{"Lecteur", "Bob", "Admin"} {
		if f := options(who); f["importSetup"] != nil || len(asList(f["importTargets"])) != 0 {
			t.Fatal("private destination disclosed to", who)
		}
	}
	settings := M{"id": dst, "decisions": M{"book": "ask"}, "config": M{"mode": "folder"}}
	mount := strings.ToUpper(strings.ReplaceAll(dst, "-", "_")) + "_DROP_DIR"
	dir := t.TempDir()
	t.Setenv(mount, dir)
	checkSetup := func() {
		t.Helper()
		f := options("Alice")
		setup := asList(f["importSetup"])
		if len(asList(f["importTargets"])) != 0 || len(setup) != 1 || encoded(setup[0]) != encoded(M{"id": dst, "kind": "bd", "label": "Kavita Toto", "needsFolder": os.Getenv(mount) == ""}) {
			t.Fatal("expected only the BD reception shortcut", f)
		}
		call(t, a, "Alice", "library/import", M{"target": dst, "format": "book", "id": book, "origin": src, "ref": f["ref"], "confirm": true}, 400)
	}
	checkSetup()
	call(t, a, "Alice", "community/receive", settings, 200)
	checkSetup()
	settings["decisions"] = M{"bd": "ask"}
	obj(settings["config"])["routes"] = M{"bd": M{"mode": "same"}}
	call(t, a, "Alice", "community/receive", settings, 200)
	t.Setenv(mount, "")
	checkSetup()
	t.Setenv(mount, dir)
	f := options("Alice")
	targets := asList(f["importTargets"])
	if f["importSetup"] != nil || len(targets) != 1 || obj(targets[0])["label"] != "Kavita Toto" || str(obj(targets[0]), "ticket") == "" {
		t.Fatal("expected one ready destination")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("configuring reception must not copy a file", err)
	}
	copyFile := M{"target": dst, "format": "book", "id": book, "origin": src, "ref": f["ref"], "ticket": obj(targets[0])["ticket"], "confirm": true}
	call(t, a, "Alice", "library/import", copyFile, 409) // No recent catalogue
	if err := a.exec(ctx, "UPDATE services SET synced=?,sync_failed=NULL,problem=NULL WHERE id=?", now(), dst); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Alice", "library/import", copyFile, 200)
	copied, err := filepath.Glob(filepath.Join(dir, "*", "*.pdf"))
	if err != nil || len(copied) != 1 {
		t.Fatal("expected one PDF in the mounted folder", err)
	}
	if data, err := os.ReadFile(copied[0]); err != nil || string(data) != pdf {
		t.Fatal("incorrect PDF", err)
	}
	settings["decisions"] = M{}
	call(t, a, "Alice", "community/receive", settings, 200)
	if f := options("Alice"); f["importSetup"] != nil || len(asList(f["importTargets"])) != 0 {
		t.Fatal("suggested configuring reception for an existing copy")
	}
}

func TestCommunityReceptionAndLibraryCopy(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	src := registerMock(t, a, "Bob", mockReadingServer(t, "b").URL, "b", 3, true)
	dst := registerMock(t, a, "Alice", mockReadingServer(t, "a").URL, "a", 2, true)
	a.cancel()
	a.wg.Wait()
	folder := t.TempDir()
	t.Setenv(strings.ToUpper(strings.ReplaceAll(dst, "-", "_"))+"_DROP_DIR", folder)
	call(t, a, "Alice", "community/receive", M{"id": dst, "decisions": M{"book": "auto"}, "ownOnly": false, "config": M{"mode": "folder", "template": "{titre}"}}, 200)
	prefs := M{"id": dst, "mode": "ask", "notify": true}
	call(t, a, "Bob", "community/reception", prefs, 403)
	call(t, a, "Admin", "community/reception", prefs, 403)
	call(t, a, "Alice", "community/reception", prefs, 200)
	if e := a.exec(ctx, `INSERT INTO requests(id,user_id,book_id,format,status,category,filename,updated) VALUES(10,4,'dune','book','done','book','test.epub',?)`, now()); e != nil {
		t.Fatal(e)
	}
	if e := a.enqueueAutomatic(ctx, 10); e != nil {
		t.Fatal(e)
	}
	view := func(name string) M { return call(t, a, name, "state", nil, 200) }
	alice := view("Alice")
	list := asList(obj(alice["community"])["deliveries"])
	if len(list) != 1 || !yes(obj(list[0])["notify"]) || obj(list[0])["status"] != "offered" {
		t.Fatal("missing manual offer", list)
	}
	if len(asList(obj(view("Bob")["community"])["deliveries"])) != 0 {
		t.Fatal("private delivery disclosed")
	}
	if obj(alice["serverManagers"])[src] != "Bob" || obj(alice["serverManagers"])[dst] != "Alice" {
		t.Fatal("labels", alice["serverManagers"])
	}
	book := str(libraryEditionIn(t, alice, src), "id")
	choices := func(who string) M {
		rows := asList(call(t, a, who, "library/files?origin="+src+"&format=book&id="+book, nil, 200)["files"])
		if len(rows) != 1 {
			t.Fatal("source file")
		}
		return obj(rows[0])
	}
	if len(asList(choices("Alice")["importTargets"])) != 0 {
		t.Fatal("already present")
	}
	if e := a.exec(ctx, "DELETE FROM library WHERE origin=?", dst); e != nil {
		t.Fatal(e)
	}
	if len(asList(choices("Lecteur")["importTargets"])) != 0 {
		t.Fatal("reader has targets")
	}
	f := choices("Alice")
	opts := asList(f["importTargets"])
	if len(opts) != 1 || obj(opts[0])["id"] != dst {
		t.Fatal("missing destination", opts)
	}
	b := M{"format": "book", "id": book, "origin": src, "ref": f["ref"], "target": dst, "ticket": obj(opts[0])["ticket"], "confirm": true}
	call(t, a, "Lecteur", "library/import", b, 403)
	call(t, a, "Bob", "library/import", b, 403)
	call(t, a, "Alice", "library/import", combine(b, M{"ticket": "stale"}), 409)
	call(t, a, "Alice", "library/import", b, 200)
	call(t, a, "Alice", "library/import", b, 409)
	files, err := filepath.Glob(filepath.Join(folder, "*.epub"))
	if err != nil || len(files) != 1 {
		t.Fatal("files", files, err)
	}
	if data, err := os.ReadFile(files[0]); err != nil || string(data) != "PK\x03\x04b" {
		t.Fatal("wrong file", err)
	}
	if len(asList(choices("Alice")["importTargets"])) != 0 {
		t.Fatal("duplicate transfer still offered")
	}
}

func TestCommunityDecisions(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	dst := registerMock(t, a, "Alice", mockReadingServer(t, "a").URL, "a", 2, true)
	other := registerMock(t, a, "Bob", mockReadingServer(t, "b").URL, "b", 3, true)
	a.cancel()
	a.wg.Wait()
	t.Setenv(strings.ToUpper(strings.ReplaceAll(dst, "-", "_"))+"_DROP_DIR", t.TempDir())
	call(t, a, "Alice", "community/receive", M{"id": dst, "decisions": M{"book": "auto"}, "ownOnly": false, "config": M{"mode": "folder", "template": "{titre}"}}, 200)
	call(t, a, "Alice", "community/reception", M{"id": dst, "mode": "ask", "notify": false}, 200)
	if err := a.exec(ctx, `UPDATE books SET data=json_set(data,'$.cover','https://example.org/cover.jpg','$.opdsFiles','sensitive') WHERE id='dune'`); err != nil {
		t.Fatal(err)
	}
	for id := int64(10); id < 13; id++ {
		if err := a.exec(ctx, `INSERT INTO requests(id,user_id,book_id,format,status,category,filename,updated) VALUES(?,4,'dune','book','done','book','test.epub',?)`, id, now()); err != nil {
			t.Fatal(err)
		}
		if err := a.enqueueAutomatic(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	list := func() []any { return asList(obj(call(t, a, "Alice", "state", nil, 200)["community"])["deliveries"]) }
	rows := list()
	if len(rows) != 3 || obj(obj(rows[0])["book"])["cover"] != "https://example.org/cover.jpg" || strings.Contains(encoded(rows), "sensitive") {
		t.Fatal("missing or private card fields", rows)
	}
	var items []M
	for _, v := range rows {
		r := obj(v)
		items = append(items, M{"id": dst, "request": r["request"], "updated": r["updated"]})
	}
	const path = "community/decisions"
	batch := M{"items": items[:2], "accept": true}
	for _, who := range []string{"Lecteur", "Bob", "Admin"} {
		call(t, a, who, path, batch, 403)
	}
	call(t, a, "Alice", path, M{"items": items}, 400)
	call(t, a, "Alice", path, M{"items": make([]M, 51), "accept": true}, 400)
	call(t, a, "Alice", path, M{"items": []M{items[0], combine(items[1], M{"id": other})}, "accept": false}, 403)
	call(t, a, "Alice", path, M{"items": []M{items[0], combine(items[1], M{"updated": 1})}, "accept": false}, 409)
	call(t, a, "Alice", path, M{"items": []M{items[0], items[0]}, "accept": false}, 409)
	for _, r := range list() {
		if obj(r)["status"] != "offered" {
			t.Fatal("partial decision")
		}
	}
	call(t, a, "Alice", path, batch, 200)
	call(t, a, "Alice", path, batch, 409)
	call(t, a, "Alice", path, M{"items": items[2:], "accept": false}, 200)
	counts := map[string]int{}
	for _, r := range list() {
		counts[str(obj(r), "status")]++
	}
	if counts["queued"]+counts["deferred"] != 2 || counts["declined"] != 1 {
		t.Fatal(counts)
	}
}

func TestReceptionBoundedHistory(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	alice := registerMock(t, a, "Alice", mockReadingServer(t, "a").URL, "a", 2, true)
	bob := registerMock(t, a, "Bob", mockReadingServer(t, "b").URL, "b", 3, true)
	a.cancel()
	a.wg.Wait()
	// 125 pending, 125 processed. Newer foreign rows must never take a slot.
	if err := a.exec(ctx, `WITH RECURSIVE seq(n) AS (VALUES(10) UNION ALL SELECT n+1 FROM seq WHERE n<259)
 INSERT INTO requests(id,user_id,book_id,format,status,category,filename,updated)
 SELECT n,4,'dune','book','done','book','test.epub',n FROM seq`); err != nil {
		t.Fatal(err)
	}
	for i, target := range []string{alice, bob, "email"} {
		if err := a.exec(ctx, `INSERT INTO imports(request_id,target,destination,status,updated)
 SELECT id,?,'test',CASE WHEN id<135 THEN 'offered' ELSE 'delivered' END,?+id FROM requests WHERE id BETWEEN 10 AND 259`, target, i*1000); err != nil {
			t.Fatal(err)
		}
	}
	configs := map[string]M{"send" + alice: {"enabled": true}, "send" + bob: {"enabled": true}}
	view := M{}
	check := func(who int64, want string) {
		t.Helper()
		if err := a.receptionState(ctx, user{ID: who}, view, configs, importView{}); err != nil {
			t.Fatal(err)
		}
		rows := view["deliveries"].([]M)
		if len(rows) != 225 {
			t.Fatalf("got %d entries", len(rows))
		}
		for i, d := range rows {
			id := 134 - i
			if i >= 125 {
				id = 259 - (i - 125)
			}
			if d["target"] != want || number(d["request"]) != int64(id) || d["data"] != nil {
				t.Fatalf("unexpected delivery at %d", i)
			}
		}
	}
	check(2, alice)
	check(3, bob)
	for id, cfg := range configs {
		if err := a.put(ctx, id, cfg); err != nil {
			t.Fatal(err)
		}
	}
	const pagePath = "forms/imports?"
	for _, test := range []struct {
		name, id, params                string
		index, pages, size, first, last int
	}{
		{"Alice", alice, "page=0", 0, 3, 50, 134, 85},
		{"Alice", alice, "page=1&target=" + alice, 1, 3, 50, 84, 35},
		{"Bob", bob, "page=300", 2, 3, 25, 34, 10},
		{"Alice", alice, "page=1&tab=history", 1, 2, 50, 209, 160},
	} {
		result := call(t, a, test.name, pagePath+test.params, nil, 200)
		items := asList(result["items"])
		if len(items) != test.size || number(result["index"]) != int64(test.index) || number(result["pages"]) != int64(test.pages) || number(result["filtered"]) != 125 || number(result["pending"]) != 125 {
			t.Fatalf("invalid page for %s: %d rows, page %v", test.name, len(items), result["index"])
		}
		if number(obj(items[0])["request"]) != int64(test.first) || number(obj(items[len(items)-1])["request"]) != int64(test.last) {
			t.Fatal("unstable page")
		}
		for _, entry := range items {
			row := obj(entry)
			if row["target"] != test.id || row["data"] != nil || row["total"] != nil || row["page"] != nil || obj(row["book"])["id"] != "dune" {
				t.Fatal("foreign or unfiltered card")
			}
		}
	}
	for _, actor := range []string{"Admin", "Bob", "Lecteur"} {
		call(t, a, actor, pagePath+"target="+alice, nil, 403)
	}
	call(t, a, "Lecteur", pagePath, nil, 403)
	call(t, a, "", pagePath, nil, 401)
	for _, bad := range []string{"page=-1", "page=9999999999999999", "page=yes", "tab=unknown"} {
		call(t, a, "Alice", pagePath+bad, nil, 400)
	}
	brief := call(t, a, "Alice", "state?imports=lazy", nil, 200)
	community := obj(brief["community"])
	if number(obj(brief["navigationTotals"])["imports"]) != 125 || len(asList(community["deliveries"])) != 0 {
		t.Fatal("muted inbox should send only counts")
	}
	full := call(t, a, "Alice", "state", nil, 200)
	firstPage := call(t, a, "Alice", pagePath, nil, 200)
	fullBytes, briefBytes, pageBytes := len(encoded(full)), len(encoded(brief)), len(encoded(firstPage))
	t.Logf("JSON bytes with delivery notifications off: state %d, compact %d, first page %d", fullBytes, briefBytes, pageBytes)
	if len(asList(obj(full["community"])["deliveries"])) != 225 || briefBytes+pageBytes >= fullBytes {
		t.Fatal("loading one page should be cheaper than returning the full inbox")
	}
	if err := a.exec(ctx, "INSERT OR REPLACE INTO reception_choices(target,manager,mode,notify) VALUES(?,2,'ask',1)", alice); err != nil {
		t.Fatal(err)
	}
	notices := obj(call(t, a, "Alice", "state?imports=lazy", nil, 200)["community"])
	if len(asList(notices["deliveries"])) != 225 || number(notices["pendingImports"]) != 125 {
		t.Fatal("notifications must not be paginated with decisions")
	}
	if err := a.exec(ctx, "UPDATE imports SET status='declined' WHERE target=? AND status='offered'", alice); err != nil {
		t.Fatal(err)
	}
	empty := call(t, a, "Alice", pagePath+"page=1", nil, 200)
	if len(asList(empty["items"])) != 0 || number(empty["pages"]) != 0 || number(empty["pending"]) != 0 {
		t.Fatal("missing empty page")
	}
	if err := a.exec(ctx, "UPDATE community_servers SET receive=0 WHERE id=?", alice); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Alice", pagePath+"target="+alice, nil, 403)
	for _, who := range []int64{2, a.ownerID.Load(), 4} {
		if err := a.receptionState(ctx, user{ID: who}, view, configs, importView{}); err != nil {
			t.Fatal(err)
		}
		if len(view["deliveries"].([]M)) != 0 {
			t.Fatal("unexpected access", who)
		}
	}
}

func TestCommunityReportPrivacy(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	left := registerMock(t, a, "Alice", mockReadingServer(t, "a").URL, "a", 2, true)
	book := libraryEditionIn(t, call(t, a, "Lecteur", "state", nil, 200), left)
	report := M{"book": book["id"], "origin": left, "format": "book", "category": "file", "message": "Exemple"}
	local := call(t, a, "Local", "issues", report, 200)
	remote := call(t, a, "Lecteur", "issues", report, 200)
	if e := a.exec(ctx, "INSERT INTO library_accounts VALUES(5,?,'url','65','lou@example.org')", left); e != nil {
		t.Fatal(e)
	}
	if e := a.saveRecipient(ctx, 5, M{"address": "lecteur@example.org", "device": "liseuse@example.com"}); e != nil {
		t.Fatal(e)
	}
	mine := "issues/" + str(remote, "id")
	other := "issues/" + str(local, "id")
	call(t, a, "Alice", mine, nil, 200)
	call(t, a, "Admin", mine, nil, 404)
	call(t, a, "Bob", mine, M{"message": "test"}, 404)
	call(t, a, "Admin", other, nil, 200)
	call(t, a, "Alice", other, nil, 404)
	call(t, a, "Admin", "community/role", M{"role": "manager", "quota": 2, "user": 2, "localIssues": true}, 200)
	if thread := call(t, a, "Alice", other, nil, 200); encoded(thread["commands"]) != `["reply","working","resolved"]` {
		t.Fatal("missing delegated actions")
	}
	call(t, a, "Alice", other, M{"message": "pris en charge"}, 200)
	call(t, a, "Admin", "community/role", M{"role": "manager", "quota": 2, "user": 2, "localIssues": false}, 200)
	call(t, a, "Alice", other, nil, 404)
	state := call(t, a, "Admin", "state", nil, 200)
	for _, secret := range []string{"lecteur@example.org", "liseuse@example.com", "lou@example.org"} {
		if strings.Contains(encoded(state), secret) {
			t.Fatal("private email leaked")
		}
	}
	if !strings.Contains(encoded(state), "l•••@e•••") {
		t.Fatal("missing masked mail")
	}
	call(t, a, "Admin", "recipients/5", M{"address": ""}, 403)
}
