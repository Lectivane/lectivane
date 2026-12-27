package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommunityConflictingShelves(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	if e := a.exec(ctx, `UPDATE books SET data=json_set(data,'$.archiveShelf','manga') WHERE id='dune';
 INSERT INTO books SELECT 'other',json_set(data,'$.id','other','$.archiveShelf','book'),work,isbn,1 FROM books WHERE id='dune';
 INSERT INTO library(origin,book_id,format) VALUES('grimmory','other','book')`); e != nil {
		t.Fatal(e)
	}
	r := M{"book_id": "dune", "format": "book"}
	if seen, e := a.targetHasCopy(ctx, r, "grimmory"); seen || e != nil {
		t.Fatal("different shelves treated as identical", seen, e)
	}
	if e := a.exec(ctx, `UPDATE books SET data=json_set(data,'$.archiveShelf','manga') WHERE id='other'`); e != nil {
		t.Fatal(e)
	}
	if seen, e := a.targetHasCopy(ctx, r, "grimmory"); !seen || e != nil {
		t.Fatal("duplicate not detected", seen, e)
	}
}

// Exercise real file preparation, queue claims and filesystem publication with
// three independent roots. Do not mount any production directories in this test.
func TestCommunityDistribution(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	ctx := t.Context()
	const content = "%PDF-1.6 exemplaire de test"
	const name = "essai.pdf"
	if e := os.WriteFile(filepath.Join(a.cfg.Downloads, name), []byte(content), 0600); e != nil {
		t.Fatal(e)
	}
	if e := a.exec(ctx, `INSERT INTO requests(id,user_id,book_id,format,status,created,updated,filename,bytes,category,classified_by) VALUES(103,4,'dune','book','done',1,1,?,?,'bd','admin')`, name, len(content)); e != nil {
		t.Fatal(e)
	}
	if e := a.exec(ctx, "INSERT INTO checksums VALUES(103,?)", digest(content)); e != nil {
		t.Fatal(e)
	}
	var dirs, ids []string
	for i, provider := range []string{"komga", "komga", "kavita"} {
		manager := []string{"Alice", "Alice", "Bob"}[i]
		url := fmt.Sprintf("https://library-%d.example.org", i)
		id := str(call(t, a, "Admin", "community/server", M{"provider": provider, "url": url, "label": fmt.Sprintf("BD %d", i), "manager": []int{2, 2, 3}[i], "receive": true}, 200), "id")
		dir := t.TempDir()
		t.Setenv(strings.ToUpper(strings.ReplaceAll(id, "-", "_"))+"_DROP_DIR", dir)
		dirs = append(dirs, dir)
		ids = append(ids, id)
		call(t, a, manager, "community/connection", M{"id": id, "config": M{"enabled": true, "username": "testing", "password": "testing", "key": "test", "syncMinutes": 0}}, 200)
		if e := a.exec(ctx, "UPDATE services SET synced=?,sync_failed=NULL,problem=NULL WHERE id=?", now(), id); e != nil {
			t.Fatal(e)
		}
		cfg := M{"mode": "folder", "routes": M{"bd": M{"mode": "folder", "folder": "Albums"}}}
		call(t, a, manager, "community/receive", M{"id": id, "decisions": M{"bd": "auto"}, "ownOnly": i == 1, "config": cfg}, 200)
	}
	call(t, a, "Alice", "community/reader", M{"user": 4, "action": "policy", "policy": M{"delivery": ids[2]}}, 403)
	call(t, a, "Admin", "policies/4", M{"delivery": ids[2]}, 200)
	r, e := a.requestRow(ctx, 103)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e := a.route(ctx, r, ids[0], true); e == nil {
		t.Fatal("server restriction ignored")
	}
	if _, _, e := a.route(ctx, r, ids[2], true); e != nil {
		t.Fatal(e)
	}
	call(t, a, "Admin", "users/3", M{"enabled": false}, 200)
	if _, _, e := a.route(ctx, r, ids[2], true); e == nil {
		t.Fatal("suspended manager still receiving books")
	}
	call(t, a, "Admin", "users/3", M{"enabled": true}, 200)
	call(t, a, "Admin", "policies/4", M{"delivery": "all"}, 200)
	for range 2 {
		if e := a.enqueueAutomatic(ctx, 103); e != nil {
			t.Fatal(e)
		}
		jobs, e := a.query(ctx, "SELECT * FROM imports WHERE request_id=103 ORDER BY target")
		if e != nil || len(jobs) != 2 {
			t.Fatal("independent targets", e, jobs)
		}
		a.deliverBatch(ctx, jobs)
		rows, e := a.query(ctx, "SELECT target,status,error FROM imports WHERE request_id=103 AND status!='delivered'")
		if e != nil || len(rows) != 0 {
			t.Fatal(e, rows)
		}
	}
	for i, dir := range dirs {
		matches, e := filepath.Glob(filepath.Join(dir, "Albums", "*", "*.pdf"))
		if i == 1 && e == nil && len(matches) == 0 {
			continue
		}
		if e != nil || len(matches) != 1 || i == 1 {
			t.Fatal("wrong number of published files", i, matches, e)
		}
		data, e := os.ReadFile(matches[0])
		if e != nil || string(data) != content {
			t.Fatal("copy mismatch", i, e)
		}
	}
}
