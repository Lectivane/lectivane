package core

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Reusing a connection must never preserve a previous account or role.
func TestSessionReadRefreshesIdentity(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	key := random()
	exec := func(q string, args ...any) {
		t.Helper()
		if err := a.exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO sessions(token,user_id,expires) VALUES(?,?,?)", digest(key), 2, now()+60000)
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/state", nil)
	req.AddCookie(&http.Cookie{Name: cookie, Value: key})
	check := func(id int64, role string) {
		t.Helper()
		u, err := a.identity(req)
		if err != nil || u.ID != id || u.Role != role || u.Admin != 0 {
			t.Fatalf("id %d role %q admin %d: %v", u.ID, u.Role, u.Admin, err)
		}
	}
	check(2, "manager")
	exec("DELETE FROM community_managers WHERE user_id=2")
	check(2, "reader")
	exec("UPDATE users SET enabled=0 WHERE id=2")
	check(0, "")
	exec("UPDATE users SET enabled=1 WHERE id=2")
	check(2, "reader")
	exec("UPDATE sessions SET expires=? WHERE token=?", now()-1000, digest(key))
	check(0, "")
	exec("DELETE FROM sessions WHERE token=?", digest(key))
	check(0, "")
}

func TestReaderStateRespectsAccountChanges(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	exec := func(q string) {
		t.Helper()
		if err := a.exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO reading_languages(user_id,language) VALUES(4,'es');
 INSERT INTO recipients(user_id,address,device,automatic) VALUES(4,'local@example.org','device@example.org',1);
 INSERT INTO notification_watch_pauses VALUES(4);
 INSERT INTO policies(user_id,rules,daily) VALUES(4,'{"shelf":false}',7)`)
	check := func(who, lang, address string, enabled bool, daily int64) {
		t.Helper()
		data := call(t, a, who, "state?tasks=brief", nil, 200)
		mail := obj(data["mail"])
		if str(obj(data["discovery"]), "language") != lang || str(mail, "address") != address || yes(mail["automatic"]) != (address != "") || number(obj(data["policy"])["daily"]) != daily {
			t.Fatalf("mismatched settings for %s", who)
		}
		if yes(data["shelfEnabled"]) != enabled || yes(obj(data["kobo"])["canProgress"]) != enabled || yes(data["watchesPaused"]) == enabled {
			t.Fatalf("mismatched permissions for %s", who)
		}
		if address == "" && strings.Contains(encoded(data), "device@example.org") {
			t.Fatal("foreign device address")
		}
	}
	check("Local", "es", "local@example.org", false, 7)
	check("Lecteur", "any", "", true, 0)
	exec("DELETE FROM reading_languages WHERE user_id=4;DELETE FROM recipients WHERE user_id=4;DELETE FROM notification_watch_pauses WHERE user_id=4;DELETE FROM policies WHERE user_id=4")
	check("Local", "any", "", true, 0)
	exec("UPDATE users SET enabled=0 WHERE id=4")
	if _, err := a.readerOverview(ctx, 4); err != unauthorized {
		t.Fatalf("disabled account: %v", err)
	}
}

// Exercise the actual streams, including two devices on a single account.
// A distinct broadcast acts as a barrier, so checking silence needs no sleep.
func TestPrivateRefreshAudience(t *testing.T) {
	a := communityApp(t)
	server := httptest.NewServer(a)
	t.Cleanup(server.Close)
	client := server.Client()
	client.Timeout = 15 * time.Second
	stream := func(name string) *bufio.Scanner {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/api/events", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Lectivane-Proxy", a.cfg.Proxy)
		req.Header.Set("X-Lectivane-User", name)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = resp.Body.Close() })
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatalf("stream refused for %s: %d", name, resp.StatusCode)
		}
		return bufio.NewScanner(resp.Body)
	}
	names := []string{"Admin", "Alice", "Bob", "Local", "Lecteur", "Lecteur"}
	streams := make([]*bufio.Scanner, len(names))
	for i, name := range names {
		streams[i] = stream(name)
	}
	expect := func(index int, action, want string) {
		t.Helper()
		lines := streams[index]
		for lines.Scan() {
			if event, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
				if event != want {
					t.Fatalf("%s: device %d (%s) got %q, want %q", action, index, names[index], event, want)
				}
				return
			}
		}
		t.Fatalf("%s: stream %d ended: %v", action, index, lines.Err())
	}
	for _, tc := range []struct {
		who, op string
		body    M
	}{
		{"Lecteur", "shelf", M{"id": "dune", "state": "read"}},
		{"Local", "favorites", M{"id": "dune"}},
		{"Admin", "theme", M{"theme": "light"}},
		{"Alice", "activity/read", M{"seen": 1}},
		{"Bob", "availability", M{"id": "dune", "format": "book", "remove": true}},
	} {
		call(t, a, tc.who, tc.op, tc.body, 200)
		for i, name := range names {
			if name == tc.who {
				expect(i, tc.op, "refresh")
			}
		}
		a.notify("sync")
		for i := range names {
			expect(i, tc.op, "sync")
		}
	}
	book := combine(koboLocal(t, a, fixtureArchive(t, true)), M{"account": 4})
	call(t, a, "Local", "reading/open", book, 200)
	a.notify("sync")
	for i := range names {
		expect(i, "open without write", "sync")
	}
	saved := call(t, a, "Local", "reading/save", combine(book, M{"position": M{"loc": 3}, "progress": 4}), 200)
	expect(3, "progress", "refresh")
	call(t, a, "Local", "reading/remove", combine(book, saved), 200)
	expect(3, "remove progress", "refresh")
	call(t, a, "Lecteur", "shelf", M{"id": "dune", "state": "invalid"}, 400)
	a.notify("sync")
	for i := range names {
		expect(i, "private progress and failed write", "sync")
	}
	call(t, a, "Admin", "library", M{"id": "dune", "format": "audio"}, 200)
	for i := range names {
		expect(i, "shared library", "refresh")
	}
	if err := a.exec(t.Context(), "UPDATE users SET enabled=0 WHERE name='Lecteur'"); err != nil {
		t.Fatal(err)
	}
	a.notify("refresh")
	for i, name := range names {
		want := "refresh"
		if name == "Lecteur" {
			want = "logout"
		}
		expect(i, "revocation", want)
	}
}
