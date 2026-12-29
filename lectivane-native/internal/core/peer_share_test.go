package core

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestPeerSharingLabels(t *testing.T) {
	for _, lang := range []string{"fr", "en", "es", "it", "pt"} {
		p := panel{lang: lang}
		p.primaryLibraries(nil, false)
		card := p.String()
		view := peerPanel(lang, nil, false, "")
		grant := peerPanel(lang, nil, true, "")
		for _, label := range []string{"Accès de mes lecteurs", "Partager mon catalogue avec un autre serveur Lectivane"} {
			if !strings.Contains(card, p.label(label)) || (lang != "fr" && strings.Contains(card, label)) {
				t.Errorf("missing sharing action %s %s", lang, label)
			}
		}
		if !strings.Contains(view, p.label("Accès de mes lecteurs")) || strings.Contains(view, `name="files"`) ||
			!strings.Contains(grant, `name="files">`) || strings.Contains(card, `data-form="peerGrant"`) {
			t.Errorf("%s: check sharing instructions and default permissions", lang)
		}
	}
}

func grantPeer(t *testing.T, a *App, name string, files bool) string {
	t.Helper()
	res := call(t, a, "Admin", "peer/grants", M{"action": "create", "label": name, "files": files}, 200)
	key := regexp.MustCompile("lvshare_[0-9a-f]{64}").FindString(str(res, "html"))
	if key == "" || strings.Contains(encoded(call(t, a, "Admin", "forms/peer", nil, 200)), key) {
		t.Fatal("key must appear exactly once")
	}
	return key
}

