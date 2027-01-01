package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lib/pq"
)

// Only explicit Lectivane settings opt in. Never infer a database from the
// host's PG* variables or expose an invalid connection string in diagnostics.
func databaseURL(get func(string) string) (string, error) {
	raw, file := get("LECTIVANE_DATABASE_URL"), get("LECTIVANE_DATABASE_URL_FILE")
	if raw == "" && file == "" {
		return "", nil
	}
	invalid := errors.New("URL PostgreSQL de Lectivane invalide, vérifiez le serveur, la base, le compte et le mode TLS")
	if file != "" {
		if raw != "" {
			return "", errors.New("choisissez LECTIVANE_DATABASE_URL ou LECTIVANE_DATABASE_URL_FILE")
		}
		f, err := os.Open(file)
		if err != nil {
			return "", errors.New("fichier de connexion PostgreSQL inaccessible")
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, 8193))
		if err != nil || len(b) > 8192 {
			return "", invalid
		}
		raw = strings.TrimSpace(string(b))
	}
	if len(raw) > 8192 || strings.ContainsAny(raw, "\n\r\x00#") {
		return "", invalid
	}
	u, err := url.Parse(raw)
	if err != nil || !among(u.Scheme, "postgres", "postgresql") || u.Hostname() == "" || u.User.Username() == "" || len(u.Path) < 2 || strings.Contains(u.Path[1:], "/") {
		return "", invalid
	}
	if pass, _ := u.User.Password(); pass == "" {
		return "", invalid
	}
	params, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", invalid
	}
	for k, values := range params {
		if !among(k, "sslmode", "sslrootcert") || len(values) != 1 || values[0] == "" {
			return "", invalid
		}
	}
	switch params.Get("sslmode") {
	case "":
		params.Set("sslmode", "verify-full")
	case "verify-full", "disable":
	default:
		return "", invalid
	}
	params.Set("connect_timeout", "8")
	params.Set("application_name", "lectivane")
	u.RawQuery = params.Encode()
	return u.String(), nil
}

func pgPool(d DeploymentDefaults, schema string, readOnly bool) (*sql.DB, error) {
	u, err := url.Parse(d.databaseURL)
	if err != nil {
		return nil, errors.New("URL PostgreSQL invalide")
	}
	q := u.Query()
	q.Set("search_path", schema)
	q.Set("lock_timeout", "5000")
	if readOnly {
		q.Set("default_transaction_read_only", "on")
	}
	u.RawQuery = q.Encode()
	connector, err := pq.NewConnector(u.String())
	if err != nil {
		return nil, errors.New("configuration PostgreSQL invalide")
	}
	if d.guidedPostgres && q.Get("sslmode") == "disable" {
		connector.Dialer(newLocalPostgresDialer())
	}
	db := sql.OpenDB(pgConnector{connector, readOnly})
	limit := 1
	if readOnly {
		limit = 6
	}
	db.SetMaxOpenConns(limit)
	db.SetMaxIdleConns(limit)
	db.SetConnMaxIdleTime(time.Minute)
	return db, nil
}

func openPostgres(ctx context.Context, root string, d DeploymentDefaults, schema string) (*Store, error) {
	if _, err := os.Stat(filepath.Join(root, "lectivane-native.sqlite")); !os.IsNotExist(err) {
		return nil, errors.New("ce dossier contient une base SQLite, choisissez un dossier de données distinct pour PostgreSQL")
	}
	rw, err := pgPool(d, schema, false)
	if err != nil {
		return nil, err
	}
	ro, err := pgPool(d, schema, true)
	if err != nil {
		_ = rw.Close()
		return nil, err
	}
	s := &Store{writer: rw, db: ro, instance: random(), pgSchema: schema}
	init, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if err = s.migrate(init); err == nil {
		err = ro.PingContext(init)
	}
	if err != nil {
		s.Close()
		if pg, ok := errors.AsType[*pq.Error](err); ok {
			return nil, fmt.Errorf("initialisation PostgreSQL impossible (SQLSTATE %s)", pg.Code)
		}
		return nil, errors.New("initialisation PostgreSQL impossible, vérifiez le serveur, TLS, les droits et la version (16 ou supérieure)")
	}
	if err = os.WriteFile(filepath.Join(root, ".postgresql"), []byte("Lectivane\n"), 0600); err != nil {
		s.Close()
		return nil, errors.New("dossier de données PostgreSQL inaccessible")
	}
	s.openCoverDisk(ctx, root, d.coverMaxMB)
	return s, nil
}

func (s *Store) initPostgres(ctx context.Context, schema string) error {
	entries, err := migrations.ReadDir("postgres")
	if err != nil {
		return err
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		var version int
		if err := tx.QueryRow("SHOW server_version_num").Scan(&version); err != nil {
			return err
		}
		if version < 160000 {
			return errors.New("PostgreSQL 16 requis")
		}
		// Serialize startup without retaining a session lock in the pool.
		if _, err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(current_database()),hashtext(?))", schema); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow("SELECT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname=?)", schema).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if _, err := tx.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema)); err != nil {
				return err
			}
		}
		if _, err := tx.Exec("CREATE TABLE IF NOT EXISTS go_migrations(name TEXT PRIMARY KEY)"); err != nil {
			return err
		}
		for _, e := range entries {
			res, err := tx.Exec("INSERT INTO go_migrations(name) VALUES(?) ON CONFLICT DO NOTHING", e.Name())
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				continue
			}
			raw, err := migrations.ReadFile("postgres/" + e.Name())
			if err != nil {
				return err
			}
			if _, err = tx.Exec(pgNative + string(raw)); err != nil {
				return err
			}
		}
		return nil
	})
}
