package core

import (
	"strings"
	"testing"
)

func TestAdminSetupAccess(t *testing.T) {
	a := communityApp(t)
	for _, kind := range []string{"smtp", "oidc", "webhook", "scheduler"} {
		path := "forms/" + kind
		call(t, a, "", path, nil, 401)
		for _, who := range []string{"Alice", "Bob", "Lecteur"} {
			call(t, a, who, path, nil, 403)
		}
		got := call(t, a, "Admin", path, nil, 200)
		doc := str(got, "html")
		if strings.Count(doc, "<form ") != 1 || !strings.Contains(doc, `data-form="`+kind+`"`) || !strings.Contains(doc, `type="submit"`) {
			t.Fatalf("bad setup for %s", kind)
		}
	}
	call(t, a, "Admin", "forms/unknown", nil, 404)
}

func TestAdminSetupScheduler(t *testing.T) {
	a := communityApp(t)
	a.cfg.Defaults.parallel = 6
	view := func() string { return str(call(t, a, "Admin", "forms/scheduler", nil, 200), "html") }
	if !strings.Contains(view(), `value="6" required min="1" max="8"`) {
		t.Fatal("deployment default ignored")
	}
	for _, n := range []int{0, 9} {
		call(t, a, "Admin", "scheduler", M{"parallel": n}, 400)
	}
	settings := M{"parallel": 3, "paused": true}
	call(t, a, "Alice", "scheduler", settings, 403)
	call(t, a, "Admin", "scheduler", settings, 200)
	html := view()
	if !strings.Contains(html, `name="paused" checked`) || !strings.Contains(html, `value="3"`) {
		t.Fatal("scheduler did not use saved settings")
	}
	for _, mode := range []string{"state", "state?forms=lazy"} {
		state := call(t, a, "Admin", mode, nil, 200)
		if !yes(state["paused"]) || (state["scheduler"] == nil) != (mode != "state") {
			t.Fatalf("scheduler projection in %s", mode)
		}
	}
}

func TestAdminSetupPrivateFields(t *testing.T) {
	a := testApp(t)
	secret := random()
	for _, tc := range []struct {
		kind             string
		config           M
		required, absent []string
	}{
		{"smtp", M{"enabled": true, "password": secret, "fromName": "<Lectivane>", "security": "relay", "from": "test@example.invalid", "linkBase": "https://lecture.example.org", "formats": []string{"audio"}},
			[]string{`id="smtpLogin" hidden`, `name="linkBase" type="url" value="https://lecture.example.org"`, `name="audio" checked`, "&lt;Lectivane&gt;", `id="senderPreview"`, `name="password" type="password" value=""`}, []string{`name="book" checked`, "<Lectivane>"}},
		{"oidc", M{"base": "https://app.invalid", "method": "none", "secret": secret, "adminGroup": "<Admin>"},
			[]string{`id="oidcSecret" hidden`, "https://app.invalid/api/oidc/callback", "&lt;Admin&gt;", "<details open>", `name="secret" type="password" value=""`}, []string{"<Admin>"}},
		{"webhook", M{"token": secret, "url": "https://secret.invalid/" + secret, "events": []string{"done"}},
			[]string{`name="done" checked`, `name="clearToken"`, "Vide pour conserver"}, []string{"secret.invalid", `name="failed" checked`}},
	} {
		if err := a.put(t.Context(), tc.kind, tc.config); err != nil {
			t.Fatal(err)
		}
		result := call(t, a, "Admin", "forms/"+tc.kind, nil, 200)
		doc := str(result, "html")
		if strings.Contains(encoded(result), secret) {
			t.Fatalf("%s included credential", tc.kind)
		}
		for _, expected := range tc.required {
			if !strings.Contains(doc, expected) {
				t.Errorf("%s missing %s", tc.kind, expected)
			}
		}
		for _, bad := range tc.absent {
			if strings.Contains(doc, bad) {
				t.Errorf("%s unexpected %s", tc.kind, bad)
			}
		}
	}
}
