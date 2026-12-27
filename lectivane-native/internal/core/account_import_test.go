package core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func directoryTestApp(t *testing.T) *App {
	t.Helper()
	a := &App{Store: startDB(t), cfg: Config{Proxy: random()}, runtimeState: newRuntime(), hashSlots: make(chan struct{}, 2), limits: make(map[string]limitBucket)}
	a.ctx = t.Context()
	a.handler = a.routes(fstest.MapFS{"index.html": {Data: []byte("test")}})
	t.Cleanup(a.client.CloseIdleConnections)
	return a
}

func TestImportLibraryDirectory(t *testing.T) {
	a := directoryTestApp(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login":
			fmt.Fprint(w, `{"accessToken":"transient"}`)
		case "/api/v1/users", "/api/v1/users/me":
			if r.Header.Get("Authorization") != "Bearer transient" {
				t.Error("missing access token")
			}
			if r.URL.Path == "/api/v1/users/me" {
				fmt.Fprint(w, `{"id":11,"username":"Alice","admin":true}`)
				return
			}
			fmt.Fprint(w, `[{"id":11,"username":"Alice","admin":true,"email":"private@example.org","password":"ignored-secret"},{"id":12,"username":"Bert","active":false},{"id":13,"username":"Charlie"},{"username":"invalid"}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := t.Context()
	cfg := M{"enabled": true, "allowLogin": true, "url": srv.URL, "onlyImported": true}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(a.put(ctx, "grimmory", cfg))
	must(a.put(ctx, "bookorbit", cfg))
	params := M{"provider": "grimmory", "username": "Manager", "password": "temporary-password", "server": srv.URL}
	const preview = "account-import/preview"
	const confirm = "account-import/confirm"
	call(t, a, "", preview, params, 401)
	call(t, a, "Bob", preview, params, 403)
	call(t, a, "Bob", confirm, M{}, 403)
	call(t, a, "Admin", preview, combine(params, M{"server": "https://unexpected.invalid"}), 409)
	personalLogin := func() (user, error) {
		w := httptest.NewRecorder()
		err := a.libraryLogin(ctx, w, user{}, input{Name: "Alice", Password: "abc", LoginProvider: "grimmory"})
		if err != nil {
			return user{}, err
		}
		req := httptest.NewRequest("GET", "/api/state", nil)
		for _, c := range w.Result().Cookies() {
			req.AddCookie(c)
		}
		return a.identity(req)
	}
	if _, err := personalLogin(); err == nil {
		t.Fatal("unlisted reader")
	}
	p := call(t, a, "Admin", preview, params, 200)
	for _, s := range []string{"private@example.org", "ignored-secret", "temporary-password", "transient"} {
		if strings.Contains(encoded(p), s) {
			t.Fatal("sensitive field returned")
		}
	}
	rows := asList(p["entries"])
	if len(rows) != 3 || obj(rows[0])["status"] != "namesake" || obj(rows[1])["status"] != "inactive" || obj(rows[1])["key"] != nil || number(p["skipped"]) != 1 {
		t.Fatal(rows)
	}
	choose := func(p M) M {
		return M{"token": p["token"], "keys": []string{"0"}, "admin": true, "provider": "bookorbit", "login": "Bob"}
	}
	call(t, a, "Admin", confirm, M{"token": p["token"], "keys": []string{"0", "4"}}, 400)
	if _, err := personalLogin(); err == nil {
		t.Fatal("partial import")
	}
	p = call(t, a, "Admin", preview, params, 200)
	if number(call(t, a, "Admin", confirm, choose(p), 200)["added"]) != 1 {
		t.Fatal("incorrect count")
	}
	call(t, a, "Admin", confirm, choose(p), 409)
	u, err := personalLogin()
	must(err)
	if u.ID <= 3 || u.Library != "grimmory" || u.Admin != 0 {
		t.Fatal(u)
	}
	if str(obj(a.policy(u.ID)["rules"]), "book") != "request" {
		t.Fatal("unsafe approval")
	}
	if str(a.recipient(u.ID), "address") != "" {
		t.Fatal("email copied")
	}
	must(a.exec(ctx, "UPDATE users SET enabled=0 WHERE id=?", u.ID))
	p = call(t, a, "Admin", preview, params, 200)
	if obj(asList(p["entries"])[0])["status"] != "linked" {
		t.Fatal("duplicate profile")
	}
	if _, err = personalLogin(); err == nil {
		t.Fatal("disabled user")
	}
	p = call(t, a, "Admin", preview, combine(params, M{"provider": "bookorbit"}), 200)
	call(t, a, "Admin", confirm, choose(p), 200)
	var n int
	must(a.db.QueryRow("SELECT count(*) FROM library_accounts WHERE subject='11'").Scan(&n))
	if n != 2 {
		t.Fatal("merged two providers")
	}
	must(a.db.QueryRow("SELECT count(*) FROM users WHERE name='Alice' AND id=2 AND password='-'").Scan(&n))
	if n != 1 {
		t.Fatal("modified local user")
	}
	p = call(t, a, "Admin", preview, params, 200)
	must(a.put(ctx, "grimmory", combine(cfg, M{"url": "https://new.invalid"})))
	call(t, a, "Admin", confirm, choose(p), 409)
	must(a.put(ctx, "grimmory", cfg))
	call(t, a, "Admin", preview, params, 429)
	a.directories[1] = directoryPreview{token: str(p, "token"), provider: "grimmory", base: srv.URL, until: now() - 1}
	call(t, a, "Admin", confirm, choose(p), 409)
}

func TestOtherLibraryDirectories(t *testing.T) {
	a := directoryTestApp(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login", "/api/auth/login":
			fmt.Fprint(w, `{"accessToken":"web"}`)
		case "/api/v1/users", "/api/users":
			if r.Header.Get("Authorization") != "Bearer web" {
				t.Error("no BookOrbit auth")
			}
			if r.URL.Query().Get("page") == "0" {
				fmt.Fprint(w, `{"users":[{"id":"13","username":"A"}],"total":2}`)
			} else {
				fmt.Fprint(w, `{"users":[{"id":"14","username":"B","active":false}],"total":2}`)
			}
		case "/api/v2/users":
			if n, p, ok := r.BasicAuth(); !ok || n != "admin@test.invalid" || p != "password" {
				t.Error("wrong Komga credentials")
			}
			fmt.Fprint(w, `[{"id":"K-009","email":"a@example.org"}]`)
		case "/login":
			if r.UserAgent() != httpUserAgent() {
				t.Error("Calibre-Web session changed user agent")
			}
			if r.Method == "POST" {
				http.SetCookie(w, &http.Cookie{Name: "session", Value: "one"})
				http.Redirect(w, r, "/", http.StatusFound)
				return
			}
			fmt.Fprint(w, `<input name="csrf_token" value="x">`)
		case "/ajax/listusers":
			if _, err := r.Cookie("session"); err != nil {
				t.Error("no Calibre-Web session")
			}
			if r.URL.Query().Get("offset") == "0" {
				fmt.Fprint(w, `{"rows":[{"id":1,"name":"A"}],"total":2}`)
			} else {
				fmt.Fprint(w, `{"rows":[{"id":2,"name":"B"}],"total":2}`)
			}
		case "/legacy/api/auth/login":
			fmt.Fprint(w, `{"accessToken":"old"}`)
		case "/legacy/api/auth/me":
			fmt.Fprint(w, `{"id":"99","username":"C"}`)
		case "/k/api/Account/login":
			fmt.Fprint(w, `{"token":"kavita"}`)
		case "/k/api/users":
			if r.Header.Get("Authorization") != "Bearer kavita" || r.URL.Query().Get("includePending") != "false" {
				t.Error("Kavita members")
			}
			fmt.Fprint(w, `[{"id":6,"username":"A"},{"id":7,"username":"B","isPending":true}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	for _, id := range []string{"calibre", "komga", "kavita", "bookorbit"} {
		base := srv.URL
		if id == "kavita" {
			base += "/k"
		}
		rows, skipped, err := a.directory(t.Context(), id, base, "admin@test.invalid", "password")
		if err != nil || skipped != 0 || len(rows) == 0 {
			t.Fatal(id, err)
		}
		if id == "komga" {
			if rows[0].login != "a@example.org" || rows[0].subject != "K-009" {
				t.Fatal(rows)
			}
		} else if len(rows) != 2 || rows[1].inactive != (id != "calibre") {
			t.Fatal(id, rows)
		}
	}
	if sub, err := a.remoteSubject(t.Context(), "bookorbit", srv.URL+"/legacy", "C", "password"); err != nil || sub != "99" {
		t.Fatal("legacy login", err)
	}
}

func TestLinkedPersonalAccountNotOffered(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	a.cfg.Offline = false
	server := mockReadingServer(t, "test")
	id := registerMock(t, a, "Alice", server.URL, "test", 2, true)
	if err := a.exec(t.Context(), "INSERT INTO manager_links(server,manager,base,subject,login) VALUES(?,2,?,'10','Lou')", id, server.URL); err != nil {
		t.Fatal(err)
	}
	params := M{"provider": id, "username": "Manager", "password": "temporary-password", "server": server.URL}
	call(t, a, "Bob", "account-import/preview", params, 403)
	list := call(t, a, "Alice", "account-import/preview", params, 200)
	rows := asList(list["entries"])
	if len(rows) != 1 || !yes(obj(rows[0])["personal"]) || obj(rows[0])["key"] != nil || obj(rows[0])["subject"] != nil {
		t.Fatal("personal account not protected")
	}
}
