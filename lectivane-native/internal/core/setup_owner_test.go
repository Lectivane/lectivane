package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func setupRequest(a *App, name, token string) *httptest.ResponseRecorder {
	body := encoded(M{"name": name, "password": random(), "token": token, "admin": false})
	r := httptest.NewRequest(http.MethodPost, "/api/setup", strings.NewReader(body))
	r.Header.Set("X-Lectivane", "1")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}

func TestFirstAccountOwner(t *testing.T) {
	s := testStore(t)
	t.Cleanup(s.Close)
	cfg := Config{Offline: true, Setup: random(), Proxy: random(), Downloads: t.TempDir()}
	start := func() *App {
		t.Helper()
		a, err := Start(t.Context(), s, cfg, fstest.MapFS{})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := start()
	defer func() { a.Close() }()
	if w := setupRequest(a, "Erreur", random()); w.Code != 403 {
		t.Fatal("invalid installation code", w.Code)
	}
	if w := setupRequest(a, "A", cfg.Setup); w.Code != 400 {
		t.Fatal("invalid login", w.Code)
	}
	w := setupRequest(a, "Camille", cfg.Setup)
	if w.Code != 200 {
		t.Fatal("first account", w.Code)
	}
	var key string
	for _, c := range w.Result().Cookies() {
		if c.Name == cookie {
			key = c.Value
		}
	}
	check := func() {
		t.Helper()
		state := callWithAuth(t, a, "", key, "state", nil, 200)
		u := obj(state["user"])
		if str(u, "role") != "owner" || str(u, "name") != "Camille" || state["setup"] != false {
			t.Fatal("first session did not receive ownership")
		}
		var owners int
		if err := s.db.QueryRowContext(t.Context(), "SELECT count(*) FROM instance_owner WHERE singleton=1 AND user_id=?", number(u["id"])).Scan(&owners); err != nil || owners != 1 {
			t.Fatal("incorrect owner binding", err)
		}
	}
	check()
	if w := setupRequest(a, "Autre", cfg.Setup); w.Code != 409 {
		t.Fatal("second setup", w.Code)
	}
	callWithAuth(t, a, "", key, "users", M{"name": "Gestion", "password": random(), "admin": true}, 200)
	callWithAuth(t, a, "", key, "users", M{"name": "Lecteur", "password": random()}, 200)
	for login, role := range map[string]string{"Gestion": "manager", "Lecteur": "reader"} {
		if str(obj(call(t, a, login, "state", nil, 200)["user"]), "role") != role {
			t.Fatal("unexpected role for", login)
		}
		call(t, a, login, "community/role", M{"user": 3, "role": "manager", "quota": 1}, 403)
	}
	a.Close()
	a = start()
	check()
}

func TestFirstAccountRollback(t *testing.T) {
	s := testStore(t)
	defer s.Close()
	a, err := Start(t.Context(), s, Config{Offline: true}, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	// Simulate failure after writing the user and the unique owner binding.
	if err := s.exec(t.Context(), "ALTER TABLE community_events RENAME TO events_unavailable"); err != nil {
		t.Fatal(err)
	}
	w := setupRequest(a, "Camille", "")
	if w.Code != 500 || len(w.Result().Cookies()) != 0 || a.ownerID.Load() != 0 {
		t.Fatal("failed setup exposed an owner or a session", w.Code)
	}
	var count int
	if err := s.db.QueryRowContext(t.Context(), "SELECT (SELECT count(*) FROM users)+(SELECT count(*) FROM instance_owner)+(SELECT count(*) FROM sessions)").Scan(&count); err != nil || count != 0 {
		t.Fatal("failed setup persisted partial data", count, err)
	}
	if err := s.exec(t.Context(), "ALTER TABLE events_unavailable RENAME TO community_events"); err != nil {
		t.Fatal(err)
	}
	if w := setupRequest(a, "Sacha", ""); w.Code != 200 || a.ownerID.Load() == 0 {
		t.Fatal("cannot retry setup", w.Code)
	}
}

func TestFirstAccountConcurrentSetup(t *testing.T) {
	s := testStore(t)
	defer s.Close()
	cfg := Config{Offline: true, Setup: random(), Proxy: random()}
	a, err := Start(t.Context(), s, cfg, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	type result struct {
		name string
		code int
	}
	replies := make(chan result, 2)
	for _, name := range []string{"Camille", "Sacha"} {
		go func() { replies <- result{name, setupRequest(a, name, cfg.Setup).Code} }()
	}
	winner, other := <-replies, <-replies
	if other.code == 200 {
		winner, other = other, winner
	}
	if winner.code != 200 || other.code != 409 {
		t.Fatal("concurrent setup", winner.code, other.code)
	}
	var count int
	if err := s.db.QueryRowContext(t.Context(), "SELECT count(*) FROM users").Scan(&count); err != nil || count != 1 {
		t.Fatal("unexpected account count", count, err)
	}
	if str(obj(call(t, a, winner.name, "state", nil, 200)["user"]), "role") != "owner" {
		t.Fatal("winner not bound to owner")
	}
}

func TestLegacyAdminKeepsRole(t *testing.T) {
	a := testApp(t)
	if w := setupRequest(a, "Autre", ""); w.Code != 409 {
		t.Fatal("setup on existing instance", w.Code)
	}
	u := obj(call(t, a, "Admin", "state", nil, 200)["user"])
	if !yes(u["admin"]) || str(u, "role") == "owner" {
		t.Fatal("existing admin changed")
	}
}
