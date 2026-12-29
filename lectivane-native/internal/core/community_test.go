package core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func communityApp(t *testing.T) *App {
	t.Helper()
	return communityAppAt(t, "")
}

func communityAppAt(t *testing.T, publicURL string) *App {
	t.Helper()
	s := startDB(t)
	a, e := Start(t.Context(), s, Config{
		Owner: "Admin", Proxy: random(), Offline: true, Downloads: t.TempDir(),
		Defaults: DeploymentDefaults{publicURL: publicURL},
	}, fstest.MapFS{})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(a.Close)
	for _, id := range []int{2, 3} {
		call(t, a, "Admin", "community/role", M{"user": id, "role": "manager", "quota": 2}, 200)
	}
	if e = a.exec(t.Context(), "INSERT INTO users(name,password,admin) VALUES('Local','-',0),('Lecteur','-',0)"); e != nil {
		t.Fatal(e)
	}
	return a
}

func sponsorReader(t *testing.T, a *App, uid int) {
	t.Helper()
	call(t, a, "Admin", "community/sponsor", M{"action": "assign", "user": uid, "manager": 2}, 200)
	call(t, a, "Alice", "community/sponsor", M{"action": "accept", "user": uid}, 200)
}
func TestCommunityFollowAndShare(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	a.cancel()
	a.wg.Wait()
	if e := a.exec(ctx, `INSERT INTO requests(id,user_id,book_id,format,status,category,filename,updated) VALUES(50,4,'dune','book','pending','book','private-copy.epub',?)`, now()); e != nil {
		t.Fatal(e)
	}
	follow := M{"request": 50}
	call(t, a, "Local", "community/follow", follow, 403)
	call(t, a, "Lecteur", "community/follow", follow, 200)
	call(t, a, "Lecteur", "community/follow", follow, 200)
	get := func(who string) []any { return asList(call(t, a, who, "state", nil, 200)["following"]) }
	brief := call(t, a, "Lecteur", "state?tasks=brief", nil, 200)
	linked := asList(brief["following"])
	if len(linked) != 1 || len(obj(linked[0])) != 1 || number(obj(linked[0])["id"]) != 50 || brief["fileRequests"] != nil {
		t.Fatal("unnecessary follower data")
	}
	for _, path := range []string{"activity?tasks=requests&filter=all", "state?tasks=requests&filter=all"} {
		page := obj(call(t, a, "Lecteur", path, nil, 200)["taskPage"])
		if len(asList(page["followed"])) != 1 || !strings.Contains(str(page, "html"), "Ne plus suivre") || strings.Contains(encoded(page), "private-copy") {
			t.Fatal("invalid follow list")
		}
		if other := obj(call(t, a, "Alice", path, nil, 200)["taskPage"]); other["followed"] != nil {
			t.Fatal("not a follower")
		}
	}
	rows := get("Lecteur")
	if len(rows) != 1 || len(get("Alice")) != 0 || strings.Contains(encoded(rows), "private-copy") || obj(rows[0])["user_id"] != nil {
		t.Fatal("private subscription", rows)
	}
	contents := "test"
	if e := os.WriteFile(filepath.Join(a.cfg.Downloads, "private-copy.epub"), []byte(contents), 0600); e != nil {
		t.Fatal(e)
	}
	if e := a.exec(ctx, `UPDATE requests SET status='done',bytes=4 WHERE id=50;INSERT INTO library(origin,book_id,format) VALUES('local','dune','book');INSERT INTO checksums VALUES(50,'test');`); e != nil {
		t.Fatal(e)
	}
	if obj(get("Lecteur")[0])["status"] != "done" {
		t.Fatal("missed update")
	}
	share := M{"shareFiles": true}
	call(t, a, "Alice", "community/local", share, 403)
	test := func(count int) {
		t.Helper()
		rows := asList(call(t, a, "Lecteur", "library/files?origin=local&id=dune&format=book", nil, 200)["files"])
		if len(rows) != count || (a.availableOrigin(ctx, 5, "dune", "book") != "") != (count > 0) {
			t.Fatal("file or alert access", rows, count)
		}
	}
	test(0)
	call(t, a, "Admin", "community/local", share, 200)
	test(1)
	sponsorReader(t, a, 5)
	call(t, a, "Alice", "community/reader", M{"user": 5, "action": "policy", "policy": M{"book": "deny", "audio": "request", "manga": "request", "bd": "request"}}, 200)
	test(0)
	call(t, a, "Admin", "community/local", M{"shareFiles": false}, 200)
	call(t, a, "Lecteur", "community/follow", M{"request": 50, "remove": true}, 200)
	if len(get("Lecteur")) != 0 {
		t.Fatal("unsubscribe")
	}
}
func mockReadingServer(t *testing.T, value string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/opds/catalog":
			_, p, _ := r.BasicAuth()
			if p != "secret"+value {
				w.WriteHeader(401)
				return
			}
			fmt.Fprint(w, `<feed><entry><id>urn:grimmory:book:916</id><title>Le phare</title><author><name>Test</name></author>
  <link rel="http://opds-spec.org/acquisition" href="/file" type="application/epub+zip"/>
  <link rel="http://opds-spec.org/image" href="/cover" type="image/jpeg"/></entry></feed>`)
		case "/file":
			w.Header().Set("Content-Type", "application/epub+zip")
			fmt.Fprint(w, "PK\x03\x04"+value)
		case "/cover":
			w.Header().Set("Content-Type", "image/jpeg")
			fmt.Fprint(w, "\xff\xd8\xff"+value)
		case "/api/v1/auth/login":
			fmt.Fprint(w, `{"accessToken":"fake"}`)
		case "/api/v1/users/me":
			fmt.Fprint(w, `{"id":10,"username":"Lou"}`)
		case "/api/v1/users":
			fmt.Fprint(w, `[{"id":10,"username":"Lou"}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}
func registerMock(t *testing.T, a *App, name, base, secret string, manager int, files bool) string {
	t.Helper()
	id := str(call(t, a, name, "community/server", M{"provider": "grimmory", "label": "Maison " + name, "url": base}, 200), "id")
	call(t, a, name, "community/connection", M{"id": id, "test": true}, 403)
	call(t, a, name, "community/access", M{"id": id, "manager": manager, "revision": 1}, 403)
	call(t, a, "Admin", "community/access", M{"id": id, "manager": manager, "receive": true, "revision": 1}, 200)
	c := M{"username": "reader", "password": "secret" + secret, "shareFiles": files, "enabled": true, "allowLogin": true, "syncMinutes": 0, "detectShelves": false}
	call(t, a, name, "community/connection", M{"id": id, "config": c}, 200)
	if n, e := a.syncInventory(t.Context(), id); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	return id
}

func TestCommunityReaderLoginModes(t *testing.T) {
	a := communityApp(t)
	srv := mockReadingServer(t, "a")
	id := registerMock(t, a, "Alice", srv.URL, "a", 2, false)
	if !yes(a.config(id)["onlyImported"]) {
		t.Fatal("New community servers must start by invitation")
	}
	enableMockRequests(a)
	change := func(who string, extra M, status int) {
		c := combine(M{"username": "reader", "enabled": true, "allowLogin": true, "syncMinutes": 0, "detectShelves": false}, extra)
		call(t, a, who, "community/connection", M{"id": id, "config": c}, status)
	}
	credentials := M{"loginProvider": id, "name": "Lou", "password": "mock"}
	call(t, a, "", "login", credentials, 403)
	change("Alice", M{"onlyImported": false}, 403)
	change("Alice", M{"loginURL": "https://other.invalid"}, 403)
	change("Admin", M{"onlyImported": "false"}, 400)
	change("Admin", M{"onlyImported": false, "loginURL": srv.URL + "/opds"}, 200)
	change("Alice", M{"shareFiles": true}, 200)
	if c := a.config(id); c["onlyImported"] != false || c["loginURL"] != srv.URL+"/opds" || loginServer(c) != srv.URL {
		t.Fatal("Delegate edits must keep the owner's login settings")
	}
	call(t, a, "", "login", credentials, 200)
	change("Admin", M{"onlyImported": true, "loginURL": ""}, 200)
	if c := a.config(id); !yes(c["onlyImported"]) || c["loginURL"] != "" {
		t.Fatal("Could not restore invitation mode and the main address")
	}
	// The profile already linked to this server retains access.
	call(t, a, "", "login", credentials, 200)
}

func TestCommunityOwner(t *testing.T) {
	ctx := t.Context()
	s, e := Open(ctx, t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	file := filepath.Join(t.TempDir(), "pw")
	if e = os.WriteFile(file, []byte(random()), 0600); e != nil {
		t.Fatal(e)
	}
	cfg := Config{Owner: "Proprietaire", Offline: true, OwnerPasswordFile: file, Proxy: random()}
	a, e := Start(ctx, s, cfg, fstest.MapFS{})
	if e != nil {
		t.Fatal(e)
	}
	if s := call(t, a, "Proprietaire", "state", nil, 200); obj(s["user"])["role"] != "owner" || s["setup"] != false {
		t.Error("wrong bootstrap role")
	}
	call(t, a, "Proprietaire", "users", M{"name": "Gestion", "password": random(), "admin": true}, 200)
	call(t, a, "Gestion", "users", M{"name": "Pirate", "password": random(), "admin": true}, 403)
	call(t, a, "Gestion", "users", M{"name": "Lecteur", "password": random()}, 200)
	call(t, a, "Gestion", "community/role", M{"user": 3, "role": "manager", "quota": 5}, 403)
	call(t, a, "Proprietaire", "community/role", M{"user": 1, "role": "reader"}, 403)
	a.Close()
	cfg.OwnerPasswordFile = "missing"
	a, e = Start(ctx, s, cfg, fstest.MapFS{})
	if e != nil {
		t.Fatal("secret used twice", e)
	}
	a.Close()
	cfg.Owner = "Gestion"
	if a, e = Start(ctx, s, cfg, fstest.MapFS{}); e == nil {
		a.Close()
		t.Fatal("owner changed on restart")
	}
}

func TestCommunityAccessByCopy(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	srv := mockReadingServer(t, "a")
	id := registerMock(t, a, "Alice", srv.URL, "a", 2, false)
	var book string
	if err := a.db.QueryRow("SELECT book_id FROM library WHERE origin=?", id).Scan(&book); err != nil {
		t.Fatal(err)
	}
	request := M{"origin": id, "book": book, "format": "book"}
	call(t, a, "Local", "community/request-file", request, 403)
	config := M{"username": "reader", "askFiles": true, "enabled": true, "syncMinutes": 0}
	call(t, a, "Alice", "community/connection", M{"id": id, "config": config}, 200)
	query := "origin=" + id + "&format=book&id=" + book
	files := func(user string) M { return call(t, a, user, "library/files?"+query, nil, 200) }
	if m := files("Local"); m["access"] != "ask" || len(asList(m["files"])) != 0 {
		t.Fatal(m)
	}
	call(t, a, "Local", "community/request-file", request, 200)
	call(t, a, "Local", "community/request-file", request, 409)
	if files("Local")["access"] != "pending" {
		t.Fatal("not pending")
	}
	reviews := func(name string) []any {
		return asList(obj(call(t, a, name, "state", nil, 200)["community"])["fileReviews"])
	}
	if len(reviews("Bob")) != 0 || len(reviews("Alice")) != 1 {
		t.Fatal("reviewer scope")
	}
	grant := M{"id": id, "ticket": obj(reviews("Alice")[0])["id"], "answer": "allowed"}
	dialog := "forms/space/grant/" + str(grant, "ticket")
	call(t, a, "Bob", dialog, nil, 404)
	call(t, a, "Lecteur", dialog, nil, 403)
	if html := str(call(t, a, "Alice", dialog, nil, 200), "html"); !strings.Contains(html, `data-form="cm-grant"`) || !strings.Contains(html, "Autoriser pendant 7 jours") {
		t.Error(html)
	}
	call(t, a, "Bob", "community/grant", grant, 403)
	call(t, a, "Alice", "community/grant", grant, 200)
	if html := str(call(t, a, "Alice", dialog, nil, 200), "html"); strings.Contains(html, `name="answer"`) || !strings.Contains(html, "Retirer l’accès") {
		t.Error(html)
	}
	call(t, a, "Alice", "community/grant", grant, 409)
	if a.availableOrigin(ctx, 4, book, "book") == "" || a.availableOrigin(ctx, 5, book, "book") != "" {
		t.Fatal("wrong notification scope")
	}
	items := asList(files("Local")["files"])
	if len(items) != 1 || len(asList(files("Lecteur")["files"])) != 0 || yes(obj(items[0])["mailAllowed"]) {
		t.Fatal("grant scope")
	}
	q := query + "&ref=" + str(obj(items[0]), "ref")
	getLibraryFile(t, a, "Local", q, 200)
	grant["answer"] = "revoke"
	call(t, a, "Alice", "community/grant", grant, 200)
	getLibraryFile(t, a, "Local", q, 404)
	if e := a.exec(ctx, "UPDATE community_file_requests SET expires=0"); e != nil {
		t.Fatal(e)
	}
	if files("Local")["access"] != "ask" {
		t.Fatal("expired access")
	}
	call(t, a, "Local", "community/request-file", request, 200)
	request["cancel"] = true
	call(t, a, "Local", "community/request-file", request, 200)
	if len(reviews("Alice")) != 0 {
		t.Fatal("stale request")
	}
}

func TestCommunityIsolation(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	left, right := mockReadingServer(t, "a"), mockReadingServer(t, "b")
	first := registerMock(t, a, "Alice", left.URL, "a", 2, true)
	second := registerMock(t, a, "Bob", right.URL, "b", 3, false)
	call(t, a, "Alice", "services/prowlarr", M{"enabled": false}, 403)
	call(t, a, "Alice", "community/connection", M{"id": second}, 403)
	call(t, a, "Alice", "community/sync", M{"id": second}, 403)
	call(t, a, "Alice", "community/reader", M{"user": 3, "action": "active", "enabled": false}, 403)
	sponsorReader(t, a, 4)
	call(t, a, "Alice", "community/reader", M{"user": 4, "action": "policy", "policy": M{"book": "auto", "audio": "deny"}}, 200)
	if obj(a.policy(4)["rules"])["audio"] != "deny" {
		t.Error("scoped policy")
	}
	call(t, a, "Bob", "community/reader", M{"user": 4, "action": "active", "enabled": false}, 403)
	call(t, a, "Bob", "community/reader", M{"user": 4, "action": "active", "enabled": true}, 403)
	call(t, a, "Lecteur", "community/reader", M{"user": 4, "action": "active", "enabled": false}, 403)
	call(t, a, "Bob", "community/server", M{"provider": "grimmory", "label": "Autre", "url": left.URL + "/"}, 409)
	call(t, a, "Admin", "community/role", M{"user": 2, "role": "manager", "quota": 1}, 200)
	call(t, a, "Alice", "community/server", M{"provider": "kavita", "label": "Autre", "url": "https://kavita.test"}, 409)
	s := call(t, a, "Local", "state", nil, 200)
	if s["community"] != nil || len(asList(s["library"])) != 2 || strings.Contains(encoded(s), "secreta") || strings.Contains(encoded(s), left.URL) {
		t.Fatal("leak or missing book")
	}
	byID := map[string]string{}
	for _, v := range asList(s["library"]) {
		row := obj(v)
		byID[str(row, "origin")] = str(obj(row["book"]), "id")
	}
	if byID[first] == byID[second] || !strings.HasPrefix(byID[first], first+":") {
		t.Fatal("remote IDs not scoped", byID)
	}
	q := "origin=" + first + "&format=book&id=" + byID[first]
	options := call(t, a, "Local", "library/files?"+q, nil, 200)
	files := asList(options["files"])
	if len(files) != 1 || yes(obj(files[0])["mailAllowed"]) {
		t.Fatal(options)
	}
	ref := str(obj(files[0]), "ref")
	if !strings.HasSuffix(getLibraryFile(t, a, "Local", q+"&ref="+ref, 200).Body.String(), "a") {
		t.Fatal("bad file")
	}
	call(t, a, "Local", "library/mail", M{"origin": first, "format": "book", "id": byID[first], "ref": ref}, 403)
	if len(asList(call(t, a, "Local", "library/files?origin="+second+"&id="+byID[second]+"&format=book", nil, 200)["files"])) != 0 {
		t.Fatal("catalogue only")
	}
	call(t, a, "Alice", "library/files?origin="+second+"&id="+byID[first]+"&format=book", nil, 403)
	// Two imported homonyms keep distinct login and reader administration rights.
	enableMockRequests(a)
	for i, id := range []string{first, second} {
		who := []string{"Alice", "Bob"}[i]
		data := M{"provider": id, "username": "manager", "password": "mock", "server": []string{left.URL, right.URL}[i]}
		p := call(t, a, who, "account-import/preview", data, 200)
		if len(asList(p["entries"])) != 1 {
			t.Fatal(p)
		}
		call(t, a, who, "account-import/confirm", M{"token": p["token"], "keys": []int{0}}, 200)
	}
	if _, e := a.resolveLogin(ctx, "Lou"); e == nil {
		t.Error("ambiguous login")
	}
	call(t, a, "Alice", "community/reader", M{"user": 7, "action": "active", "enabled": false}, 403)
	call(t, a, "Alice", "community/reader", M{"user": 6, "action": "active", "enabled": false}, 200)
	call(t, a, "Bob", "account-import/preview", M{"provider": first}, 403)
	call(t, a, "Admin", "account-import/preview", M{"provider": first}, 403)
	view := call(t, a, "Alice", "state", nil, 200)
	if strings.Contains(encoded(view), right.URL) || view["services"] != nil || len(asList(obj(view["community"])["servers"])) != 1 {
		t.Fatal("manager scope")
	}
	if err := a.exec(ctx, "INSERT INTO sessions VALUES('active-alice',2,?)", now()+day); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Admin", "community/role", M{"user": 2, "role": "reader"}, 409)
	call(t, a, "Admin", "community/role", M{"user": 2, "role": "reader", "confirmRemoval": true, "servers": 1, "readers": 1}, 200)
	call(t, a, "Alice", "community/sync", M{"id": first}, 403)
	if _, e := a.one(ctx, "SELECT token FROM sessions WHERE user_id=2"); e == nil {
		t.Fatal("revocation")
	}
	call(t, a, "Admin", "community/access", M{"id": first, "retire": true, "revision": 3}, 403)
	if len(asList(call(t, a, "Lecteur", "state", nil, 200)["library"])) != 1 {
		t.Fatal("retired server still visible")
	}
	getLibraryFile(t, a, "Local", q+"&ref="+ref, 404)
}

func TestCommunityIndependentImports(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	left, right := mockReadingServer(t, "a"), mockReadingServer(t, "b")
	first := registerMock(t, a, "Alice", left.URL, "a", 2, true)
	second := registerMock(t, a, "Bob", right.URL, "b", 3, false)
	configure := func(who, id, mode string) {
		call(t, a, who, "community/receive", M{"id": id, "decisions": M{"bd": mode}, "ownOnly": false, "config": M{"mode": "upload", "username": "user", "password": "testing", "routes": M{"bd": M{"mode": "library", "libraryId": "3", "pathId": "4"}}}}, 200)
	}
	a.cancel()
	a.wg.Wait()
	configure("Alice", first, "ask")
	configure("Bob", second, "auto")
	if e := a.exec(ctx, `INSERT INTO requests(id,user_id,book_id,format,status,category,filename,updated) VALUES(10,4,'dune','book','done','bd','test.pdf',?)`, now()); e != nil {
		t.Fatal(e)
	}
	enqueue := func() {
		if e := a.enqueueAutomatic(ctx, 10); e != nil {
			t.Fatal(e)
		}
	}
	enqueue()
	check := func(id, status string) M {
		t.Helper()
		r, e := a.one(ctx, "SELECT * FROM imports WHERE target=? AND request_id=10", id)
		if e != nil || r["status"] != status {
			t.Fatal(e, id, status, r)
		}
		return r
	}
	r := check(first, "offered")
	check(second, "queued")
	decision := M{"id": first, "request": 10, "accept": false, "updated": r["updated"]}
	call(t, a, "Bob", "community/decision", decision, 403)
	call(t, a, "Alice", "community/decision", decision, 200)
	call(t, a, "Alice", "community/decision", decision, 409)
	enqueue()
	check(first, "declined")
	job := check(second, "queued")
	if e := a.exec(ctx, "INSERT INTO library(origin,book_id,format) VALUES(?,'dune','book')", second); e != nil {
		t.Fatal(e)
	}
	if st, e := a.sendFile(ctx, job, 10, second, &deliveryBatch{}); e != nil || st.status != "present" {
		t.Fatal("duplicate sent", st, e)
	}
	configure("Bob", second, "off")
	if _, e := a.sendFile(ctx, job, 10, second, &deliveryBatch{}); e == nil {
		t.Error("stale authorization")
		// A second request is accepted, delayed by a stale catalogue, then
		// cancelled on handover. Never recycle destination credentials.
		if e := a.exec(ctx, `UPDATE services SET synced=NULL WHERE id=?;`, first); e != nil {
			t.Fatal(e)
		}
		if e := a.exec(ctx, `INSERT INTO requests(id,user_id,book_id,format,status,category,filename,updated) VALUES(11,5,'dune','book','done','bd','test.pdf',?)`, now()); e != nil {
			t.Fatal(e)
		}
		if e := a.enqueueAutomatic(ctx, 11); e != nil {
			t.Fatal(e)
		}
		get := func(status string) M {
			t.Helper()
			r, e := a.one(ctx, "SELECT status,updated FROM imports WHERE target=? AND request_id=11", first)
			if e != nil || r["status"] != status {
				t.Fatal(status, e, r)
			}
			return r
		}
		call(t, a, "Alice", "community/decision", M{"id": first, "request": 11, "accept": true, "updated": get("offered")["updated"]}, 200)
		get("deferred")
		if e := a.exec(ctx, "UPDATE imports SET status='running' WHERE request_id=11 AND target=?", first); e != nil {
			t.Fatal(e)
		}
		call(t, a, "Admin", "community/role", M{"user": 2, "role": "reader"}, 409)
		if e := a.exec(ctx, "UPDATE imports SET status='deferred' WHERE request_id=11 AND target=?", first); e != nil {
			t.Fatal(e)
		}
		call(t, a, "Admin", "community/role", M{"user": 2, "role": "reader"}, 200)
		get("declined")
		if len(a.config("send"+first)) != 0 {
			t.Fatal("old import configuration retained")
		}
	}
}