func TestPeerLibraries(t *testing.T) {
	ctx := t.Context()
	source, receiver := communityApp(t), communityApp(t)
	srv := httptest.NewServer(source)
	defer srv.Close()
	for _, who := range []string{"Alice", "Bob", "Lecteur"} {
		call(t, source, who, "forms/peer", nil, 403)
		call(t, source, who, "peer/grants", M{"action": "create", "label": "A", "files": false}, 403)
	}
	call(t, source, "Admin", "peer/grants", M{"action": "create", "label": "test", "files": true}, 403)
	catalog := grantPeer(t, source, "Catalogue", false)
	call(t, source, "Admin", "community/local", M{"shareFiles": true}, 200)
	key := grantPeer(t, source, "Partage", true)
	contents := map[string][]byte{"epub": fixtureArchive(t, true), "pdf": []byte("%PDF-1.6\n/Title(Le phare) /Author(Test)\n%%EOF\n")}
	for ext, data := range contents {
		d := uploadFixture(t, source, "Admin", "secret-path."+ext, data, 200)
		post := M{"token": d["token"], "book": d["book"], "kind": "book"}
		if ext == "epub" {
			post["cover"] = "embedded"
		}
		result := call(t, source, "Admin", "deposits/confirm", post, 200)
		if str(result, "id") == "" {
			t.Fatal("deposit not confirmed")
		}
	}
	uploadFixture(t, source, "Admin", "private.pdf", []byte("%PDF-1.6\n/Title(Brouillon) /Author(Test)\n%%EOF\n"), 200)
	seedAnalysis(t, source, 2)
	if e := source.exec(ctx, "INSERT INTO library(origin,book_id,format) VALUES('personal:1','dune','book'),('local','dune','book')"); e != nil {
		t.Fatal(e)
	}
	if _, _, err := source.inventory(ctx, "lectivane", M{"url": srv.URL, "key": key}, true); err == nil {
		t.Fatal("self connection")
	}
	books, _, err := receiver.inventory(ctx, "lectivane", M{"url": srv.URL, "key": catalog}, false)
	if err != nil || len(books) != 2 || strings.Contains(encoded(books), "opdsFiles") {
		t.Fatal("metadata only", len(books), err)
	}
	res := call(t, receiver, "Alice", "community/server", M{"provider": "lectivane", "url": srv.URL, "label": "Lecture", "receive": true}, 200)
	id := str(res, "id")
	if !namedServer(id) || yes(res["approved"]) {
		t.Fatal("ordinary library approval expected")
	}
	cfg := M{"key": key, "enabled": true, "shareFiles": true, "allowLogin": true, "syncMinutes": 0}
	conn := M{"id": id, "config": cfg}
	call(t, receiver, "Alice", "community/connection", conn, 403)
	call(t, receiver, "Admin", "community/access", M{"id": id, "manager": 2, "revision": 1}, 200)
	call(t, receiver, "Bob", "community/connection", conn, 403)
	call(t, receiver, "Alice", "community/connection", combine(conn, M{"test": true}), 200)
	call(t, receiver, "Alice", "community/connection", conn, 200)
	if yes(receiver.config(id)["allowLogin"]) {
		t.Fatal("library is not a login provider")
	}
	for range 2 {
		if n, e := receiver.syncInventory(ctx, id); e != nil || n != 2 {
			t.Fatal(n, e)
		}
	}
	for _, who := range []string{"Admin", "Alice", "Bob", "Lecteur"} {
		state := encoded(call(t, receiver, who, "state?forms=lazy", nil, 200))
		if strings.Contains(state, key) || strings.Contains(state, "private.pdf") || strings.Contains(state, "secret-path") || strings.Contains(state, "/api/peer/") {
			t.Fatal("private fields exposed", who)
		}
	}
	if page, e := receiver.peerCatalogue(ctx, "", true); e != nil || len(page.Items) != 0 {
		t.Fatal("must not relay another instance", e)
	}
	for ext, data := range contents {
		ref := digest(string(data))
		book := id + ":" + ref
		url := "library/files?origin=" + id + "&format=book&id=" + book
		files := asList(call(t, receiver, "Lecteur", url, nil, 200)["files"])
		if len(files) != 1 || str(obj(files[0]), "ext") != ext {
			t.Fatal("files", ext, len(files))
		}
		get := func(path string) *httptest.ResponseRecorder {
			r := httptest.NewRequest(http.MethodGet, "/api/"+path, nil)
			r.Header.Set("X-Lectivane-Proxy", receiver.cfg.Proxy)
			r.Header.Set("X-Lectivane-User", "Lecteur")
			w := httptest.NewRecorder()
			receiver.ServeHTTP(w, r)
			return w
		}
		file := get("library/file?origin=" + id + "&format=book&id=" + book + "&ref=" + str(obj(files[0]), "ref"))
		if file.Code != 200 || !bytes.Equal(file.Body.Bytes(), data) {
			t.Fatal("download", ext, file.Code)
		}
		if ext == "epub" {
			cover := get("covers/" + book)
			if cover.Code != 200 || http.DetectContentType(cover.Body.Bytes()) != "image/jpeg" {
				t.Fatal("cover", cover.Code)
			}
		}
		if _, _, e := request(ctx, receiver.client, srv.URL+peerPath+"file/"+ref, headers{"X-Api-Key": catalog}, nil); safeError(e) != "HTTP 403" {
			t.Fatal("metadata grant allowed file", e)
		}
	}
	block := combine(cfg, M{"shareFiles": false})
	call(t, receiver, "Alice", "community/connection", M{"id": id, "config": block}, 200)
	for _, data := range contents {
		if len(asList(call(t, receiver, "Lecteur", "library/files?origin="+id+"&format=book&id="+id+":"+digest(string(data)), nil, 200)["files"])) > 0 {
			t.Fatal("reader setting ignored")
		}
	}
	call(t, source, "Admin", "community/local", M{"shareFiles": false}, 200)
	if _, _, e := request(ctx, receiver.client, srv.URL+peerPath+"file/"+digest(string(contents["pdf"])), headers{"X-Api-Key": key}, nil); safeError(e) != "HTTP 403" {
		t.Fatal("global sharing disabled", e)
	}
	call(t, source, "Admin", "peer/grants", M{"action": "revoke", "id": 2, "confirm": true}, 200)
	if _, err := receiver.syncInventory(ctx, id); err == nil {
		t.Fatal("revocation ignored")
	}
	var n int
	if e := receiver.db.QueryRow("SELECT count(*) FROM library WHERE origin=?", id).Scan(&n); e != nil || n != 2 {
		t.Fatal("failed sync erased inventory", e)
	}
	if _, _, e := receiver.inventory(ctx, "lectivane", M{"url": srv.URL, "key": catalog}, true); e != nil {
		t.Fatal("independent access revoked", e)
	}
}

