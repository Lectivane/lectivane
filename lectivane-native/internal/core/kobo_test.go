package core

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func koboCall(t *testing.T, a *App, method, path string, headers map[string]string, want int) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, nil)
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("Kobo %s => %d, want %d", method, w.Code, want)
	}
	return w
}

func koboLocal(t *testing.T, a *App, content []byte) M {
	t.Helper()
	if err := os.WriteFile(filepath.Join(a.cfg.Downloads, "demo.epub"), content, 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.exec(t.Context(), `INSERT INTO library VALUES('local','dune','book')`); err != nil {
		t.Fatal(err)
	}
	err := a.exec(t.Context(), `INSERT INTO requests(id,user_id,book_id,format,status,category,bytes,filename,updated) VALUES(20,4,'dune','book','done','book',?,'demo.epub',1)`, len(content))
	if err != nil {
		t.Fatal(err)
	}
	if err = a.exec(t.Context(), "INSERT INTO checksums VALUES(20,?)", digest(string(content))); err != nil {
		t.Fatal(err)
	}
	return M{"id": "dune", "origin": "local", "format": "book", "ref": digest("local:20:1")}
}

func koboPair(t *testing.T, a *App, who string) string {
	t.Helper()
	out := call(t, a, who, "kobo/pair", M{"confirm": true}, 200)
	if !strings.HasPrefix(str(out, "url"), "https://books.example.org/kobo/") {
		t.Fatal("missing device link")
	}
	return str(out, "url")
}

func TestKoboPersonalSync(t *testing.T) {
	a := communityAppAt(t, "https://books.example.org")
	ctx := t.Context()
	data := fixtureArchive(t, true)
	params := koboLocal(t, a, data)
	call(t, a, "", "kobo/pair", M{"confirm": true}, 401)
	for _, base := range []string{"", "https://127.0.0.1", "https://localhost", "http://books.example.org"} {
		t.Run("adresse "+base, func(t *testing.T) {
			call(t, communityAppAt(t, base), "Alice", "kobo/pair", M{"confirm": true}, 400)
		})
	}
	call(t, a, "Local", "kobo/add", params, 403)
	base := koboPair(t, a, "Local")
	call(t, a, "Local", "kobo/pair", M{"confirm": true}, 409)
	call(t, a, "Local", "kobo/add", combine(params, M{"format": "audio"}), 400)
	call(t, a, "Local", "kobo/add", combine(params, M{"ref": "invented"}), 404)
	call(t, a, "Local", "kobo/add", params, 200)
	call(t, a, "Local", "kobo/add", params, 409)
	state := call(t, a, "Local", "state", nil, 200)
	s := obj(state["kobo"])
	if !yes(s["linked"]) || len(asList(s["books"])) != 1 || strings.Contains(encoded(state), strings.TrimPrefix(base, a.koboBase())) {
		t.Fatal("state or secret exposure")
	}
	if err := a.exec(ctx, "UPDATE users SET enabled=0 WHERE id=4"); err != nil {
		t.Fatal(err)
	}
	koboCall(t, a, "GET", base+"/v1/library/sync", nil, 404)
	if err := a.exec(ctx, "UPDATE users SET enabled=1 WHERE id=4"); err != nil {
		t.Fatal(err)
	}
	init := koboCall(t, a, "GET", base+"/v1/initialization", map[string]string{"Host": "wrong.test"}, 200)
	if str(obj(decode(init.Body.String())["Resources"]), "library_sync") != base+"/v1/library/sync" || init.Header().Get("X-Kobo-Apitoken") == "" {
		t.Fatal("initialization")
	}
	koboCall(t, a, "POST", base+"/v1/auth/device", nil, 200)
	koboCall(t, a, "POST", base+"/v1/auth/refresh", map[string]string{"Origin": "https://elsewhere.test"}, 403)
	koboCall(t, a, "POST", "/api/kobo/pair", nil, 403)
	koboCall(t, a, "GET", base+"/api/state", nil, 404)
	sync := koboCall(t, a, "GET", base+"/v1/library/sync", nil, 200)
	var entries []M
	if e := json.Unmarshal(sync.Body.Bytes(), &entries); e != nil || len(entries) != 1 || strings.Contains(sync.Body.String(), "demo.epub") {
		t.Fatal("sync metadata")
	}
	entry := obj(entries[0]["NewEntitlement"])
	meta := obj(entry["BookMetadata"])
	id := str(meta, "RevisionId")
	if id == "" || str(obj(entry["BookEntitlement"]), "Id") != id || str(meta, "Title") != "Dune" {
		t.Fatal("wrong book")
	}
	cursor := sync.Header().Get(koboSyncHeader)
	next := koboCall(t, a, "GET", base+"/v1/library/sync", map[string]string{koboSyncHeader: cursor}, 200)
	if cursor == "" || strings.TrimSpace(next.Body.String()) != "[]" {
		t.Fatal("duplicate reminder")
	}
	koboCall(t, a, "GET", base+"/v1/library/"+id+"/metadata", nil, 200)
	cover := koboCall(t, a, "GET", base+"/covers/"+id+"/200/320/image.jpg", nil, 200)
	if cover.Header().Get("Content-Type") != "image/jpeg" || cover.Body.Len() == 0 {
		t.Fatal("missing cover")
	}
	file := "/download/" + id + ".epub"
	downloads := asList(meta["DownloadUrls"])
	if len(downloads) != 2 || str(obj(downloads[0]), "Url") != base+file {
		t.Fatal("file URLs")
	}
	for _, other := range []string{"Admin", "Alice", "Bob"} {
		peer := koboPair(t, a, other)
		koboCall(t, a, "GET", peer+file, nil, 404)
		koboCall(t, a, "GET", peer+"/v1/library/"+id+"/metadata", nil, 404)
		call(t, a, other, "kobo/remove", M{"id": id}, 200)
		if len(asList(call(t, a, other, "kobo", nil, 200)["items"])) != 0 {
			t.Fatal("foreign selection")
		}
		if other != "Admin" {
			call(t, a, other, "kobo/add", params, 404)
		}
	}
	koboCall(t, a, "HEAD", base+file, nil, 200)
	part := koboCall(t, a, "GET", base+file, map[string]string{"Range": "bytes=0-9"}, 206)
	item := func() M { return obj(asList(call(t, a, "Local", "kobo", nil, 200)["items"])[0]) }
	if !bytes.Equal(part.Body.Bytes(), data[:10]) || number(item()["sent"]) != 0 {
		t.Fatal("incomplete transfer")
	}
	full := koboCall(t, a, "GET", base+file, nil, 200)
	if !bytes.Equal(full.Body.Bytes(), data) || number(item()["sent"]) == 0 {
		t.Fatal("transfer")
	}
	fresh := str(call(t, a, "Local", "kobo/pair", M{"confirm": true, "paired": s["paired"]}, 200), "url")
	koboCall(t, a, "GET", base+file, nil, 404)
	if number(item()["sent"]) != 0 {
		t.Fatal("stale delivery indicator")
	}
	koboCall(t, a, "GET", fresh+file, nil, 200)
	call(t, a, "Local", "kobo/remove", M{"id": id}, 200)
	koboCall(t, a, "GET", fresh+file, nil, 404)
	if _, err := os.Stat(filepath.Join(a.cfg.Downloads, "demo.epub")); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Local", "kobo/add", params, 200)
	call(t, a, "Local", "kobo/revoke", M{"confirm": true, "paired": s["paired"]}, 409)
	if err := os.Remove(filepath.Join(a.cfg.Downloads, "demo.epub")); err != nil {
		t.Fatal(err)
	}
	if yes(item()["available"]) || strings.TrimSpace(koboCall(t, a, "GET", fresh+"/v1/library/sync", nil, 200).Body.String()) != "[]" {
		t.Fatal("missing local copy still offered")
	}
	summary, _ := a.koboSummary(ctx, 4)
	call(t, a, "Local", "kobo/revoke", M{"confirm": true, "paired": summary["paired"]}, 200)
	koboCall(t, a, "GET", fresh+"/v1/library/sync", nil, 404)
	if len(asList(call(t, a, "Local", "kobo", nil, 200)["items"])) != 0 {
		t.Fatal("orphaned selection")
	}
}

func TestKoboRemoteGrant(t *testing.T) {
	a := communityAppAt(t, "https://books.example.org")
	ctx := t.Context()
	data := fixtureArchive(t, true)
	var changed atomic.Bool
	var reads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/only.epub" || r.URL.Query().Get("secret") != "private" {
			t.Error("wrong remote file")
			w.WriteHeader(404)
			return
		}
		reads.Add(1)
		if changed.Load() {
			w.Write(append(bytes.Clone(data[:len(data)-1]), 1))
			return
		}
		w.Write(data)
	}))
	defer srv.Close()
	const origin = "grimmory-123456abcdef"
	const id = origin + ":7"
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(a.exec(ctx, `INSERT INTO community_servers(id,provider,label,manager,url,approved) VALUES(?,'grimmory','Test',2,?,1)`, origin, srv.URL))
	check(a.put(ctx, origin, M{"url": srv.URL, "enabled": true, "askFiles": true, "username": "service", "password": "service"}))
	check(a.exec(ctx, `INSERT INTO books VALUES(?,?,'plage','',1)`, id, encoded(M{"id": id, "title": "La plage", "formats": []string{"book"}})))
	check(a.exec(ctx, `INSERT INTO library VALUES(?,?,'book')`, origin, id))
	check(a.exec(ctx, `INSERT INTO library_files(origin,book_id,format,extension,url) VALUES(?,?,'book','epub',?)`, origin, id, srv.URL+"/only.epub?secret=private"))
	base := koboPair(t, a, "Local")
	check(a.exec(ctx, `INSERT INTO community_file_requests(user_id,origin,book_id,format,state,expires) VALUES(4,?,?,'book','allowed',?)`, origin, id, now()+day))
	files, e := a.availableFiles(ctx, user{ID: 4}, origin, id, "book")
	if e != nil || len(files) != 1 {
		t.Fatal("grant", e)
	}
	params := M{"origin": origin, "id": id, "format": "book", "ref": files[0].ref}
	call(t, a, "Local", "kobo/add", params, 200)
	list := call(t, a, "Local", "kobo", nil, 200)
	k := str(obj(asList(list["items"])[0]), "id")
	file := base + "/download/" + k + ".epub"
	koboToggle(t, a, "Local", true)
	place := base + "/v1/library/" + k + "/state"
	koboCall(t, a, "GET", place, nil, 200)
	putKoboReading(t, a, place, M{"EntitlementId": k, "CurrentBookmark": M{"ProgressPercent": 48, "LastModified": koboClock(now())}}, 200)
	sync := koboCall(t, a, "GET", base+"/v1/library/sync", nil, 200)
	if strings.Contains(sync.Body.String(), "secret") || strings.Contains(sync.Body.String(), srv.URL) || strings.Contains(encoded(list), srv.URL) {
		t.Fatal("upstream URL leaked")
	}
	head := koboCall(t, a, "HEAD", file, nil, 200)
	if head.Header().Get("Content-Length") != text(len(data)) || head.Body.Len() != 0 || reads.Load() != 1 {
		t.Fatal("remote probe triggered extra read or returned a wrong size")
	}
	koboCall(t, a, "GET", file, nil, 200)
	changed.Store(true)
	koboCall(t, a, "GET", file, nil, 404)
	changed.Store(false)
	check(a.exec(ctx, "UPDATE community_file_requests SET expires=1"))
	koboCall(t, a, "GET", place, nil, 404)
	putKoboReading(t, a, place, M{}, 404)
	koboCall(t, a, "GET", file, nil, 404)
	koboCall(t, a, "GET", base+"/covers/"+k+"/10/30/image.jpg", nil, 404)
	if strings.TrimSpace(koboCall(t, a, "GET", base+"/v1/library/sync", nil, 200).Body.String()) != "[]" {
		t.Fatal("expired grant")
	}
	items := asList(call(t, a, "Local", "kobo", nil, 200)["items"])
	if yes(obj(items[0])["available"]) || str(obj(items[0]), "title") != "" || obj(items[0])["progress"] != nil {
		t.Fatal("expired grant still offered")
	}
	if entries, e := os.ReadDir(a.cfg.Downloads); e != nil || len(entries) != 0 {
		t.Fatal("temporary file not cleaned")
	}
}

