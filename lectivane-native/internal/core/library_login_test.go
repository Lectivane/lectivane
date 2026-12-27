package core

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPersonalLibraryAPIs(t *testing.T) {
	a := testApp(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login", "/api/auth/login":
			if r.Method != "POST" {
				t.Error("expected login")
			}
			fmt.Fprint(w, `{"accessToken":"sample"}`)
		case "/api/v1/users/me", "/api/v1/auth/me", "/api/auth/me":
			if r.Header.Get("Authorization") != "Bearer sample" {
				t.Error("missing access token")
			}
			fmt.Fprint(w, `{"id":15,"username":"Marie","admin":true}`)
		case "/api/v2/users/me":
			name, pass, ok := r.BasicAuth()
			if !ok || name != "a@example.org" || pass != "test" {
				t.Error("incorrect basic auth")
			}
			fmt.Fprint(w, `{"id":"0123ABC","email":"a@example.org"}`)
		case "/api/Account/login":
			fmt.Fprint(w, `{"id":32,"username":"Marie","token":"sample"}`)
		case "/login":
			if r.Method == "GET" {
				fmt.Fprint(w, `<input name="csrf_token" value="x">`)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "test", Path: "/"})
			http.Redirect(w, r, "/", http.StatusFound)
		case "/me":
			if _, err := r.Cookie("session"); err != nil {
				t.Error(err)
			}
			fmt.Fprint(w, `<a id="top_user" href="/me">Marie</a><button id="btndeluser" data-value="93">`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	for id, want := range map[string]string{"grimmory": "15", "bookorbit": "15", "komga": "0123ABC", "kavita": "32", "calibre": "93"} {
		name := "Marie"
		if id == "komga" {
			name = "a@example.org"
		}
		sub, err := a.remoteSubject(t.Context(), id, srv.URL, name, "test")
		if err != nil || sub != want {
			t.Error(id, sub, err)
		}
	}
	if _, err := a.remoteSubject(t.Context(), "grimmory", srv.URL, "Autre", "test"); err == nil {
		t.Fatal("mismatched profile")
	}
	if _, err := a.remoteSubject(t.Context(), "calibre", srv.URL, "Autre", "test"); err == nil {
		t.Fatal("mismatched Calibre profile")
	}
}

func TestLibraryAccountIsolation(t *testing.T) {
	s := startDB(t)
	a := &App{Store: s, runtimeState: newRuntime(), hashSlots: make(chan struct{}, 2), limits: make(map[string]limitBucket)}
	defer a.client.CloseIdleConnections()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/auth/login" {
			fmt.Fprint(w, `{"accessToken":"librarytoken"}`)
			return
		}
		if r.URL.Path == "/api/v1/users/me" && r.Header.Get("Authorization") == "Bearer librarytoken" {
			fmt.Fprint(w, `{"username":"Admin","id":9,"admin":true}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	ctx := t.Context()
	cfg := M{"enabled": true, "url": srv.URL, "allowLogin": true}
	if _, err := a.serviceConfig("grimmory", combine(cfg, M{"url": "http://192.168.10.1"})); err == nil {
		t.Fatal("credentials in clear")
	}
	if err := a.put(ctx, "grimmory", cfg); err != nil {
		t.Fatal(err)
	}
	login := func(want int) *http.Request {
		r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"name":"Admin","password":"RemotePass","loginProvider":"grimmory","admin":true}`))
		w := httptest.NewRecorder()
		if err := a.post(w, r, "login"); err != nil {
			problem(w, err)
		}
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
		for _, c := range w.Result().Cookies() {
			r.AddCookie(c)
		}
		return r
	}
	r := login(200)
	u, err := a.identity(r)
	if err != nil || u.ID == 0 || u.ID == 1 || u.Admin != 0 || u.Library != "grimmory" {
		t.Fatal(u, err)
	}
	if u2, e := a.identity(login(200)); e != nil || u2.ID != u.ID {
		t.Fatal("duplicate account", u2, e)
	}
	var stored, rules string
	if err := a.db.QueryRow("SELECT password,rules FROM users JOIN policies ON users.id=policies.user_id WHERE users.id=?", u.ID).Scan(&stored, &rules); err != nil || stored != "!library" || str(decode(rules), "book") != "request" {
		t.Fatal(err)
	}
	if err := a.exec(ctx, "UPDATE users SET enabled=0 WHERE id=?", u.ID); err != nil {
		t.Fatal(err)
	}
	login(403)
	if err := a.exec(ctx, "UPDATE users SET enabled=1 WHERE id=?", u.ID); err != nil {
		t.Fatal(err)
	}
	if err := a.service(ctx, "grimmory", combine(cfg, M{"allowLogin": false})); err != nil {
		t.Fatal(err)
	}
	if x, err := a.identity(r); err != nil || x.ID != 0 {
		t.Fatal("old session", err)
	}
	login(403)
}

func TestImportedPasswordRotation(t *testing.T) {
	a := directoryTestApp(t)
	ctx := t.Context()
	var current atomic.Value
	current.Store("premier")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login":
			var payload M
			if json.NewDecoder(r.Body).Decode(&payload) != nil || str(payload, "username") != "Anna" || str(payload, "password") != current.Load().(string) {
				http.Error(w, "refused", http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"accessToken":"transient"}`))
		case "/api/v1/users/me":
			_, _ = w.Write([]byte(`{"id":11,"username":"Anna"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	if e := a.put(ctx, "grimmory", M{"enabled": true, "allowLogin": true, "onlyImported": true, "url": srv.URL}); e != nil {
		t.Fatal(e)
	}
	var uid int64
	if e := a.write(ctx, func(tx *sql.Tx) error {
		var err error
		uid, err = createLibraryReader(tx, "grimmory", srv.URL, "11", "Anna")
		return err
	}); e != nil {
		t.Fatal(e)
	}
	login := func(pass string, ok bool) *http.Request {
		w := httptest.NewRecorder()
		err := a.libraryLogin(ctx, w, user{}, input{Name: "Anna", Password: pass, LoginProvider: "grimmory"})
		if (err == nil) != ok {
			t.Fatalf("expected login %v, got %v", ok, err)
		}
		r := httptest.NewRequest("GET", "/api/state", nil)
		for _, c := range w.Result().Cookies() {
			r.AddCookie(c)
		}
		return r
	}
	old := login("premier", true)
	current.Store("nouveau")
	login("premier", false)
	fresh := login("nouveau", true)
	for _, r := range []*http.Request{old, fresh} {
		if u, e := a.identity(r); e != nil || u.ID != uid || u.Library != "grimmory" {
			t.Fatal("session invalid", e)
		}
	}
	if _, err := a.one(ctx, "SELECT id FROM users u WHERE id=? AND "+localActive, uid); err == nil {
		t.Fatal("remote reader eligible for local reset")
	}
	srv.Close()
	login("nouveau", false)
}
