package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReaderShelfIsolation(t *testing.T) {
	a := testApp(t)
	cmd := M{"id": "dune", "state": "want"}
	call(t, a, "", "shelf", cmd, 401)
	call(t, a, "Alice", "shelf", cmd, 200)
	state := func(user string) M { return call(t, a, user, "state", nil, 200) }
	if len(asList(state("Bob")["shelf"])) != 0 || len(asList(state("Admin")["shelf"])) != 0 {
		t.Fatal("étagère visible")
	}
	call(t, a, "Alice", "shelf", M{"id": "dune", "state": "read"}, 200)
	items := asList(state("Alice")["shelf"])
	if len(items) != 1 || obj(items[0])["state"] != "read" {
		t.Fatal(items)
	}
	call(t, a, "Admin", "policies/2", M{"shelf": false}, 200)
	if len(asList(state("Alice")["shelf"])) > 0 {
		t.Fatal("étagère non désactivée")
	}
	call(t, a, "Alice", "shelf", cmd, 403)
	call(t, a, "Admin", "policies/2", M{"shelf": true}, 200)
	if len(asList(state("Alice")["shelf"])) != 1 {
		t.Fatal("étagère perdue")
	}
	call(t, a, "Alice", "shelf", M{"id": "dune", "state": "remove"}, 200)
	if len(asList(state("Alice")["shelf"])) != 0 {
		t.Fatal("suppression")
	}
}

func TestAvailabilityPerReaderOnce(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(a.put(ctx, "smtp", M{"enabled": true}))
	must(a.put(ctx, "grimmory", M{"enabled": true}))
	cmd := M{"id": "dune", "format": "book"}
	call(t, a, "Alice", "availability", cmd, 400)
	device := "reader@kindle.example"
	must(a.write(ctx, func(tx *sql.Tx) error {
		for _, id := range []int64{1, 2, 3} {
			if err := setRecipient(tx, id, fmt.Sprintf("reader%d@example.org", id), &device, false); err != nil {
				return err
			}
		}
		return nil
	}))
	for _, name := range []string{"Alice", "Admin", "Bob", "Alice"} {
		call(t, a, name, "availability", cmd, 200)
	}
	call(t, a, "Bob", "availability", combine(cmd, M{"remove": true}), 200)
	calls := map[string]int{}
	send := func(ctx context.Context, address string, m mailContent) error {
		calls[address]++
		if !strings.Contains(m.Plain, "Grimmory") || !strings.Contains(m.HTML, "Dune") || strings.Contains(m.Plain, "pièce jointe") {
			t.Fatal(m.Plain)
		}
		if address == "reader2@example.org" && calls[address] == 1 {
			return errors.New("offline")
		}
		return nil
	}
	must(a.exec(ctx, `INSERT INTO library VALUES('personal:2','dune','book'),('local','dune','book'),('grimmory','dune','audio')`))
	a.deliverWatches(ctx, send)
	if len(calls) != 0 {
		t.Fatal("alerte sans fichier")
	}
	must(a.exec(ctx, `INSERT INTO library VALUES('grimmory','dune','book');UPDATE availability_watches SET next_try=0`))
	call(t, a, "Alice", "notifications", M{"email": M{"pauseWatches": true}}, 200)
	a.deliverWatches(ctx, send)
	if len(calls) != 1 || calls["reader1@example.org"] != 1 {
		t.Fatal("pause did not isolate accounts", calls)
	}
	call(t, a, "Alice", "notifications", M{"email": M{"pauseWatches": false}}, 200)
	a.deliverWatches(ctx, send)
	a.deliverWatches(ctx, send)
	if calls["reader1@example.org"] != 1 || calls["reader2@example.org"] != 1 || len(calls) != 2 {
		t.Fatal(calls)
	}
	must(a.exec(ctx, "UPDATE availability_watches SET next_try=0"))
	a.deliverWatches(ctx, send)
	if calls["reader1@example.org"] != 1 || calls["reader2@example.org"] != 2 {
		t.Fatal(calls)
	}
	call(t, a, "Alice", "availability", cmd, 409)
}

func TestReaderWaitingAndConfirmation(t *testing.T) {
	for _, mode := range []string{"allow", "confirm"} {
		t.Run(mode, func(t *testing.T) {
			a := testApp(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, `[{"protocol":"torrent","title":"Autre Roman John Smith FR EPUB","downloadUrl":"https://test.invalid/1","seeders":3}]`)
			}))
			defer srv.Close()
			call(t, a, "Admin", "services/prowlarr", M{"enabled": true, "key": "index", "url": srv.URL}, 200)
			call(t, a, "Admin", "services/torrent", M{"enabled": true, "url": srv.URL, "auth": "password", "username": "u", "password": "p"}, 200)
			call(t, a, "Admin", "policies/2", M{"book": "auto", "distantResults": mode}, 200)
			if e := a.exec(t.Context(), `INSERT INTO requests(id,user_id,book_id,format,status,created,updated,category) VALUES(1,2,'dune','book','waiting',1,1,'book');INSERT INTO autoselect VALUES(1,'review',NULL)`); e != nil {
				t.Fatal(e)
			}
			call(t, a, "Bob", "requests/1/releases", M{}, 403)
			call(t, a, "Alice", "requests/1/start", M{"source": "torrent"}, 403)
			get := func() M {
				res := call(t, a, "Alice", "requests/1/releases", M{}, 200)
				rows := asList(res["distant"])
				if len(rows) != 1 || yes(obj(rows[0])["direct"]) != (mode == "confirm") {
					t.Fatal(res)
				}
				return M{"ticket": obj(rows[0])["ticket"]}
			}
			call(t, a, "Alice", "requests/1/choose", get(), 403)
			in := get()
			in["acknowledge"] = true
			call(t, a, "Bob", "requests/1/choose", in, 403)
			res := call(t, a, "Alice", "requests/1/choose", in, 200)
			if yes(res["direct"]) != (mode == "confirm") {
				t.Fatal(res)
			}
			r, err := a.requestRow(t.Context(), 1)
			if err != nil || mode == "allow" && r["status"] != "pending" || mode == "confirm" && r["status"] == "pending" {
				t.Fatal(err, r["status"])
			}
		})
	}
}

func TestDeleteOwnCancelledFromQueue(t *testing.T) {
	a := testApp(t)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	call(t, a, "Alice", "requests/1/cancel", M{}, 200)
	item := obj(asList(call(t, a, "Alice", "activity", nil, 200)["requests"])[0])
	if !yes(item["canDelete"]) {
		t.Fatal(item)
	}
	call(t, a, "Bob", "requests/1/delete", item, 403)
	call(t, a, "Alice", "requests/1/delete", item, 200)
}
