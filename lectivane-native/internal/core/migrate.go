package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Migrate copies a consistent SQLite snapshot, including committed WAL pages.
// Only the staged copy is upgraded. The original is always opened read-only.
func Migrate(ctx context.Context, source, dir string) error {
	const name = "lectivane-native.sqlite"
	final := filepath.Join(dir, name)
	if _, e := os.Lstat(filepath.Join(dir, ".postgresql")); !os.IsNotExist(e) {
		return errors.New("ce dossier est réservé à PostgreSQL")
	}
	if _, e := os.Lstat(final); !os.IsNotExist(e) {
		return errors.New("la base native existe déjà, aucun écrasement effectué")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, e := os.MkdirTemp(dir, ".migration-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	absolute, e := filepath.Abs(source)
	if e != nil {
		return e
	}
	path := filepath.ToSlash(absolute)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	uri := (&url.URL{Scheme: "file", Path: path}).String() + "?mode=ro&_pragma=busy_timeout(5000)"
	db, e := sql.Open("sqlite", uri)
	if e != nil {
		return e
	}
	const schema = `SELECT count(*)=7 FROM sqlite_master WHERE type='table' AND name IN ('users','services','books','library','requests','imports','policies')`
	var ok bool
	if err := db.QueryRowContext(ctx, schema).Scan(&ok); err != nil {
		_ = db.Close()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// A clean backup on a read-only mount may still have the WAL header.
		// Never ignore outstanding writes from a live database.
		for _, suffix := range []string{"-journal", "-wal", "-shm"} {
			if _, sidecar := os.Stat(absolute + suffix); !os.IsNotExist(sidecar) {
				return errors.New("journal SQLite détecté sur une source inaccessible. Utilisez une sauvegarde SQLite complète")
			}
		}
		db, e = sql.Open("sqlite", uri+"&immutable=1")
		if e != nil {
			return e
		}
		if e = db.QueryRowContext(ctx, schema).Scan(&ok); e != nil {
			_ = db.Close()
			return errors.New("sauvegarde illisible. Vérifiez le chemin et les droits en lecture")
		}
	}
	defer db.Close()
	if !ok {
		return errors.New("la source ne correspond pas à une base Lectivane")
	}
	staged := filepath.Join(tmp, name)
	if _, e = db.ExecContext(ctx, "VACUUM INTO ?", staged); e != nil {
		return e
	}
	if e = os.Chmod(staged, 0600); e != nil {
		return e
	}
	if e = upgradeCopy(ctx, tmp); e != nil {
		return e
	}
	// Publish only after all checks, without replacing an existing target.
	if e = os.Link(staged, final); e == nil || errors.Is(e, os.ErrExist) {
		return e
	}
	// Shared volumes and some Windows environments do not provide hard links.
	src, e := os.Open(staged)
	if e != nil {
		return e
	}
	defer src.Close()
	out, e := os.OpenFile(final, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, copyErr := io.Copy(out, src)
	if err := errors.Join(copyErr, out.Sync(), out.Close()); err != nil {
		_ = os.Remove(final)
		return err
	}
	return nil
}
func upgradeCopy(ctx context.Context, dir string) error {
	s, e := Open(ctx, dir)
	if e != nil {
		return e
	}
	defer s.Close()
	// Sessions and expiring permissions are private to each installation.
	e = s.exec(ctx, `DELETE FROM sessions;DELETE FROM oidc_sessions;DELETE FROM proposals;DELETE FROM outbox;
 UPDATE requests SET status='failed',error='Migration effectuée. Vérifiez le client avant de relancer.' WHERE status IN ('queued','running');
 UPDATE autoselect SET phase='review',label='Migration effectuée. Relancez la recherche.' WHERE phase='searching';
 UPDATE imports SET status='failed',error='Migration effectuée. Vérifiez la destination avant de relancer.' WHERE status IN ('queued','running')`)
	if e != nil {
		return e
	}
	var skipped bool
	_ = s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM pragma_table_info('services') WHERE name='skipped')").Scan(&skipped)
	if skipped {
		if e = s.exec(ctx, "INSERT OR IGNORE INTO native_sync SELECT id,skipped FROM services"); e != nil {
			return e
		}
	}
	configs, e := s.query(ctx, "SELECT id,config FROM services")
	if e != nil {
		return e
	}
	for _, r := range configs {
		var c M
		if json.Unmarshal([]byte(str(r, "config")), &c) != nil || c == nil {
			return errors.New("configuration illisible, migration annulée")
		}
		if e = s.put(ctx, str(r, "id"), c); e != nil {
			return e
		}
	}
	if e = s.write(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, "SELECT DISTINCT l.origin,b.data FROM library l JOIN books b ON b.id=l.book_id WHERE l.origin NOT LIKE 'personal:%' AND l.origin<>'local'")
		if err != nil {
			return err
		}
		defer rows.Close()
		stmt, err := tx.Prepare("INSERT OR REPLACE INTO library_public VALUES(?,?,?)")
		if err != nil {
			return err
		}
		defer stmt.Close()
		for rows.Next() {
			var id, data string
			if e := rows.Scan(&id, &data); e != nil {
				return e
			}
			b := decode(data)
			if !libraryID(id) || !strings.HasPrefix(str(b, "id"), id+":") {
				continue
			}
			path := readerPath(id, json.RawMessage(encoded(b["readerId"])), str(b, "opdsCover"))
			if _, e := stmt.Exec(str(b, "id"), encoded(visible(b)), path); e != nil {
				return e
			}
		}
		return rows.Err()
	}); e != nil {
		return e
	}
	var status string
	if s.db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&status) != nil || status != "ok" {
		return errors.New("échec du contrôle d’intégrité SQLite")
	}
	var invalid int
	if s.db.QueryRowContext(ctx, "SELECT count(*) FROM pragma_foreign_key_check").Scan(&invalid) != nil || invalid != 0 {
		return errors.New("références invalides dans la copie SQLite")
	}
	var busy, log, done int
	if s.writer.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &log, &done) != nil || busy != 0 {
		return errors.New("impossible de finaliser la copie SQLite")
	}
	return nil
}
