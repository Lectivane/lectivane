package core

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNoticeScopes(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	hook := func(url string) M {
		return M{"url": url, "token": random(), "enabled": true, "events": []string{"done"}}
	}
	instance, alice, bob := hook("https://owner.invalid/hook"), hook("https://alice.invalid/hook"), hook("https://bob.invalid/hook")
	call(t, a, "Admin", "webhook", instance, 200)
	call(t, a, "Alice", "webhook", alice, 403)
	call(t, a, "Alice", "smtp", M{}, 403)
	call(t, a, "Alice", "notifications", M{"webhook": alice}, 200)
	call(t, a, "Bob", "notifications", M{"webhook": bob}, 200)
	call(t, a, "Lecteur", "notifications", M{"webhook": bob}, 403)
	call(t, a, "Lecteur", "notifications", M{"email": M{"events": []string{"pending"}}}, 403)
	call(t, a, "", "forms/notifications", nil, 401)
	for _, who := range []string{"Admin", "Alice", "Bob", "Lecteur"} {
		form := str(call(t, a, who, "forms/notifications", nil, 200), "html")
		if strings.Contains(form, ".invalid/") || strings.Contains(form, str(alice, "token")) || strings.Contains(form, "webhookEnabled") != (who != "Lecteur") {
			t.Fatal("channel leaked to", who)
		}
	}
	for _, url := range []string{"http://test.invalid", "https://127.0.0.1", "https://192.168.1.1", "https://[::1]", "https://router.local:8080"} {
		call(t, a, "Alice", "notifications", M{"webhook": hook(url)}, 400)
	}
	if e := a.exec(ctx, `INSERT INTO requests(id,user_id,book_id,format,status,category,responsible,updated)
 VALUES(51,4,'dune','book','done','book',0,1),(52,5,'dune','book','done','book',2,1)`); e != nil {
		t.Fatal(e)
	}
	a.event(ctx, 51, "done")
	a.event(ctx, 52, "failed")
	a.event(ctx, 52, "done")
	rows, err := a.query(ctx, "SELECT o.*,n.user_id FROM outbox o JOIN notification_routes n ON n.route=o.route ORDER BY o.id")
	if err != nil || len(rows) != 2 || number(rows[0]["user_id"]) != 0 || number(rows[1]["user_id"]) != 2 {
		t.Fatal("wrong webhook audience", len(rows), err)
	}
	// Only the two touched channels participate in this transaction. Errors roll back both.
	call(t, a, "Alice", "notifications", M{"email": M{"pauseWatches": true}, "webhook": M{"enabled": true}}, 400)
	var n int
	if err = a.db.QueryRow("SELECT count(*) FROM notification_watch_pauses").Scan(&n); err != nil || n != 0 {
		t.Fatal("partial save", err)
	}
	call(t, a, "Alice", "notifications", M{"webhook": hook("https://new.invalid/path")}, 200)
	if err = a.db.QueryRow("SELECT count(*) FROM outbox WHERE route=0").Scan(&n); err != nil || n != 1 {
		t.Fatal("instance queue cleared", err)
	}
	if a.config("webhook")["token"] != instance["token"] {
		t.Fatal("changed instance hook")
	}
	transport := noticeChannel{id: "webhook", send: func(context.Context, *App, M, M) error { t.Fatal("stale dispatch"); return nil }}
	a.deliverNotice(ctx, transport, rows[1])
	a.event(ctx, 52, "done")
	if err = a.exec(ctx, "DELETE FROM community_managers WHERE user_id=2"); err != nil {
		t.Fatal(err)
	}
	if err = a.db.QueryRow("SELECT count(*) FROM notification_channels WHERE user_id=2").Scan(&n); err != nil || n != 0 {
		t.Fatal("secret retained", err)
	}
	call(t, a, "Alice", "notifications", M{"webhook": alice}, 403)
}

