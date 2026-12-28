package core

import (
	"strings"
	"testing"
)

func TestLazyFormsState(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	secret := random()
	for key, c := range map[string]M{
		"oidc":         {"label": "Login", "clientId": "private-id", "secret": secret},
		"smtp":         {"enabled": true, "username": "private-id", "linkBase": "https://private.invalid", "from": "contact@example.invalid"},
		"mailTemplate": {"subject": "private-subject"},
		"webhook":      {"token": secret, "url": "https://private.invalid"},
		"torrent":      {"username": "private-id", "retrieval": "api", "client": "qbittorrent"},
		"torrent_alt":  {"username": "private-id", "client": "transmission", "retrieval": "folder"},
		"kavita":       {"enabled": true, "key": secret, "url": "https://kavita.invalid", "shareFiles": true, "libraryId": 123, "detectShelves": false},
	} {
		if err := a.put(ctx, key, c); err != nil {
			t.Fatal(err)
		}
	}
	full := call(t, a, "Admin", "state", nil, 200)
	small := call(t, a, "Admin", "state?forms=lazy", nil, 200)
	if full["mailTemplate"] == nil || small["mailTemplate"] != nil {
		t.Fatal("mail editor not deferred")
	}
	for _, bad := range []string{"private-id", "private-subject", "private.invalid", secret} {
		if strings.Contains(encoded(small), bad) {
			t.Fatal("unneeded configuration in lazy state")
		}
	}
	for _, raw := range asList(small["services"]) {
		s := obj(raw)
		c := obj(s["config"])
		if s["fields"] != nil {
			t.Fatal("unexpected fields")
		}
		switch s["id"] {
		case "torrent":
			if c["retrieval"] != "api" || obj(s["alternative"])["retrieval"] != "folder" {
				t.Fatal("missing retrieval options")
			}
		case "kavita":
			if c["url"] != "https://kavita.invalid" || c["libraryId"] != nil || c["detectShelves"] != nil || !yes(c["shareFiles"]) {
				t.Fatal("missing library controls")
			}
		}
	}
	if len(encoded(full)) <= len(encoded(small)) {
		t.Fatal("unnecessary payload")
	}
	if obj(small["oidc"])["label"] != "Login" || !yes(obj(small["mail"])["enabled"]) {
		t.Fatal("missing login or mail state")
	}
}

func TestMailEditorSetup(t *testing.T) {
	a := communityApp(t)
	const path = "forms/mailTemplate"
	for _, who := range []string{"Alice", "Bob", "Lecteur"} {
		call(t, a, who, path, nil, 403)
	}
	if err := a.put(t.Context(), "mailTemplate", M{"subject": "<titre>", "body": "</textarea><img>"}); err != nil {
		t.Fatal(err)
	}
	result := call(t, a, "Admin", path, nil, 200)
	doc := str(result, "html")
	if strings.Contains(doc, "<img>") || !strings.Contains(doc, "&lt;titre&gt;") || strings.Count(doc, "data-variable=") != 4 || encoded(result["defaults"]) != encoded(defaultMailText) {
		t.Fatal("unsafe or incomplete editor")
	}
}
