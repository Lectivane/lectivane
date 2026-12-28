package core

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func seedReviewPages(t *testing.T, a *App, n int) {
	t.Helper()
	seedAnalysis(t, a, n)
	if err := a.write(t.Context(), func(tx *sql.Tx) error {
		for i := range n {
			id := fmt.Sprintf("grimmory:sample%d", i+1)
			changes := M{"genre": "Fantastique", "author": "André Franquin", "collection": "Cœurs"}
			engine := "local"
			if i%2 == 1 {
				engine = "mcp"
			}
			var confidence any = 100 - i%23
			if i == n-2 {
				confidence = nil
			}
			if _, err := tx.Exec(`INSERT INTO mcp_annotations(origin,book_id,format,fingerprint,changes,approved,created,engine,confidence) VALUES('grimmory',?,'book','',?,?,1,?,?)`, id, encoded(changes), i == n-1, engine, confidence); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`UPDATE books SET data=json_set(data,'$.isbn','9782221127483') WHERE id='grimmory:sample1'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestReviewPageAPI(t *testing.T) {
	a := communityApp(t)
	const endpoint = "mcp/inbox"
	call(t, a, "", endpoint, M{}, 401)
	for _, who := range []string{"Alice", "Bob", "Lecteur"} {
		call(t, a, who, endpoint, M{}, 403)
	}
	seedReviewPages(t, a, 24)
	page := func(filter M, count, index, rows int) M {
		t.Helper()
		result := call(t, a, "Admin", endpoint, filter, 200)
		if number(result["pending"]) != 23 || number(result["applied"]) != 1 || number(result["count"]) != int64(count) || number(result["page"]) != int64(index) || len(asList(result["inbox"])) != rows || number(result["pages"]) != int64(max(1, (count+19)/20)) {
			t.Fatalf("filter %v: got %v matches, page %v/%v with %d items", filter, result["count"], result["page"], result["pages"], len(asList(result["inbox"])))
		}
		return result
	}
	page(M{}, 23, 0, 20)
	page(M{"minimum": 90}, 11, 0, 11)
	page(M{"minimum": 80}, 21, 0, 20)
	page(M{"query": "ILES", "page": 4}, 23, 1, 3)
	page(M{"query": "fantastique", "approved": true}, 1, 0, 1)
	page(M{"query": "franquin", "engine": "mcp"}, 11, 0, 11)
	page(M{"query": "Lucie Martin", "engine": "local"}, 12, 0, 12)
	page(M{"query": "9782221127483"}, 1, 0, 1)
	page(M{"query": "coeurs", "page": 1}, 23, 1, 3)
	page(M{"query": "absent"}, 0, 0, 0)
	page(M{"page": 99}, 23, 1, 3)
	for _, bad := range []M{{"engine": "other"}, {"page": -1}, {"minimum": 101}, {"query": strings.Repeat("x", 257)}, {"approved": "yes"}} {
		call(t, a, "Admin", endpoint, bad, 400)
	}
}

func TestReviewPageSizeAndOrder(t *testing.T) {
	a := testApp(t)
	seedReviewPages(t, a, 244)
	all := call(t, a, "Admin", "mcp/inbox", nil, 200)
	var want, got []int64
	for _, row := range asList(all["inbox"]) {
		if !yes(obj(row)["approved"]) {
			want = append(want, number(obj(row)["id"]))
		}
	}
	for i := range 13 {
		page := call(t, a, "Admin", "mcp/inbox", M{"page": i}, 200)
		if i == 0 {
			t.Logf("JSON bytes: full %d, first page %d", len(encoded(all)), len(encoded(page)))
		}
		if len(asList(page["inbox"])) > 20 {
			t.Fatal("unbounded review page")
		}
		for _, row := range asList(page["inbox"]) {
			r := obj(row)
			if len(asList(r["fields"])) != 3 || !yes(r["stale"]) || yes(r["selectable"]) {
				t.Fatal("expected a stale card with three comparisons")
			}
			for _, name := range []string{"fingerprint", "book_id", "snapshot", "revision", "changes", "evidence"} {
				if _, exists := r[name]; exists {
					t.Fatal("internal field exposed", name)
				}
			}
			got = append(got, number(r["id"]))
		}
	}
	if !slices.Equal(want, got) || len(want) != 243 {
		t.Fatal("missing or reordered proposals")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := a.reviewPage(ctx, user{ID: 1, Admin: 1}, M{"query": "franquin"}); err != context.Canceled {
		t.Fatal("cancelled review", err)
	}
}
