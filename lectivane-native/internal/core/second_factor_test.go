package core

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

func authTry(t *testing.T, a *App, path string, b M, c *http.Cookie, want int) (M, *http.Cookie) {
	t.Helper()
	r := httptest.NewRequest("POST", "http://localhost:8792/api/"+path, strings.NewReader(encoded(b)))
	r.Header.Set("X-Lectivane", "1")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://localhost:8792")
	if c != nil {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s HTTP %d au lieu de %d", path, w.Code, want)
	}
	var out M
	if json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Fatal("json")
	}
	for _, nc := range w.Result().Cookies() {
		if nc.Value != "" {
			return out, nc
		}
	}
	return out, nil
}
func TestSelfRecovery(t *testing.T) {
	a := testApp(t)
	cfg, sent, inbox := mailSink(t)
	cfg["test"] = false
	call(t, a, "Admin", "smtp", cfg, 200)
	call(t, a, "Admin", "recipients/2", M{"address": "alice@example.org"}, 200)
	call(t, a, "Admin", "users/2", M{"password": "initial-123456"}, 200)
	req := func(name string) M { return call(t, a, "", "password/forgot", M{"name": name}, 202) }
	missing := req("does not exist")
	if encoded(req("alice@example.org")) != encoded(missing) {
		t.Fatal("enumeration")
	}
	var msg string
	select {
	case msg = <-inbox:
	case <-time.After(5 * time.Second):
		t.Fatal("mail")
	}
	code := regexp.MustCompile(`LV-[A-Z2-7]{26}`).FindString(msg)
	if code == "" || strings.Contains(msg, "?reset=1") || strings.Contains(encoded(missing), code) {
		t.Fatal("reset content")
	}
	waitFor(t, func() bool { ok, _ := a.validReset(t.Context(), "Alice", code); return ok })
	req("Alice")
	req("Alice")
	call(t, a, "", "login", M{"name": "Alice", "password": "initial-123456"}, 200)
	waitFor(t, func() bool { return len(a.recoverySlots) == 0 })
	if sent.Load() != 1 {
		t.Fatal("too many messages")
	}
	b := M{"name": "Alice", "token": code, "password": "nouveau-123456"}
	call(t, a, "", "password/reset", b, 200)
	call(t, a, "", "password/reset", b, 401)
	call(t, a, "", "login", M{"name": "Alice", "password": "nouveau-123456"}, 200)
	req("unknown")
	call(t, a, "", "password/forgot", M{"name": "Alice"}, 429)
	link, e := recoveryMail("a & b", code, "https://books.example.org")
	if e != nil || !strings.Contains(link.HTML, "https://books.example.org/connexion?reset=1#") || !strings.Contains(link.Plain, "name=a+%26+b") {
		t.Fatal("reset URL")
	}
}
func TestSecondFactorLogin(t *testing.T) {
	a := testApp(t)
	creds := M{"name": "Alice", "password": "initial-123456"}
	call(t, a, "Admin", "users/2", creds, 200)
	login := func() (M, *http.Cookie) { return authTry(t, a, "login", creds, nil, 200) }
	_, prior := login()
	_, c := login()
	op := func(s string, b M, want int) M { res, _ := authTry(t, a, "security/"+s, b, c, want); return res }
	op("totp-start", M{}, 403)
	op("unlock", M{"password": "wrong-123456"}, 401)
	op("unlock", M{"password": creds["password"]}, 200)
	secret := str(op("totp-start", M{}, 200), "secret")
	code, e := totp.GenerateCode(secret, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("GET", "/api/security/qr", nil)
	r.AddCookie(c)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || w.Body.Len() < 90 {
		t.Fatal("no QR")
	}
	op("totp-save", M{"code": "abc"}, 401)
	recovery := stringsOf(op("totp-save", M{"code": code}, 200)["recovery"])
	if len(recovery) != 8 {
		t.Fatal("backup codes")
	}
	authTry(t, a, "security/status", M{}, prior, 401)
	op("unlock", M{"password": creds["password"]}, 401)
	op("unlock", M{"code": code}, 401)
	first, c := login()
	if !yes(first["mfa"]) || c == nil || c.Name != pendingCookie {
		t.Fatal("2FA not required")
	}
	authTry(t, a, "security/status", M{}, &http.Cookie{Name: cookie, Value: c.Value}, 401)
	op("login-info", M{}, 200)
	op("login-finish", M{"code": code}, 401)
	_, fresh := authTry(t, a, "security/login-finish", M{"code": recovery[0]}, c, 200)
	if fresh == nil || fresh.Name != cookie {
		t.Fatal("missing session")
	}
	op("login-finish", M{"code": recovery[1]}, 401)
	c = fresh
	if number(op("status", M{}, 200)["codes"]) != 7 {
		t.Fatal("single use")
	}
	op("unlock", M{"code": recovery[0]}, 401)
	op("unlock", M{"code": recovery[1]}, 200)
	op("register-key", M{}, 200)
	op("save-key", M{"credential": M{}}, 401)
	op("remove-totp", M{}, 200)
	if yes(op("status", M{}, 200)["active"]) {
		t.Fatal("still active")
	}
	if result, _ := login(); yes(result["mfa"]) {
		t.Fatal("still enforced")
	}
}
func TestPasskeyOrigins(t *testing.T) {
	a := &App{cfg: Config{Defaults: DeploymentDefaults{publicURL: "https://lectivane.example.org"}}}
	for origin, ok := range map[string]bool{"http://127.0.0.1:8792": false, "http://localhost:8792": true, "https://lectivane.example.org": true, "https://fake.example.org": false, "http://lectivane.example.org": false} {
		r := httptest.NewRequest("POST", origin+"/api/security/register-key", nil)
		r.Header.Set("Origin", origin)
		if _, rp := a.keyOrigin(r); (rp != "") != ok {
			t.Fatal(origin)
		}
	}
}