func TestKoboRejectProtected(t *testing.T) {
	a := communityAppAt(t, "https://books.example.org")
	koboPair(t, a, "Local")
	data := fixtureArchive(t, true)
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	reader, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil {
		t.Fatal(e)
	}
	for _, entry := range reader.File {
		if e := writer.Copy(entry); e != nil {
			t.Fatal(e)
		}
	}
	dst, e := writer.Create("META-INF/encryption.xml")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = io.WriteString(dst, "<encryption/>"); e != nil {
		t.Fatal(e)
	}
	if e = writer.Close(); e != nil {
		t.Fatal(e)
	}
	params := koboLocal(t, a, buf.Bytes())
	call(t, a, "Local", "kobo/add", params, 400)
}

func TestKoboImportedReaderAccess(t *testing.T) {
	a := communityAppAt(t, "https://books.example.org")
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	params := koboLocal(t, a, fixtureArchive(t, true))
	const origin = "grimmory-123456abcdef"
	const server = "https://grimmory.example.org"
	check(a.put(ctx, "communityLocal", M{"shareFiles": true}))
	check(a.put(ctx, origin, M{"url": server, "enabled": true, "allowLogin": true}))
	check(a.exec(ctx, "INSERT INTO community_servers(id,provider,label,manager,url,approved) VALUES(?,'grimmory','Test',2,?,1)", origin, server))
	check(a.exec(ctx, "INSERT INTO library_accounts VALUES(5,?,?,'u','Lou')", origin, server))
	check(a.exec(ctx, "INSERT OR REPLACE INTO policies(user_id,rules,daily) VALUES(5,?,3)", encoded(M{"book": "manual", "shelf": false})))
	key := random()
	check(a.exec(ctx, "INSERT INTO sessions VALUES(?,5,?)", digest(key), now()+day))
	base := str(callWithAuth(t, a, "", key, "kobo/pair", M{"confirm": true}, 200), "url")
	callWithAuth(t, a, "", key, "kobo/add", params, 200)
	items := asList(callWithAuth(t, a, "", key, "kobo", nil, 200)["items"])
	if len(items) != 1 {
		t.Fatal("reader without favourites must still have a private Kobo selection")
	}
	file := base + "/download/" + str(obj(items[0]), "id") + ".epub"
	koboCall(t, a, "GET", file, nil, 200)
	check(a.exec(ctx, "UPDATE policies SET rules=? WHERE user_id=5", encoded(M{"book": "deny", "manga": "deny", "bd": "deny", "shelf": false})))
	koboCall(t, a, "GET", file, nil, 404)
	if strings.TrimSpace(koboCall(t, a, "GET", base+"/v1/library/sync", nil, 200).Body.String()) != "[]" {
		t.Fatal("disabled category in sync")
	}
	check(a.exec(ctx, "UPDATE users SET enabled=0 WHERE id=2"))
	koboCall(t, a, "GET", base+"/v1/initialization", nil, 404)
	check(a.exec(ctx, "UPDATE users SET enabled=1 WHERE id=2"))
	koboCall(t, a, "GET", base+"/v1/initialization", nil, 200)
	check(a.put(ctx, origin, M{"url": server, "enabled": true, "allowLogin": false}))
	koboCall(t, a, "GET", base+"/v1/initialization", nil, 404)
}
