package core

import (
	"strings"
	"testing"
)

func TestTaskSummaryParity(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	if err := a.exec(t.Context(), `INSERT INTO books VALUES('pro','{"id":"pro","seriesId":"cycle","title":"Tome 5","seriesNumber":"5","provisional":true,"description":"internal-only","formats":["book"]}','pro','',1);
 INSERT INTO requests(id,user_id,book_id,format,status,category,updated,responsible,source) VALUES
 (40,4,'dune','book','done','book',10,0,'torrent'),
 (41,4,'dune','audio','waiting','audio',11,0,NULL),
 (42,5,'pro','book','pending','book',12,2,NULL),
 (43,2,'dune','book','done','book',13,2,NULL),
 (44,4,'dune','book','done','book',14,0,'deposit');
 INSERT INTO outputs VALUES(40,'forbidden-path');
 INSERT INTO imports(request_id,target,destination,status,error,updated) VALUES
 (40,'email','mail','failed','private diagnostic',23),
 (40,'grimmory','lib','accepted','warning',24)`); err != nil {
		t.Fatal(err)
	}
	if err := a.exec(t.Context(), `INSERT INTO autoselect VALUES(41,'review',?)`, packReview); err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range []string{"state", "activity"} {
		for _, who := range []string{"Admin", "Alice", "Bob", "Local", "Lecteur"} {
			t.Run(endpoint+"/"+who, func(t *testing.T) {
				full := call(t, a, who, endpoint, nil, 200)
				summary := call(t, a, who, endpoint+"?tasks=brief", nil, 200)
				cards := call(t, a, who, endpoint+"?tasks=requests", nil, 200)
				if encoded(full["requestActivity"]) != encoded(summary["requestActivity"]) || encoded(cards["requestTotals"]) != encoded(summary["requestTotals"]) {
					t.Fatalf("inconsistent totals: %v / %v", cards["requestTotals"], summary["requestTotals"])
				}
				refs := asList(summary["requests"])
				visible := asList(full["requests"])
				if len(visible) != len(refs) {
					t.Fatal("different scope")
				}
				mine, completed := 0, 0
				for i, raw := range visible {
					old, ref := obj(raw), obj(refs[i])
					if old["id"] != ref["id"] || old["status"] != ref["status"] || old["bookNotice"] != ref["bookNotice"] || yes(old["canPickTorrent"]) != yes(ref["canPickTorrent"]) {
						t.Fatalf("notice %v: %v", old["id"], ref)
					}
					if number(old["id"]) == 40 && (!yes(ref["deliveryFailed"]) || ref["bookId"] != "dune") {
						t.Fatal("lost file notice")
					}
					if old["bookNotice"] == "pack" && ref["bookId"] != "dune" {
						t.Fatal("lost pack")
					}
					if number(old["id"]) == 42 && str(obj(ref["book"]), "seriesId") != "cycle" {
						t.Fatal("lost placeholder")
					}
					if number(old["user_id"]) == int64(map[string]int{"Admin": 1, "Alice": 2, "Bob": 3, "Local": 4, "Lecteur": 5}[who]) {
						mine++
						if old["status"] == "done" {
							completed++
						}
					}
				}
				counts := obj(summary["requestTotals"])
				if number(counts["mine"]) != int64(mine) || number(counts["completed"]) != int64(completed) {
					t.Fatal("profile included requests handled for others")
				}
				for _, field := range []string{"internal-only", "forbidden-path", "private diagnostic", "user_id", "responsible", "imports", "menu", "steps", "filename", "readerEnabled"} {
					if strings.Contains(encoded(refs), field) {
						t.Fatal("extra data", field)
					}
				}
			})
		}
	}
}
