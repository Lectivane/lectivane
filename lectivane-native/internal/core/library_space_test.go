package core

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestStoragePreviewSafety(t *testing.T) {
	p := panel{lang: "fr"}
	p.storagePreview([]spaceItem{{ID: 1, Title: "<script>", Origin: `"><img>`, Author: "<b>", Bytes: 1500}, {ID: 2, Title: "Deuxième", Bytes: 300}})
	body := p.String()
	for _, part := range []string{"<script>", "<img>", "<b>", " checked"} {
		if strings.Contains(body, part) {
			t.Fatalf("unsafe storage preview %s", part)
		}
	}
	if !strings.Contains(body, `data-file-bytes="1800"`) || !strings.Contains(body, "&lt;script&gt;") || strings.Count(body, `name="copy"`) != 2 {
		t.Fatal("incorrect total or item count")
	}
}

func TestVerifiedCopiesAndFreeSpace(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	uid := user{ID: 1, Admin: 1}
	const pdf = "%PDF-fictitious"
	var ready atomic.Bool
	var reads atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/comic.pdf" {
			t.Error("unexpected operation")
			w.WriteHeader(403)
			return
		}
		reads.Add(1)
		if !ready.Load() {
			w.Write([]byte("%PDF-fictitiouX"))
			return
		}
		w.Write([]byte(pdf))
	}))
	defer remote.Close()
	a.client = remote.Client()
	src := shape(M{"id": "apple:77", "author": "André Franquin", "title": "Gaston - Tome 4 - Le bureau", "genre": "BD et mangas", "seriesNumber": "4", "formats": []string{"book"}})
	dest := shape(M{"id": "grimmory:77", "author": "Auteur inconnu", "title": "André Franquin - Gaston - Tome 4 - Le bureau [LV-71] (2019)", "seriesNumber": "4", "archiveShelf": "bd", "formats": []string{"book"}})
	if err := a.put(ctx, "grimmory", M{"enabled": true, "url": remote.URL, "shareFiles": true}); err != nil {
		t.Fatal(err)
	}
	if err := a.saveBooks(ctx, []M{src, dest}); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if err := a.exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO library(origin,book_id,format) VALUES('local','apple:77','book'),('grimmory','grimmory:77','book')")
	exec("INSERT INTO requests(id,user_id,book_id,format,status,category,bytes,filename,created,updated) VALUES(71,1,'apple:77','book','done','bd',?,'comic.pdf',1,1)", len(pdf))
	exec("INSERT INTO checksums VALUES(71,?)", digest(pdf))
	exec("INSERT INTO imports(request_id,target,destination,status,updated) VALUES(71,'grimmory','auto','confirmed',1)")
	exec("INSERT INTO library_files(origin,book_id,format,extension,url,bytes) VALUES('grimmory','grimmory:77','book','pdf',?,?)", remote.URL+"/comic.pdf", len(pdf))
	path := filepath.Join(a.cfg.Downloads, "comic.pdf")
	if err := os.WriteFile(path, []byte(pdf), 0600); err != nil {
		t.Fatal(err)
	}
	_, raw, err := a.library(ctx, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	var entries []entry
	if err = json.Unmarshal(raw, &entries); err != nil || len(entries) != 2 {
		t.Fatal(err, len(entries))
	}
	for _, r := range entries {
		book := decode(string(r.Book))
		if book["copyCategory"] != "bd" || book["title"] != src["title"] {
			t.Fatal("unmerged", book["title"], book["copyCategory"])
		}
	}
	preview := func(n int) []spaceItem {
		t.Helper()
		rows, err := a.spaceItems(ctx, uid, 0)
		if err != nil || len(rows) != n {
			t.Fatalf("expected %d, got %d: %v", n, len(rows), err)
		}
		return rows
	}
	call(t, a, "Alice", "library/space", nil, 403)
	const form = "library/space?view=form"
	call(t, a, "Alice", form, nil, 403)
	html := str(call(t, a, "Admin", form, nil, 200), "html")
	for _, part := range []string{`name="copy" value="71"`, `name="confirm" required`, `data-file-bytes="` + text(len(pdf)) + `"`, `data-origin="grimmory"`, `aria-live="polite"`, `disabled`} {
		if !strings.Contains(html, part) {
			t.Fatalf("missing storage control %s", part)
		}
	}
	if strings.Contains(html, remote.URL) || strings.Contains(html, "comic.pdf") || strings.Contains(html, digest(pdf)) {
		t.Fatal("private location or checksum in storage form")
	}
	rows := preview(1)
	if !strings.Contains(html, rows[0].Ref) {
		t.Fatal("confirmation not bound to the preview")
	}
	body := M{"id": 71, "ref": rows[0].Ref}
	call(t, a, "Admin", "library/space", body, 400)
	body["confirm"] = true
	call(t, a, "Local", "library/space", body, 403)
	exec("INSERT INTO mail_links VALUES('token',1,'digest',71,'{}',?)", now()+60000)
	if body := str(call(t, a, "Admin", form, nil, 200), "html"); strings.Contains(body, "<form") || !strings.Contains(body, "Aucune copie locale") {
		t.Fatal("offered a protected copy")
	}
	preview(0)
	call(t, a, "Admin", "library/space", body, 409)
	exec("DELETE FROM mail_links")
	if reads.Load() != 0 {
		t.Fatal("preview must not download")
	}
	call(t, a, "Admin", "library/space", body, 409)
	if data, err := os.ReadFile(path); err != nil || string(data) != pdf {
		t.Fatal("lost file")
	}
	ready.Store(true)
	call(t, a, "Admin", "library/space", body, 200)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("local file not removed")
	}
	if reads.Load() != 2 {
		t.Fatal("remote reads", reads.Load())
	}
	preview(0)
	var ok bool
	if err := a.db.QueryRow("SELECT (SELECT count(*) FROM library)=1 AND EXISTS(SELECT 1 FROM library WHERE origin='grimmory') AND EXISTS(SELECT 1 FROM requests WHERE id=71 AND released_at>0 AND filename IS NULL)").Scan(&ok); err != nil || !ok {
		t.Fatal("history or remote changed", err)
	}
	call(t, a, "Admin", "library/space", body, 409)
}
func TestImportedCopyRequiresConsistentEvidence(t *testing.T) {
	b := M{"title": "Les bulles", "author": "Lise Petit", "seriesNumber": "4", "isbn": "9782221127483"}
	c := copyIndex{deliveries: map[string]deliveredCopy{"grimmory:2": {b, "book", "bd"}}}
	for _, different := range []M{{"author": "Autre personne"}, {"seriesNumber": "5"}, {"title": "Lise Petit - Autre livre [LV-2]"}, {"archiveShelf": "manga"}, {"isbn": "9782221127484"}} {
		rec := entry{Format: "book", Origin: "grimmory", Book: []byte(encoded(combine(M{"title": "Lise Petit - Les bulles [LV-2]"}, different)))}
		c.project(&rec)
		if decode(string(rec.Book))["copyCategory"] != nil {
			t.Fatal(different)
		}
	}
	category, _ := transferKind(M{"format": "book", "category": "bd", "classified_by": "label", "classification": "{\"enabled\":true}"}, M{}, M{}, "04.pdf")
	if category != "bd" {
		t.Fatal(category)
	}
}
func TestOwnerRolesAtCreationAndAfter(t *testing.T) {
	a := communityApp(t)
	newUser := M{"name": "Bibliothecaire", "password": "Fixture-password-102", "admin": true, "managerQuota": 4}
	call(t, a, "Alice", "users", newUser, 403)
	call(t, a, "Admin", "users", combine(newUser, M{"managerQuota": 51}), 400)
	call(t, a, "Admin", "users", newUser, 200)
	var id int64
	if err := a.db.QueryRow("SELECT user_id FROM community_managers WHERE quota=4").Scan(&id); err != nil {
		t.Fatal(err)
	}
	change := M{"user": id, "role": "reader", "expectedRole": "manager"}
	call(t, a, "Admin", "community/role", change, 200)
	call(t, a, "Admin", "community/role", change, 409)
	change = M{"user": id, "role": "manager", "quota": 2, "expectedRole": "reader"}
	call(t, a, "Lecteur", "community/role", change, 403)
	call(t, a, "Admin", "community/role", change, 200)
	call(t, a, "Admin", "community/role", change, 409)
}
