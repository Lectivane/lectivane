package core

import (
	"strings"
	"testing"
)

func TestMCPCoverPaging(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	ctx := t.Context()
	var books []M
	for i := range 86 {
		b := M{"id": "grimmory:page" + text(i), "title": "Volume " + text(i), "author": "Ada", "formats": []string{"book"}}
		if i%2 == 0 {
			b["opdsCover"] = "private"
		}
		if i == 1 {
			b["author"] = "private-user@example.invalid"
		}
		books = append(books, b)
	}
	if err := a.saveBooks(ctx, books); err != nil {
		t.Fatal(err)
	}
	if err := a.exec(ctx, `INSERT INTO library(origin,book_id,format)
 SELECT 'grimmory',id,'book' FROM books WHERE id LIKE 'grimmory:page%' ORDER BY rowid`); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"", "Volume"} {
		args := M{"missing": "cover", "query": q}
		seen := map[string]bool{}
		for page := range 3 {
			result, err := a.mcpSearch(ctx, "search_library", args)
			if err != nil {
				t.Fatal(err)
			}
			rows := result["items"].([]M)
			if len(rows) != []int{20, 20, 3}[page] || strings.Contains(encoded(result), "private") {
				t.Fatal("wrong page", q, page)
			}
			for _, row := range rows {
				ref := str(row, "record")
				if ref == "" || seen[ref] || yes(row["hasCover"]) || !among("cover", row["missingFields"].([]string)...) {
					t.Fatal("unexpected record", page)
				}
				seen[ref] = true
			}
			args["offset"] = result["nextOffset"]
		}
		if args["offset"] != nil || len(seen) != 43 {
			t.Fatal("pagination", q, len(seen))
		}
	}
	for _, name := range []string{"search_library", "find_metadata"} {
		result, err := a.mcpSearch(ctx, name, M{"query": "private-user"})
		if err != nil || len(result["items"].([]M)) != 0 {
			t.Fatal("hidden field matched", name, err)
		}
	}
}
