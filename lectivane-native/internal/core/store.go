package core

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql postgres/*.sql
var migrations embed.FS

// Avoid logging request values, connection strings or remote responses.
func errorKind(err error) string { return fmt.Sprintf("%T", err) }

type Store struct {
	pgSchema     string
	db, writer   *sql.DB
	instance     string
	thumbs       coverDisk
	volumes      volumeCache
	libraryMu    sync.Mutex
	lastVersion  string
	lastData     []byte
	lastIndex    []offset
	lastArchives []archiveHint
}

func Open(ctx context.Context, dir string) (*Store, error) {
	return OpenWithDefaults(ctx, dir, DeploymentDefaults{})
}

func OpenWithDefaults(ctx context.Context, dir string, defaults DeploymentDefaults) (*Store, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	if defaults.databaseURL != "" {
		return openPostgres(ctx, root, defaults, "lectivane")
	}
	if _, err = os.Stat(filepath.Join(root, ".postgresql")); !os.IsNotExist(err) {
		return nil, fmt.Errorf("ce dossier utilise PostgreSQL, rétablissez la configuration ou choisissez un dossier SQLite distinct")
	}
	name := filepath.ToSlash(filepath.Join(root, "lectivane-native.sqlite"))
	if !strings.HasPrefix(name, "/") {
		name = "/" + name
	}
	uri := (&url.URL{Scheme: "file", Path: name}).String() + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	rw, err := sql.Open("sqlite", uri+"&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	rw.SetMaxOpenConns(1)
	ro, err := sql.Open("sqlite", uri+"&_pragma=query_only(1)")
	if err != nil {
		_ = rw.Close()
		return nil, err
	}
	// Keep the same bounded readers warm across bursts. With only two idle
	// slots SQLite repeatedly reopens the file and parses the whole schema.
	const readers = 6
	ro.SetMaxOpenConns(readers)
	ro.SetMaxIdleConns(readers)
	ro.SetConnMaxIdleTime(time.Minute)
	s := &Store{writer: rw, db: ro, instance: random()}
	if _, err = rw.ExecContext(ctx, "PRAGMA journal_mode=WAL;CREATE TABLE IF NOT EXISTS go_migrations(name TEXT PRIMARY KEY)"); err == nil {
		err = s.migrate(ctx)
	}
	if err != nil {
		s.Close()
		return nil, fmt.Errorf("initialisation SQLite: %w", err)
	}
	s.openCoverDisk(ctx, root, defaults.coverMaxMB)
	return s, nil
}
func (s *Store) Close() {
	if s.thumbs.db != nil {
		_ = s.thumbs.db.Close()
	}
	_ = s.db.Close()
	_ = s.writer.Close()
}
func (s *Store) write(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, e := s.writer.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = fn(tx); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) migrate(ctx context.Context) error {
	if s.pgSchema != "" {
		return s.initPostgres(ctx, s.pgSchema)
	}
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		for _, e := range entries {
			res, err := tx.Exec("INSERT OR IGNORE INTO go_migrations VALUES(?)", e.Name())
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				continue
			}
			raw, err := migrations.ReadFile("migrations/" + e.Name())
			if err != nil {
				return err
			}
			if _, err = tx.Exec(string(raw)); err != nil {
				return err
			}
			if e.Name() == "023_discovery.sql" {
				if err = repairDiscoveryMetadata(tx); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
