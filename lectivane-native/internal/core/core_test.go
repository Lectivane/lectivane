package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func startDB(t *testing.T) *Store {
	t.Helper()
	return seedFixture(t, testStore(t))
}

func sqliteFixture(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return seedFixture(t, s)
}

func seedFixture(t *testing.T, s *Store) *Store {
	t.Helper()
	t.Cleanup(s.Close)
	_, err := s.writer.Exec(`INSERT INTO users(name,password,admin) VALUES('Admin','-',1),('Alice','-',0),('Bob','-',0);
 INSERT INTO books VALUES('dune','{"id":"dune","title":"Dune","formats":["book","audio"]}','dune|frank herbert','',1)`)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestReaderPoolBurstReuse(t *testing.T) {
	s := startDB(t)
	ctx := t.Context()
	before := s.db.Stats()
	if before.MaxOpenConnections != 6 || s.writer.Stats().MaxOpenConnections != 1 {
		t.Fatal("unexpected SQLite connection limits")
	}
	burst := func(name string) {
		t.Helper()
		for range before.MaxOpenConnections {
			conn, err := s.db.Conn(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			var readOnly bool
			var current string
			readonlyQuery := "PRAGMA query_only"
			if postgresTesting() {
				readonlyQuery = "SELECT current_setting('transaction_read_only') = 'on'"
			}
			if err := conn.QueryRowContext(ctx, readonlyQuery).Scan(&readOnly); err != nil || !readOnly {
				t.Fatalf("read connection is not query-only: %v", err)
			}
			if err := conn.QueryRowContext(ctx, "SELECT name FROM users WHERE id=2").Scan(&current); err != nil || current != name {
				t.Fatalf("stale read: %s, %v", current, err)
			}
		}
	}
	burst("Alice")
	if err := s.exec(ctx, "UPDATE users SET name='Aline' WHERE id=2"); err != nil {
		t.Fatal(err)
	}
	burst("Aline")
	if stats := s.db.Stats(); stats.MaxIdleClosed != before.MaxIdleClosed || stats.InUse != 0 {
		t.Fatalf("unexpected connection churn between bursts: %+v", stats)
	}
}

func TestDirectLink(t *testing.T) {
	for _, c := range []struct{ origin, id, cover, want string }{
		{"grimmory", `"40"`, "", "book/40"}, {"grimmory", "", "https://private/api/v1/opds/22/cover?token=private", "book/22"},
		{"bookorbit", `"10"`, "", "book/10"}, {"calibre", "", "https://private/path/opds/cover_240_240/45", "book/45"},
		{"komga", `"0KX-Y"`, "", "book/0KX-Y"}, {"kavita", `{"library":4,"series":17,"chapter":56}`, "", "library/4/series/17/chapter/56"},
		{"kavita", `{"library":4,"series":17}`, "", ""}, {"komga", `"../x"`, "", ""}, {"grimmory", `"//example.org"`, "", ""},
	} {
		if got := readerPath(c.origin, []byte(c.id), c.cover); got != c.want {
			t.Errorf("%s: %q, want %q", c.origin, got, c.want)
		}
	}
}
func TestInventoryIsolation(t *testing.T) {
	s := startDB(t)
	ctx := t.Context()
	if err := s.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	_, err := s.writer.Exec(`INSERT INTO books VALUES('grimmory:test','{"id":"grimmory:test","opdsCover":"http://private/api/v1/opds/127/cover?key=private","release":"private"}','x','',1); INSERT INTO library VALUES('grimmory','grimmory:test','book')`)
	if err != nil {
		t.Fatal(err)
	}
	snap := func(id int64, ver string, expected int) string {
		t.Helper()
		v, raw, e := s.library(ctx, id, ver)
		if e != nil {
			t.Fatal(e)
		}
		if v == ver {
			if raw != nil || expected != -1 {
				t.Fatal("cache")
			}
			return v
		}
		var list []entry
		if json.Unmarshal(raw, &list) != nil || strings.Contains(string(raw), "private") || len(list) != expected || list[len(list)-1].Path != "book/127" {
			t.Fatal("navigation ou confidentialité")
		}
		return v
	}
	a, b := snap(2, "", 1), snap(3, "", 1)
	snap(2, a, -1)
	if a == b {
		t.Fatal("versions non isolées")
	}
	if _, err = s.writer.Exec("INSERT INTO library VALUES('personal:2','dune','book')"); err != nil {
		t.Fatal(err)
	}
	snap(2, a, 2)
	snap(3, b, -1)
	snap(3, "", 1)
}
func TestConcurrentRequests(t *testing.T) {
	a := App{Store: startDB(t)}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := range 8 {
		wg.Go(func() {
			errs <- a.changeBook(t.Context(), user{ID: 2 + int64(i%2)}, "requests", input{ID: "dune", Format: "book"})
		})
	}
	wg.Wait()
	close(errs)
	count := 0
	for err := range errs {
		if err == nil {
			count++
		} else if f, ok := err.(fail); !ok || f.code != 409 {
			t.Fatal(err)
		}
	}
	if count != 1 {
		t.Fatal(count)
	}
}
func TestApprovalAndLanguage(t *testing.T) {
	a := App{Store: startDB(t)}
	_, err := a.writer.Exec(`INSERT INTO policies VALUES(2,'{"book":"auto","audio":"deny"}',1);INSERT INTO reading_languages VALUES(2,'fr');INSERT INTO services(id,config) VALUES('webhook','{"enabled":true,"events":["waiting"]}')`)
	if err != nil {
		t.Fatal(err)
	}
	req := func(format string) error {
		return a.changeBook(t.Context(), user{ID: 2}, "requests", input{ID: "dune", Format: format})
	}
	if err = req("book"); err != nil {
		t.Fatal(err)
	}
	var status string
	if err = a.db.QueryRow(`SELECT r.status||':'||l.language||':'||a.phase||':'||(SELECT count(*) FROM outbox) FROM requests r JOIN request_languages l ON l.request_id=r.id JOIN autoselect a ON a.request_id=r.id`).Scan(&status); err != nil || status != "waiting:fr:searching:1" {
		t.Fatal(status, err)
	}
	if f, ok := req("audio").(fail); !ok || f.code != 403 {
		t.Fatal("blocage audio")
	}
	if f, ok := req("book").(fail); !ok || f.code != 429 {
		t.Fatal("quota")
	}
}
func TestNoPartialWrite(t *testing.T) {
	s := startDB(t)
	err := s.write(context.Background(), func(tx *sql.Tx) error {
		if _, err := tx.Exec("INSERT INTO library VALUES('local','dune','book')"); err != nil {
			t.Fatal(err)
		}
		return fmt.Errorf("annulation")
	})
	var n int
	if err == nil || s.db.QueryRow("SELECT count(*) FROM library").Scan(&n) != nil || n != 0 {
		t.Fatal("transaction")
	}
}
func TestOriginAndHeader(t *testing.T) {
	h := (&App{Store: startDB(t), cfg: Config{}, runtimeState: newRuntime()}).routes(nil)
	for _, origin := range []string{"", "https://ailleurs.test"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/profile", strings.NewReader("{}"))
		if origin != "" {
			r.Header.Set("X-Lectivane", "1")
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", origin)
		}
		h.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal(w.Code)
		}
	}
}