func TestNoticeMailAndRetry(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	smtp, sent, messages := mailSink(t)
	smtp["test"] = false
	address := "reader@example.org"
	input := M{"enabled": true, "events": []string{"done"}, "recipient": recipientRef(2, "alerts", address)}
	call(t, a, "Alice", "notifications", M{"email": input}, 400)
	call(t, a, "Admin", "smtp", smtp, 200)
	call(t, a, "Admin", "recipients/2", M{"address": address, "device": "ereader@example.org"}, 200)
	call(t, a, "Alice", "notifications", M{"email": input}, 200)
	// Turning off the shared SMTP service does not prevent pausing book watches.
	if e := a.put(ctx, "smtp", M{"enabled": false}); e != nil {
		t.Fatal(e)
	}
	call(t, a, "Alice", "notifications", M{"email": combine(input, M{"pauseWatches": true, "recipient": ""})}, 200)
	call(t, a, "Admin", "smtp", smtp, 200)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("wrong webhook")
		}
		w.WriteHeader(204)
	}))
	defer hook.Close()
	call(t, a, "Admin", "webhook", M{"url": hook.URL, "enabled": true, "events": []string{"done", "pending"}}, 200)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	var n int
	if err := a.db.QueryRow("SELECT count(*) FROM outbox WHERE route=0").Scan(&n); err != nil || n != 1 {
		t.Fatal("transactional notice", err)
	}
	a.event(ctx, 1, "done")
	rows, err := a.query(ctx, "SELECT * FROM outbox ORDER BY id")
	if err != nil || len(rows) != 3 {
		t.Fatal("unexpected fanout", len(rows), err)
	}
	var mail, web M
	for _, row := range rows {
		if number(row["route"]) > 0 {
			mail = row
		} else {
			web = row
		}
	}
	a.deliverNotice(ctx, noticeChannels[0], mail)
	select {
	case msg := <-messages:
		if !strings.Contains(msg, address) || strings.Contains(msg, "ereader@") || strings.Contains(msg, "Content-Disposition: attachment") || !strings.Contains(msg, "<mark@lectivane>") {
			t.Fatal("mail did not use personal address and standard template")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("mail not received")
	}
	a.deliverNotice(ctx, noticeChannels[0], mail)
	if sent.Load() != 1 {
		t.Fatal("duplicate mail")
	}
	retry := noticeChannel{id: "webhook", send: func(context.Context, *App, M, M) error { return errors.New("private") }}
	a.deliverNotice(ctx, retry, web)
	if err = a.db.QueryRow("SELECT attempts FROM outbox WHERE id=? AND after>?", web["id"], now()).Scan(&n); err != nil || n != 1 {
		t.Fatal("missing retry", err)
	}
	if err = a.exec(ctx, "UPDATE outbox SET after=0"); err != nil {
		t.Fatal(err)
	}
	a.deliverNotice(ctx, noticeChannels[1], web)
	if err = a.db.QueryRow("SELECT count(*) FROM outbox WHERE id=?", web["id"]).Scan(&n); err != nil || n != 0 {
		t.Fatal("webhook not delivered", err)
	}
	a.event(ctx, 1, "done")
	if e := a.write(ctx, func(tx *sql.Tx) error { return setRecipient(tx, 2, "new@example.org", nil, false) }); e != nil {
		t.Fatal(e)
	}
	call(t, a, "Alice", "notifications", M{"email": input}, 409)
	if e := a.db.QueryRow("SELECT count(*) FROM outbox WHERE route>0").Scan(&n); e != nil || n != 0 {
		t.Fatal("old mail redirected", e)
	}
}

func TestNoticeLanguageAndEscaping(t *testing.T) {
	for _, lang := range []string{"fr", "en", "es", "it", "pt"} {
		msg, e := noticeMessage(lang, M{"event": "done", "id": 9, "title": "<i>\r\nNext", "user": "private"}, false)
		if e != nil || strings.ContainsAny(msg.Subject, "\r\n") || !strings.Contains(msg.HTML, "&lt;i&gt;") || !strings.Contains(msg.HTML, `lang="`+lang+`"`) || strings.Contains(msg.HTML, "private") || !strings.Contains(msg.Subject, interfaceText(lang, "Téléchargement terminé")) {
			t.Fatal(lang, e)
		}
	}
}
