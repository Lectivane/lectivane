package core

import (
	"strings"
	"testing"
)

func TestDirectoryPolicyAndAddresses(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	ctx := t.Context()
	if err := a.exec(ctx, `INSERT OR REPLACE INTO policies(user_id,rules,daily) VALUES(4,'{"audio":"deny"}',12)`); err != nil {
		t.Fatal(err)
	}
	if err := a.saveRecipient(ctx, 4, M{"address": "local@example.org", "automatic": true}); err != nil {
		t.Fatal(err)
	}
	find := func(records any) M {
		t.Helper()
		for _, raw := range asList(records) {
			if r := obj(raw); number(r["id"]) == 4 {
				if number(r["daily"]) != 12 || obj(r["rules"])["audio"] != "deny" {
					t.Fatal("missing policy")
				}
				return r
			}
		}
		t.Fatal("local account missing")
		return nil
	}
	admin := call(t, a, "Admin", "state", nil, 200)
	row := find(admin["users"])
	if row["address"] != "local@example.org" || row["automatic"] != true || row["device"] != "" {
		t.Fatal("missing delivery preferences")
	}
	sponsorReader(t, a, 4)
	manager := call(t, a, "Alice", "state", nil, 200)
	readers := obj(manager["community"])["readers"]
	if find(readers)["address"] != nil || strings.Contains(encoded(readers), "local@example.org") {
		t.Fatal("address shared with manager")
	}
}
