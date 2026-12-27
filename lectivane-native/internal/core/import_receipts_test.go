package core

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestCalibrePlaceholderUUIDs(t *testing.T) {
	const base = "https://library.invalid/opds"
	entry := func(id, n string) string {
		return fmt.Sprintf(`<entry><title>Le même titre</title><id>%s</id><link type="application/pdf" rel="http://opds-spec.org/acquisition" href="/opds/download/%s/pdf/"/></entry>`, id, n)
	}
	books, _, skipped, err := parseFeed("calibre", base, []byte("<feed>"+entry("urn:uuid:None", "5")+entry("urn:uuid:None", "6")+entry("urn:uuid:real", "7")+entry("urn:uuid:null", "unknown")+"</feed>"))
	if err != nil || len(books) != 3 || skipped != 1 {
		t.Fatal(err, len(books), skipped)
	}
	if books[0]["id"] == books[1]["id"] || books[2]["id"] != "calibre:"+digest("urn:uuid:real") || books[0]["readerId"] != "5" || books[1]["readerId"] != "6" {
		t.Fatal("unstable or merged keys")
	}
	conflict := strings.Replace(entry("urn:uuid:None", "6"), "</entry>", `<link href="/opds/cover/7"/></entry>`, 1)
	if _, _, _, err := parseFeed("calibre", base, []byte("<feed>"+conflict+"</feed>")); err == nil {
		t.Fatal("conflicting IDs accepted")
	}
}
func TestImportReceiptConfirmation(t *testing.T) {
	a := directoryTestApp(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const title = "Les ponts du matin"
	const stem = title + " [LV-1]"
	const base = "https://library.invalid"
	cfg := M{"url": base, "enabled": true}
	must(a.saveBooks(ctx, []M{shape(M{"id": "local:one", "title": title, "author": "Atelier Lectivane", "seriesName": "Les ponts", "seriesNumber": "1", "isbn": "9782070368228"})}))
	must(a.exec(ctx, `INSERT INTO requests(id,user_id,book_id,format,status,category,created,updated) VALUES(1,1,'local:one','book','done','book',1,1)`))
	t.Setenv("KOMGA_DROP_DIR", t.TempDir())
	file, err := os.CreateTemp(t.TempDir(), "example-*.pdf")
	must(err)
	defer file.Close()
	n, err := file.WriteString("example test PDF")
	must(err)
	_, err = file.Seek(0, 0)
	must(err)
	result, err := a.publishLibraryFile(ctx, "komga", combine(cfg, M{"mode": "folder"}), file, stem+".pdf", "pdf")
	must(err)
	if result.status != "delivered" || result.receipt != importReceipt(base, "pdf", stem, int64(n)) {
		t.Fatal("wrong receipt for folder publication")
	}
	for _, target := range []string{"calibre", "komga"} {
		proof, name := result.receipt, stem
		if target == "calibre" {
			proof, name = importReceipt(base, "pdf", "6", 0), title
		}
		must(a.put(ctx, target, cfg))
		must(a.exec(ctx, `INSERT INTO imports(request_id,target,destination,status,updated,receipt) VALUES(1,?,'test','accepted',1,?)`, target, proof))
		asset := M{"format": "book", "ext": "pdf", "bytes": n, "url": base + "/opds/download/6/pdf/"}
		book := M{"id": target + ":test", "title": name, "readerId": "6", "formats": []string{"book"}, "author": "Inconnu", "opdsFiles": []M{asset}}
		sync := func(change M, confirmed bool) {
			t.Helper()
			fresh := shape(combine(book, change))
			must(a.replaceInventory(ctx, target, cfg, []M{fresh}, 0))
			row, err := a.one(ctx, "SELECT status FROM imports WHERE target=?", target)
			must(err)
			if (row["status"] == "confirmed") != confirmed {
				t.Fatalf("%s %v got status %v expected confirmed %t", target, change, row, confirmed)
			}
		}
		sync(M{"author": "Autre personne"}, false)
		sync(M{"archiveShelf": "manga"}, false)
		sync(M{"seriesName": "Les ponts", "seriesNumber": "2"}, false)
		sync(M{"isbn": "9782070360024"}, false)
		sync(M{"title": "Titre incorrect"}, false)
		sync(M{"opdsFiles": []M{asset, asset}}, false)
		if target == "calibre" {
			sync(M{"readerId": "5"}, false)
		} else {
			sync(M{"opdsFiles": []M{combine(asset, M{"bytes": n + 1})}}, false)
		}
		must(a.exec(ctx, "UPDATE imports SET receipt='different-server' WHERE target=?", target))
		sync(nil, false)
		must(a.exec(ctx, "UPDATE imports SET receipt=? WHERE target=?", proof, target))
		sync(nil, true)
		sync(nil, true)
	}
}
