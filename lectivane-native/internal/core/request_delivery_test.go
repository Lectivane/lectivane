package core

import (
	"strings"
	"testing"
)

func TestRequestDeliveryOptions(t *testing.T) {
	p := panel{lang: "fr"}
	rec := M{"address": "reader@example.org", "device": "tablet@kindle.com"}
	r := M{"format": "book", "bytes": kindleLimit, "filename": "book.EPUB"}
	options := p.deliveryOptions(r, rec, false, true)
	if len(options) != 2 || !strings.HasPrefix(options[1].value, "device:") || strings.Contains(options[1].label, "tablet@") || strings.Contains(options[0].label, "reader@") {
		t.Fatal("private address exposed or device lost")
	}
	for _, test := range []struct {
		name string
		size int64
		link bool
		want int
	}{
		{"title.cbz", 10, false, 1}, {"book.pdf", kindleLimit + 1, false, 1}, {"text.epub", 1, true, 1},
		{"", 0, false, 2}, {"book.txt", kindleLimit, false, 2},
	} {
		r["filename"], r["bytes"] = test.name, test.size
		if len(p.deliveryOptions(r, rec, test.link, false)) != test.want {
			t.Fatalf("incorrect options for %s", test.name)
		}
	}
	r["format"] = "audio"
	if len(p.deliveryOptions(r, rec, false, false)) != 1 {
		t.Fatal("device offered for audio")
	}
}

func TestRequestDeliveryHTTP(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(a.put(ctx, "smtp", M{"enabled": true, "maxMB": 20, "linkBase": "https://books.invalid", "formats": []string{"book"}}))
	must(a.put(ctx, "sendgrimmory", M{"enabled": true, "formats": []string{"book"}, "url": "https://hidden.invalid"}))
	must(a.exec(ctx, `INSERT OR REPLACE INTO recipients(user_id,address,device,automatic) VALUES(2,'reader@example.org','reader@kindle.com',0)`))
	const emailPath = "forms/request/emailBook/1"
	const sendPath = "forms/request/sendFile/1"
	call(t, a, "Alice", emailPath, nil, 403)
	must(a.exec(ctx, `UPDATE requests SET status='done',filename='book.epub',bytes=45088768 WHERE id=1`))
	for _, who := range []string{"Alice", "Admin"} {
		for _, endpoint := range []string{"state?forms=lazy&directory=lazy", "activity"} {
			request := obj(asList(call(t, a, who, endpoint, nil, 200)["requests"])[0])
			if number(request["mailLimitMB"]) != 20 || !yes(request["recipientMailLink"]) || strings.Contains(encoded(request), "reader@") {
				t.Fatalf("unexpected link eligibility or personal data in %s for %s", endpoint, who)
			}
		}
	}
	call(t, a, "Bob", emailPath, nil, 404)
	call(t, a, "Alice", sendPath, nil, 403)
	page := str(call(t, a, "Admin", sendPath, nil, 200), "html")
	if !strings.Contains(page, "Grimmory") || strings.Contains(page, "hidden.invalid") {
		t.Fatal("incorrect import destination")
	}
	check := func(sent bool) {
		body := str(call(t, a, "Alice", emailPath, nil, 200), "html")
		if !strings.Contains(body, "48 h") || strings.Contains(body, "@kindle.com") || strings.Contains(body, `name="resend"`) != sent || strings.Contains(body, "books.invalid") {
			t.Fatal("link, recipient or resend incorrect")
		}
	}
	check(false)
	must(a.exec(ctx, `INSERT INTO imports(request_id,target,status,destination,updated) VALUES(1,'email','linked','test',1),(1,'grimmory','accepted','test',1)`))
	check(true)
	call(t, a, "Admin", sendPath, nil, 403)
	must(a.exec(ctx, `DELETE FROM imports WHERE request_id=1 AND target='email'`))
	must(a.exec(ctx, `UPDATE requests SET bytes=512 WHERE id=1`))
	body := str(call(t, a, "Alice", emailPath, nil, 200), "html")
	if !strings.Contains(body, `name="recipientType"`) || !strings.Contains(body, "reader@kindle.com") {
		t.Fatal("reader device not offered")
	}
	call(t, a, "Alice", "mail", M{"id": 1, "recipientType": "other"}, 400)
	device := recipientRef(1, "device", "reader@kindle.com")
	if !strings.Contains(body, device) {
		t.Fatal("device selection absent")
	}
	call(t, a, "Alice", "mail", M{"id": 1, "recipientType": recipientRef(1, "device", "previous@kindle.com")}, 409)
	call(t, a, "Alice", "mail", M{"id": 1, "recipientType": device}, 200)
	saved, err := a.one(ctx, "SELECT destination FROM imports WHERE target='email' AND request_id=1")
	must(err)
	if !strings.HasPrefix(str(saved, "destination"), "manual:device:") {
		t.Fatal("device choice lost in queue")
	}
}

func TestRequestDeliveryUsesOriginalProfile(t *testing.T) {
	a := testApp(t)
	t.Setenv("INCOMING_DIR", t.TempDir())
	if err := a.put(t.Context(), "torrent", M{"client": "transmission", "retrieval": "folder"}); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		client, mode   string
		manual, direct bool
	}{
		{"qbittorrent", "api", false, true}, {"transmission", "api", true, false}, {"qbittorrent", "folder", true, false}, {"qbittorrent", "auto", true, true},
	} {
		if err := a.put(t.Context(), "torrent_alt", M{"client": "qbittorrent", "retrieval": test.mode}); err != nil {
			t.Fatal(err)
		}
		p := panel{lang: "fr"}
		a.externalFileField(&p, M{"source": "torrent", "torrentClient": test.client, "external": true})
		body := p.String()
		if strings.Contains(body, `name="file"`) != test.manual || strings.Contains(body, "qBittorrent") != test.direct {
			t.Fatalf("wrong retrieval for %s/%s", test.client, test.mode)
		}
	}
}
