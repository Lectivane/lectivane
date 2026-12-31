package core

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

func postgresTesting() bool { return os.Getenv("LECTIVANE_TEST_POSTGRES") != "" }

func TestPostgresConfiguration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dsn")
	values := map[string]string{"PGHOST": "ignored.invalid"}
	get := func(k string) string { return values[k] }
	if got, err := databaseURL(get); err != nil || got != "" {
		t.Fatal("SQLite must remain the default")
	}
	const key, file = "LECTIVANE_DATABASE_URL", "LECTIVANE_DATABASE_URL_FILE"
	u := &url.URL{Scheme: "postgresql", Host: "db.invalid:5432", Path: "/library", User: url.UserPassword("reader", "test@?/"+t.Name())}
	if err := os.WriteFile(path, []byte(u.String()+"\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	values[file] = path
	d, err := ReadDeployment(get)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(d.databaseURL)
	if err != nil || parsed.Query().Get("sslmode") != "verify-full" || parsed.User.String() != u.User.String() {
		t.Fatal("URL or TLS default lost")
	}
	reject := func() {
		t.Helper()
		if got, err := databaseURL(get); err == nil || got != "" || strings.Contains(err.Error(), t.Name()) || strings.Contains(err.Error(), "db.invalid") {
			t.Fatal("invalid configuration must fail without exposing credentials")
		}
	}
	values[key] = u.String()
	reject()
	delete(values, file)
	for _, invalid := range []string{"postgres://db.invalid/books", "mysql://db.invalid/books", u.String() + "?sslmode=prefer", u.String() + "?search_path=other", u.String() + "?sslmode=disable&sslmode=verify-full", u.String() + "#fragment", u.String() + "/other"} {
		values[key] = invalid
		reject()
	}
	delete(values, key)
	values[file] = filepath.Join(dir, "missing")
	reject()
	if err := os.WriteFile(path, make([]byte, 8193), 0600); err != nil {
		t.Fatal(err)
	}
	values[file] = path
	reject()
}

func TestPostgresNoSilentSwitch(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".postgresql"), []byte("Lectivane\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(ctx, dir); err == nil {
		s.Close()
		t.Fatal("unexpected SQLite fallback")
	}
	if err := Migrate(ctx, "", dir); err == nil || !strings.Contains(err.Error(), "PostgreSQL") {
		t.Fatal("SQLite import into a PostgreSQL volume")
	}
	if _, err := os.Stat(filepath.Join(dir, "lectivane-native.sqlite")); !os.IsNotExist(err) {
		t.Fatal("SQLite file created")
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "lectivane-native.sqlite"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if s, err := OpenWithDefaults(ctx, other, DeploymentDefaults{databaseURL: "invalid"}); err == nil || !strings.Contains(err.Error(), "SQLite") {
		if s != nil {
			s.Close()
		}
		t.Fatal("must refuse switch before contacting the database")
	}
}

func TestPostgresBoundValues(t *testing.T) {
	const stmt = `SELECT ?2, '?', ?1, 'l''été ?2', "a?", ?, ?2 /* ? */ -- ?`
	const want = `SELECT $2, '?', $1, 'l''été ?2', "a?", $3, $2 /* ? */ -- ?`
	if got := pgSQL(stmt); got != want {
		t.Error(got)
	}
}

func TestPostgresRestart(t *testing.T) {
	if !postgresTesting() {
		t.Skip("set LECTIVANE_TEST_POSTGRES to run against an isolated database")
	}
	ctx := t.Context()
	s := startDB(t)
	s.Close()
	dsn, err := databaseURL(func(k string) string {
		if k == "LECTIVANE_DATABASE_URL" {
			return os.Getenv("LECTIVANE_TEST_POSTGRES")
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	again, err := openPostgres(ctx, t.TempDir(), DeploymentDefaults{databaseURL: dsn}, s.pgSchema)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	var count int
	if err := again.db.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&count); err != nil || count != 3 {
		t.Fatal("users lost after restart")
	}
	if _, err := again.db.ExecContext(ctx, "UPDATE users SET enabled=0 WHERE id=2"); err == nil {
		t.Fatal("reader pool accepted a write")
	}
	again.db.SetMaxOpenConns(1)
	for id, expected := range []string{"Admin", "Alice", "Bob"} {
		var got string
		if err := again.db.QueryRowContext(ctx, "SELECT name FROM users WHERE id=?", id+1).Scan(&got); err != nil || got != expected {
			t.Fatal("a prepared query reused data from another reader")
		}
	}
	if _, err := again.writer.ExecContext(ctx, "UPDATE users SET name=? WHERE id=2", "Updated"); err != nil {
		t.Fatal(err)
	}
	var current string
	if err := again.db.QueryRowContext(ctx, "SELECT name FROM users WHERE id=?", 2).Scan(&current); err != nil || current != "Updated" {
		t.Fatal("a prepared query returned stale data")
	}
}

// Opt-in application tests use a new schema per fixture, never the default
// schema or the deployment URL. Only the random schema created here is removed.
func testStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	if !postgresTesting() {
		s, err := Open(t.Context(), dir)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	d, err := ReadDeployment(func(k string) string {
		if k == "LECTIVANE_DATABASE_URL" {
			return os.Getenv("LECTIVANE_TEST_POSTGRES")
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	schema := "lvtest_" + uuid.New().String()[:8] + uuid.New().String()[:8]
	s, err := openPostgres(t.Context(), dir, d, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		s.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		db, e := pgPool(d.databaseURL, schema, false)
		if e != nil {
			t.Error(e)
			return
		}
		defer db.Close()
		if _, e = db.ExecContext(ctx, "DROP SCHEMA "+pq.QuoteIdentifier(schema)+" CASCADE"); e != nil {
			t.Error(e)
		}
	})
	return s
}
