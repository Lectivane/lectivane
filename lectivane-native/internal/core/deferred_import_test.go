package core

import (
	"strings"
	"testing"
)

func TestImportAfterSync(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	c := M{"enabled": true, "url": "https://library.invalid"}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(a.put(ctx, "grimmory", c))
	must(a.put(ctx, "sendgrimmory", M{"enabled": true, "formats": []string{"book"}, "mode": "upload", "url": "https://library.invalid", "libraryId": "3", "pathId": "4"}))
	must(a.exec(ctx, `INSERT INTO requests(id,user_id,book_id,format,status,category,filename,updated) VALUES(5,2,'dune','book','done','book','Dune.pdf',1);
 INSERT INTO checksums(request_id,digest) VALUES(5,'test');
 INSERT INTO imports(request_id,target,status,destination,updated) VALUES(5,'grimmory','failed','old',1),(5,'email','failed','old',1)`))
	path := "imports/grimmory"
	plan := M{"request": 5, "afterSync": true}
	cancel := M{"request": 5, "cancelAfterSync": true}
	call(t, a, "Alice", path, plan, 403)
	call(t, a, "Admin", path, plan, 409)
	must(a.exec(ctx, "UPDATE services SET sync_failed=1,problem='403' WHERE id='grimmory'"))
	call(t, a, "Admin", path, plan, 200)
	call(t, a, "Admin", path, plan, 409)
	call(t, a, "Alice", path, cancel, 403)
	call(t, a, "Admin", path, cancel, 200)
	call(t, a, "Admin", path, plan, 200)
	reqs, e := a.requests(ctx, user{ID: 1, Admin: 1})
	must(e)
	if len(reqs) != 1 || yes(reqs[0]["canDelete"]) {
		t.Fatal("request must be protected while scheduled")
	}
	get := func(target string) string {
		row, err := a.one(ctx, "SELECT status FROM imports WHERE request_id=5 AND target=?", target)
		must(err)
		return str(row, "status")
	}
	if a.replaceInventory(ctx, "grimmory", M{}, nil, 0) == nil || get("grimmory") != "deferred" {
		t.Fatal("failure consumed retry")
	}
	must(a.replaceInventory(ctx, "grimmory", c, []M{{"id": "grimmory:1", "author": "Frank Herbert", "title": "Dune", "formats": []string{"book"}}}, 0))
	a.wake()
	waitFor(t, func() bool { return get("grimmory") == "present" })
	if get("email") != "failed" {
		t.Fatal("email should be unchanged")
	}
	call(t, a, "Admin", path, cancel, 409)
	must(a.exec(ctx, "UPDATE services SET sync_failed=2 WHERE id='grimmory'"))
	call(t, a, "Admin", path, plan, 409)
	must(a.exec(ctx, "UPDATE imports SET status='failed' WHERE target='grimmory'"))
	call(t, a, "Admin", path, plan, 200)
	must(a.put(ctx, "sendgrimmory", M{"enabled": true, "formats": []string{"book"}, "mode": "upload", "url": "https://library.invalid", "libraryId": "4", "pathId": "9"}))
	must(a.replaceInventory(ctx, "grimmory", c, nil, 0))
	a.wake()
	waitFor(t, func() bool { return get("grimmory") == "failed" })
	row, e := a.one(ctx, "SELECT error FROM imports WHERE target='grimmory'")
	must(e)
	if !strings.Contains(str(row, "error"), "destination") {
		t.Fatal("new destination must not be used", row["error"])
	}
}
