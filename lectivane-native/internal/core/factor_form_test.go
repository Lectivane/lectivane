package core

import (
	"strings"
	"testing"
)

func TestSecondFactorPanel(t *testing.T) {
	a := testApp(t)
	creds := M{"name": "Alice", "password": random()}
	call(t, a, "Admin", "users/2", creds, 200)
	_, c := authTry(t, a, "login", creds, nil, 200)
	view := "?view=panel&keys=1"
	authTry(t, a, "security/status"+view, M{}, nil, 401)
	status, _ := authTry(t, a, "security/status"+view, M{}, c, 200)
	if !strings.Contains(str(status, "html"), `data-factor="register"`) || !strings.Contains(str(status, "confirm"), `name="password"`) || status["keys"] != nil {
		t.Fatalf("missing method or proof: %v", status)
	}
	authTry(t, a, "security/totp-start"+view, M{}, c, 403)
	authTry(t, a, "security/unlock"+view, M{"password": creds["password"]}, c, 200)
	setup, _ := authTry(t, a, "security/totp-start"+view, M{}, c, 200)
	if setup["secret"] != nil || !strings.Contains(str(setup, "html"), `autocomplete="one-time-code"`) {
		t.Fatal("setup instructions")
	}
	status, _ = authTry(t, a, "security/status?view=panel", M{}, c, 200)
	if strings.Contains(encoded(status), "<code>") || status["register"] != nil {
		t.Fatal("status disclosed a secret or offered unavailable registration")
	}
	legacy, _ := authTry(t, a, "security/status", M{}, c, 200)
	if legacy["keys"] == nil || legacy["html"] != nil {
		t.Fatal("changed the default API")
	}
}

func TestSecondFactorControls(t *testing.T) {
	for _, tc := range []struct {
		otp      bool
		keys     int
		expected string
		last     bool
	}{
		{false, 1, "Code de secours", true}, {true, 0, "Code de l’application", true}, {true, 2, "Code de l’application", false}, {false, 5, "Code de secours", false},
	} {
		keys := []M{}
		for i := range tc.keys {
			keys = append(keys, M{"label": "<périphérique>", "id": text(i), "rp": "<serveur>"})
		}
		p := panel{lang: "fr"}
		result := p.factorStatus(M{"totp": tc.otp, "active": true, "keys": keys, "passkey": tc.keys > 0, "web": true, "codes": 3}, true, "localhost")
		body := str(result, "html")
		if strings.Contains(body, "<périphérique>") || strings.Contains(body, "<serveur>") || strings.Count(body, "factorKey") != tc.keys || !strings.Contains(body, "Codes de secours · 3") {
			t.Error("wrong keys or escaping")
		}
		if strings.Contains(str(result, "remove"), "désactivera") != tc.last || !strings.Contains(str(result, "confirm"), tc.expected) {
			t.Errorf("wrong removal warning or proof for %v", tc)
		}
		if (result["register"] != nil) != (tc.keys < 5) {
			t.Error("registration limit")
		}
	}
	for _, host := range []string{"127.0.0.1:8792", "example.org:8792", "127.0.0.1:8\"bad", "127.0.0.1:65536"} {
		p := panel{}
		out := p.factorStatus(M{"external": true}, false, host)
		if strings.Contains(str(out, "html"), "<a href=") != (host == "127.0.0.1:8792") || strings.Contains(str(out, "confirm"), "password") {
			t.Error("external account or invalid origin")
		}
	}
}