func TestPeerRejectsUntrustedResponses(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	key := "lvshare_" + random()
	ref := digest("original")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bad/api/peer/v1/catalog":
			send(w, 200, peerPage{Source: digest("peer"), Items: []peerBook{}, Next: ref})
		case "/redirect/api/peer/v1/catalog":
			http.Redirect(w, r, "/wrong", http.StatusFound)
		case "/wrong":
			t.Error("followed a redirect")
		case "/file":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("modified"))
		default:
			t.Error("unexpected request", r.URL.Path)
		}
	}))
	defer srv.Close()
	for _, path := range []string{"/bad", "/redirect"} {
		if _, _, err := a.peerInventory(ctx, M{"url": srv.URL + path, "key": key}, false); err == nil {
			t.Fatal("invalid catalogue accepted", path)
		}
	}
	asset := libraryAsset{row: M{"bytes": 8}, config: M{"key": key}, uri: srv.URL + "/file", ext: "txt", expectedDigest: ref}
	_, closeFile, err := a.openAsset(ctx, &asset, 100)
	if closeFile != nil {
		closeFile()
	}
	if err != conflict("Fichier modifié depuis son téléchargement.") {
		t.Fatal("file of equal size must be rejected", err)
	}
	if paths, err := filepath.Glob(filepath.Join(a.cfg.Downloads, ".lecture-*")); err != nil || len(paths) != 0 {
		t.Fatal("temporary file not removed", err)
	}
}

func TestPeerPagination(t *testing.T) {
	a, b := communityApp(t), communityApp(t)
	ctx := t.Context()
	srv := httptest.NewServer(a)
	defer srv.Close()
	cfg := M{"url": srv.URL, "key": grantPeer(t, a, "B", false)}
	for i := range peerLimit + 1 {
		id := fmt.Sprintf("deposit:%d", i)
		data := fmt.Sprintf("Local %d", i)
		name := data + ".txt"
		if e := os.WriteFile(filepath.Join(a.cfg.Downloads, name), []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
		if e := a.saveBooks(ctx, []M{{"id": id, "title": data, "private": "private-token", "opdsCover": "http://invalid.local/private-token"}}); e != nil {
			t.Fatal(e)
		}
		if e := a.exec(ctx, `INSERT INTO library VALUES('local',?,'book')`, id); e != nil {
			t.Fatal(e)
		}
		if e := a.exec(ctx, `INSERT INTO requests(id,user_id,book_id,format,status,filename,bytes) VALUES(?,1,?,'book','done',?,?)`, i+1, id, name, len(data)); e != nil {
			t.Fatal(e)
		}
		if e := a.exec(ctx, `INSERT INTO checksums VALUES(?,?)`, i+1, digest(data)); e != nil {
			t.Fatal(e)
		}
	}
	books, _, e := b.inventory(ctx, "lectivane", cfg, false)
	if e != nil || len(books) != peerLimit+1 || strings.Contains(encoded(books), "private-token") {
		t.Fatal(len(books), e)
	}
	if _, _, e := request(ctx, b.client, srv.URL+peerPath+"catalog", nil, nil); safeError(e) != "HTTP 401" {
		t.Fatal("anonymous", e)
	}
	for _, raw := range []string{"http://public.example.org", "https://user@site.invalid", "file://host/catalog"} {
		if _, err := b.serviceConfig("lectivane", combine(cfg, M{"url": raw, "enabled": true})); err == nil {
			t.Fatal("address", raw)
		}
	}
}
