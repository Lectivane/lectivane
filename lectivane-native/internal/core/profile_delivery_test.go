package core

import "testing"

func TestMailCapabilities(t *testing.T) {
	for _, address := range []string{"user@Kindle.com", "user@free.kindle.com", "user@kindle.cn"} {
		row := M{"device": address, "address": "user@example.org"}
		mailCapabilities(row, "https://example.org")
		policy := obj(row["devicePolicy"])
		if !yes(row["mailLink"]) || number(policy["maxBytes"]) != 50000000 || encoded(policy["formats"]) != `["epub","pdf","txt"]` {
			t.Fatal("inconsistent reader rules")
		}
		if checkDevice(address, "epub", kindleLimit) != nil || checkDevice(address, "epub", kindleLimit+1) == nil {
			t.Fatal("incorrect limit at boundary")
		}
	}
	for _, c := range []M{
		{"address": "user@kindle.cn"}, {"address": "a@sub.kindle.com"},
		{"address": "A@example.org", "device": "a@example.org"}, {"device": "user@kindle.com.example.org"},
	} {
		mailCapabilities(c, "https://example.org")
		if yes(c["mailLink"]) || c["devicePolicy"] != nil {
			t.Fatal("unexpected recipient capability")
		}
	}
}

func TestDeviceRecipient(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	if err := a.put(ctx, "smtp", M{"enabled": true, "formats": []string{"book", "audio"}}); err != nil {
		t.Fatal(err)
	}
	profile := M{"theme": "dark", "color": "sunset", "format": "book", "language": "fr", "address": "alice@example.org", "device": "alice@kindle.com", "automatic": true}
	call(t, a, "Alice", "profile", combine(profile, M{"device": "broken"}), 400)
	call(t, a, "Alice", "profile", combine(profile, M{"device": "ALICE@example.org"}), 400)
	call(t, a, "Alice", "profile", profile, 200)
	mail := obj(call(t, a, "Alice", "state", nil, 200)["mail"])
	if mail["device"] != "alice@kindle.com" || mail["address"] != "alice@example.org" || yes(mail["mailLink"]) || number(obj(mail["devicePolicy"])["maxBytes"]) != kindleLimit {
		t.Fatal(mail)
	}
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book", "mail": true, "mailAddress": "alice@kindle.com"}, 200)
	row, e := a.one(ctx, requestSQL+" WHERE r.user_id=2")
	if e != nil {
		t.Fatal(e)
	}
	c, key, e := a.route(ctx, row, "email", true)
	if e != nil || c["address"] != "alice@kindle.com" || !yes(c["deviceDelivery"]) {
		t.Fatal(e, key)
	}
	personal, _, e := a.route(ctx, row, "email", false)
	if e != nil || personal["address"] != "alice@example.org" {
		t.Fatal("manual personal delivery", e)
	}
	call(t, a, "Alice", "profile", combine(profile, M{"device": "new@kindle.com"}), 200)
	if _, _, e = a.route(ctx, row, "email", true); e == nil {
		t.Fatal("changed device redirected an existing delivery")
	}
	call(t, a, "Alice", "profile", combine(profile, M{"address": ""}), 200)
	if !email(str(a.recipient(2), "device")) || email(str(a.recipient(2), "address")) {
		t.Fatal("device-only profile")
	}
	if checkDevice("device@kindle.com", "epub", 50000001) == nil || checkDevice("device@kindle.com", "cbz", 1024) == nil ||
		checkDevice("device@kindle.com", "pdf", 1024) != nil || checkDevice("device@example.org", "cbz", 1024) != nil {
		t.Fatal("reader support")
	}
}

func TestPersonalRecipient(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	if err := a.put(ctx, "smtp", M{"enabled": true, "formats": []string{"book"}}); err != nil {
		t.Fatal(err)
	}
	profile := M{"theme": "dark", "color": "sunset", "format": "book", "language": "fr", "id": "3"}
	edit := func(addr string) M { return combine(profile, M{"address": addr, "automatic": true}) }
	call(t, a, "Alice", "recipients/3", M{"address": "bob@example.org"}, 403)
	call(t, a, "Alice", "profile", edit("alice@example.org"), 200)
	call(t, a, "Alice", "profile", edit("x@example.org, y@example.org"), 400)
	call(t, a, "Alice", "profile", profile, 200)
	mail := obj(call(t, a, "Alice", "state", nil, 200)["mail"])
	if mail["address"] != "alice@example.org" || !yes(mail["automatic"]) || str(a.recipient(3), "address") != "" {
		t.Fatal("mauvais destinataire")
	}
	req := M{"id": "dune", "format": "book", "mail": true}
	call(t, a, "Alice", "requests", combine(req, M{"mailAddress": "old@example.org"}), 400)
	call(t, a, "Alice", "requests", combine(req, M{"mailAddress": "alice@example.org"}), 200)
	row, err := a.one(ctx, requestSQL+" WHERE r.user_id=2")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.route(ctx, row, "email", true); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Alice", "profile", edit("alice2@example.org"), 200)
	if _, _, err := a.route(ctx, row, "email", true); err == nil {
		t.Fatal("envoi redirigé")
	}
	call(t, a, "Alice", "profile", edit(""), 200)
	if v := a.recipient(2); str(v, "address") != "" || yes(v["automatic"]) {
		t.Fatal(v)
	}
}
