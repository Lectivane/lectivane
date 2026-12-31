package core

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Restore a consistent database snapshot and its downloads in a different
// directory, with no background workers, network calls or live credentials.
func TestRestoreOfflineDownloadAndPermissions(t *testing.T) {
	ctx := t.Context()
	s := sqliteFixture(t)
	original := t.TempDir()
	const content = "%PDF-1.6 local test book"
	if e := os.WriteFile(filepath.Join(original, "copy.pdf"), []byte(content), 0600); e != nil {
		t.Fatal(e)
	}
	if e := s.exec(ctx, `INSERT INTO requests(id,user_id,book_id,format,status,created,updated,filename,bytes)
 VALUES(100,2,'dune','book','done',1,1,'copy.pdf',?)`, len(content)); e != nil {
		t.Fatal(e)
	}
	if e := s.exec(ctx, "INSERT INTO checksums VALUES(100,?)", digest(content)); e != nil {
		t.Fatal(e)
	}
	if e := s.exec(ctx, `INSERT INTO policies(user_id,rules,daily) VALUES(2,'{"book":"auto","audio":"deny"}',4)`); e != nil {
		t.Fatal(e)
	}
	dir, files := t.TempDir(), t.TempDir()
	if _, e := s.writer.ExecContext(ctx, "VACUUM INTO ?", filepath.Join(dir, "lectivane-native.sqlite")); e != nil {
		t.Fatal(e)
	}
	if e := os.CopyFS(files, os.DirFS(original)); e != nil {
		t.Fatal(e)
	}
	copyDB, e := Open(ctx, dir)
	if e != nil {
		t.Fatal(e)
	}
	defer copyDB.Close()
	restored := &App{Store: copyDB, cfg: Config{Offline: true, Downloads: files}}
	if permission(obj(restored.policy(2)["rules"]), "audio") != "deny" {
		t.Fatal("missing policy")
	}
	read := func(uid int64, ok bool) {
		t.Helper()
		w := httptest.NewRecorder()
		err := restored.serveDownload(w, httptest.NewRequest("GET", "/api/requests/100/file", nil), user{ID: uid}, 100)
		if ok && (err != nil || w.Body.String() != content) || !ok && (err == nil || w.Body.Len() != 0) {
			t.Fatalf("restored file access for %d: %v", uid, err)
		}
	}
	read(2, true)
	read(3, false)
	if e := copyDB.exec(ctx, `UPDATE policies SET rules='{"book":"deny"}' WHERE user_id=2`); e != nil {
		t.Fatal(e)
	}
	read(2, false)
}
