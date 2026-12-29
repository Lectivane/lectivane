package core

import (
	"context"
	"strings"
	"testing"
)

func TestNoticeLibraryConfirmation(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	cfg := M{"enabled": true, "url": "https://sink.invalid/alerts", "events": []string{"library_proposed"}}
	call(t, a, "Alice", "notifications", M{"webhook": cfg}, 403)
	call(t, a, "Lecteur", "notifications", M{"webhook": cfg}, 403)
	smtp, _, _ := mailSink(t)
	smtp["test"] = false
	call(t, a, "Admin", "smtp", smtp, 200)
	address := "operator@example.org"
	call(t, a, "Admin", "recipients/1", M{"address": address}, 200)
	call(t, a, "Admin", "notifications", M{"webhook": cfg, "email": M{"enabled": true, "recipient": recipientRef(1, "alerts", address), "events": []string{"library_proposed"}}}, 200)
	url := "https://private.example.org"
	id := str(call(t, a, "Alice", "community/server", M{"provider": "kavita", "label": "Albums", "url": url}, 200), "id")
	inbox := func(name string, expected int) M {
		t.Helper()
		view := call(t, a, name, "state", nil, 200)
		if len(asList(view["confirmations"])) != expected || strings.Contains(encoded(view["confirmations"]), url) {
			t.Fatal("confirmation audience or secret", name)
		}
		return view
	}
	for _, name := range []string{"Alice", "Bob", "Lecteur"} {
		inbox(name, 0)
	}
	owner := inbox("Admin", 1)
	item := obj(asList(owner["confirmations"])[0])
	if item["library"] != id || item["tab"] != "all" || number(obj(owner["inboxActivity"])["unread"]) != 1 {
		t.Fatal("missing library notification", item)
	}
	call(t, a, "Admin", "activity/read", M{"seen": item["updated"]}, 200)
	if number(obj(inbox("Admin", 1)["inboxActivity"])["unread"]) != 0 {
		t.Fatal("read marker")
	}
	rows, err := a.query(ctx, "SELECT * FROM outbox ORDER BY route")
	if err != nil || len(rows) != 2 || number(rows[0]["route"]) != 0 {
		t.Fatal("confirmation fanout", err, len(rows))
	}
	sent := 0
	channel := noticeChannel{id: "webhook", send: func(_ context.Context, _ *App, _, p M) error {
		sent++
		if len(p) != 2 || p["event"] != "library_proposed" || str(p, "time") == "" {
			t.Fatal("unexpected external payload", p)
		}
		return nil
	}}
	a.deliverNotice(ctx, channel, rows[0])
	if sent != 1 {
		t.Fatal("owner webhook not delivered")
	}
	for _, lang := range []string{"fr", "en", "es", "it", "pt"} {
		msg, e := noticeMessage(lang, M{"event": "library_proposed", "id": 9, "title": url}, true)
		if e != nil || strings.Contains(msg.Plain, url) || strings.Contains(msg.Plain, "n°") || !strings.Contains(msg.Plain, interfaceText(lang, "À valider")) {
			t.Fatal("confirmation email", lang, e)
		}
	}
	call(t, a, "Admin", "community/access", M{"id": id, "manager": 2, "revision": 1}, 200)
	inbox("Admin", 0)
	a.deliverNotice(ctx, noticeChannel{id: "email", send: channel.send}, rows[1])
	if sent != 1 {
		t.Fatal("stale email after approval")
	}
	if e := a.exec(ctx, "UPDATE community_managers SET direct_library_add=1 WHERE user_id=2"); e != nil {
		t.Fatal(e)
	}
	if !yes(call(t, a, "Alice", "community/server", M{"provider": "komga", "label": "Direct", "url": "https://direct.example.org"}, 200)["approved"]) {
		t.Fatal("unexpected approval")
	}
	inbox("Admin", 0)
	var count int
	if err := a.db.QueryRow("SELECT count(*) FROM outbox").Scan(&count); err != nil || count != 0 {
		t.Fatal("direct or stale notice", err, count)
	}
}

func TestNoticeConfirmationResponsibility(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	hook := M{"enabled": true, "url": "https://manager.invalid/notify", "events": []string{"reader_proposed", "plex_requested", "transfer_proposed"}}
	for _, who := range []string{"Alice", "Bob"} {
		call(t, a, who, "notifications", M{"webhook": hook}, 200)
	}
	call(t, a, "Admin", "community/sponsor", M{"action": "assign", "user": 5, "manager": 2}, 200)
	notice := func(name string, want int) {
		t.Helper()
		if got := len(asList(call(t, a, name, "state", nil, 200)["confirmations"])); got != want {
			t.Fatalf("%s: %d != %d", name, got, want)
		}
	}
	notice("Alice", 1)
	notice("Admin", 0)
	notice("Bob", 0)
	call(t, a, "Admin", "community/sponsor", M{"action": "assign", "user": 5, "manager": 3}, 200)
	notice("Alice", 0)
	notice("Bob", 1)
	rows, err := a.query(ctx, "SELECT * FROM outbox ORDER BY id")
	if err != nil || len(rows) != 2 {
		t.Fatal("wrong number of routes", len(rows), err)
	}
	sent := 0
	ch := noticeChannel{id: "webhook", send: func(_ context.Context, _ *App, r, p M) error {
		sent++
		if number(r["user_id"]) != 3 || p["event"] != "reader_proposed" {
			t.Fatal("cross-account delivery")
		}
		return nil
	}}
	for _, row := range rows {
		a.deliverNotice(ctx, ch, row)
	}
	if sent != 1 {
		t.Fatal("unexpected recipient count", sent)
	}
	call(t, a, "Bob", "community/sponsor", M{"action": "accept", "user": 5}, 200)
	notice("Bob", 0)
	if err := a.exec(ctx, `INSERT INTO community_servers(id,provider,label,url,manager,approved,proposed_at)
 VALUES('plex-123456789abc','plex','Plex Maison','plex:private',2,0,?)`, now()); err != nil {
		t.Fatal(err)
	}
	notice("Admin", 1)
	notice("Alice", 0)
	call(t, a, "Admin", "plex/manage", M{"action": "approve", "id": "plex-123456789abc"}, 200)
	if err := a.exec(ctx, `INSERT INTO plex_requests(id,source,subject,login,expires) VALUES('private-ticket','plex-123456789abc','private-id','private-login',?)`, now()+7*day); err != nil {
		t.Fatal(err)
	}
	notice("Admin", 0)
	notice("Alice", 1)
	notice("Bob", 0)
	if strings.Contains(encoded(call(t, a, "Alice", "state", nil, 200)["confirmations"]), "private-") {
		t.Fatal("private Plex details in activity")
	}
	if err := a.exec(ctx, "UPDATE plex_requests SET expires=1"); err != nil {
		t.Fatal(err)
	}
	notice("Alice", 0)
}
