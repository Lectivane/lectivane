package core

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAutomaticLoginRoutesOnlyKnownUniqueIdentities(t *testing.T) {
	ctx := t.Context()
	s := startDB(t)
	a := &App{Store: s, runtimeState: newRuntime(), hashSlots: make(chan struct{}, 2), limits: make(map[string]limitBucket)}
	defer a.client.CloseIdleConnections()
	var tried, other atomic.Int32
	var changed atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login":
			tried.Add(1)
			fmt.Fprint(w, `{"accessToken":"fake"}`)
		case "/api/v1/users/me":
			if changed.Load() {
				fmt.Fprint(w, `{"id":999,"username":"Marie"}`)
				return
			}
			fmt.Fprint(w, `{"id":7,"username":"Marie"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { other.Add(1); http.NotFound(w, r) }))
	defer second.Close()
	config := func(id, base string) {
		t.Helper()
		if err := s.put(ctx, id, M{"enabled": true, "allowLogin": true, "url": base}); err != nil {
			t.Fatal(err)
		}
	}
	config("grimmory", srv.URL)
	config("kavita", second.URL)
	add := func(provider, base, sub, name string) int64 {
		t.Helper()
		var uid int64
		if e := a.write(ctx, func(tx *sql.Tx) error {
			var err error
			uid, err = createLibraryReader(tx, provider, base, sub, name)
			return err
		}); e != nil {
			t.Fatal(e)
		}
		return uid
	}
	uid := add("grimmory", srv.URL, "7", "Marie")
	hash, e := password("local-test-pass", random())
	if e != nil {
		t.Fatal(e)
	}
	if e = a.exec(ctx, "UPDATE users SET password=? WHERE id=2", hash); e != nil {
		t.Fatal(e)
	}
	check := func(name, pass, provider string, want int64, calls int32) {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/login", strings.NewReader(encoded(M{"name": name, "password": pass, "loginProvider": provider})))
		w := httptest.NewRecorder()
		err := a.post(w, r, "login")
		if tried.Load() != calls || other.Load() != 0 {
			t.Fatalf("unexpected server contact for %s: %d / %d", name, tried.Load(), other.Load())
		}
		if want == 0 {
			if err == nil || err.Error() != loginDenied.msg || len(w.Result().Cookies()) != 0 {
				t.Fatalf("rejected %s: %v", name, err)
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range w.Result().Cookies() {
			r.AddCookie(c)
		}
		if u, e := a.identity(r); e != nil || u.ID != want {
			t.Fatal(u, e)
		}
	}
	check("alice", "local-test-pass", "auto", 2, 0)
	check("Inconnu", "invalid-pass", "auto", 0, 0)
	check("Marie", "LV-test-local", "auto", 0, 0)
	check("marie", "valid-pass", "auto", uid, 1)
	changed.Store(true)
	check("Marie", "other-pass", "auto", 0, 2)
	changed.Store(false)
	config("grimmory", second.URL)
	check("Marie", "valid-pass", "auto", 0, 2)
	config("grimmory", srv.URL)
	if err := a.exec(ctx, "UPDATE users SET enabled=0 WHERE id=?", uid); err != nil {
		t.Fatal(err)
	}
	check("Marie", "valid-pass", "auto", 0, 2)
	if err := a.exec(ctx, "UPDATE users SET enabled=1 WHERE id=?", uid); err != nil {
		t.Fatal(err)
	}
	add("kavita", second.URL, "8", "Marie")
	check("Marie", "valid-pass", "auto", 0, 2)
	check("Marie", "valid-pass", "grimmory", uid, 3)
	add("kavita", second.URL, "9", "Alice")
	check("Alice", "local-test-pass", "auto", 0, 3)
	check("Alice", "local-test-pass", "", 2, 3)
}
