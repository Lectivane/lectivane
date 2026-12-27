package core

import (
	"regexp"
	"strings"
	"testing"
)

func TestPasswordResetByMail(t *testing.T) {
	a := testApp(t)
	c, sent, inbox := mailSink(t)
	c["test"] = false
	call(t, a, "Admin", "smtp", c, 200)
	const path = "reset-by-mail/2"
	const addr = "alice@example.org"
	request := M{"mailAddress": addr}
	call(t, a, "Alice", path, request, 403)
	call(t, a, "Admin", path, request, 400)
	call(t, a, "Admin", "recipients/2", M{"address": addr}, 200)
	call(t, a, "Admin", path, M{"mailAddress": "another@example.org"}, 409)
	if sent.Load() != 0 {
		t.Fatal("unexpected recipient")
	}
	call(t, a, "Admin", "users/2", M{"password": "initial-123456"}, 200)
	call(t, a, "", "login", M{"name": "Alice", "password": "initial-123456"}, 200)
	sendCode := func() string {
		result := call(t, a, "Admin", path, request, 200)
		msg := <-inbox
		code := regexp.MustCompile(`LV-[A-Z2-7]{26}`).FindString(msg)
		if code == "" || strings.Contains(encoded(result), code) || !strings.Contains(msg, "To: "+addr) || !strings.Contains(msg, "20 minutes") || strings.Contains(msg, "attachment;") {
			t.Fatal("mail invalide")
		}
		return code
	}
	old := sendCode()
	code := sendCode()
	if old == code {
		t.Fatal("code réutilisé")
	}
	login := func(code string, status int) M {
		return call(t, a, "", "login", M{"name": "Alice", "password": code}, status)
	}
	login(old, 401)
	if !yes(login(code, 200)["changeRequired"]) {
		t.Fatal("aucun changement demandé")
	}
	var count int
	var hash string
	if err := a.db.QueryRow("SELECT token_hash, (SELECT count(*) FROM sessions WHERE user_id=2) FROM password_resets WHERE user_id=2").Scan(&hash, &count); err != nil || hash != digest(code) || count != 1 {
		t.Fatal("code ou session incorrect", err, count)
	}
	login("initial-123456", 200)
	payload := M{"name": "Bob", "token": code, "password": "nouveau-12345"}
	call(t, a, "", "password/reset", payload, 401)
	payload["name"] = "Alice"
	payload["password"] = code
	call(t, a, "", "password/reset", payload, 400)
	payload["password"] = "nouveau-12345"
	call(t, a, "", "password/reset", payload, 200)
	if err := a.db.QueryRow("SELECT (SELECT count(*) FROM sessions WHERE user_id=2)+(SELECT count(*) FROM password_resets WHERE user_id=2)").Scan(&count); err != nil || count != 0 {
		t.Fatal("anciennes sessions ou code actif", err)
	}
	call(t, a, "", "password/reset", payload, 401)
	login("initial-123456", 401)
	login(code, 401)
	login("nouveau-12345", 200)
}

func TestResetInvalidation(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	const address = "lecteur@example.org"
	const code = "LV-test"
	call(t, a, "Admin", "recipients/2", M{"address": address}, 200)
	check := func(want bool) {
		valid, err := a.validReset(ctx, "Alice", code)
		if err != nil || valid != want {
			t.Fatal("statut inattendu", valid, err)
		}
	}
	issue := func() {
		if err := a.exec(ctx, "INSERT INTO password_resets VALUES(2,?,?)", digest(code), now()+60000); err != nil {
			t.Fatal(err)
		}
		check(true)
	}
	issue()
	call(t, a, "Admin", "recipients/2", M{"address": address, "automatic": true}, 200)
	check(true)
	call(t, a, "Admin", "recipients/2", M{"address": "lecteur2@example.org"}, 200)
	check(false)
	issue()
	call(t, a, "Admin", "users/2", M{"password": "autre-password"}, 200)
	check(false)
	issue()
	call(t, a, "Admin", "users/2", M{"enabled": false}, 200)
	check(false)
	call(t, a, "Admin", "users/2", M{"enabled": true}, 200)
	issue()
	if e := a.exec(ctx, "UPDATE password_resets SET expires=0"); e != nil {
		t.Fatal(e)
	}
	check(false)
}

func TestResetMailFailureAndManagedAccounts(t *testing.T) {
	a := testApp(t)
	c := M{"host": "127.0.0.1", "port": 1, "enabled": true, "security": "relay", "from": "test@example.com", "formats": []string{"book"}}
	const addr = "alice@example.org"
	b := M{"mailAddress": addr}
	call(t, a, "Admin", "recipients/2", M{"address": addr}, 200)
	call(t, a, "Admin", "reset-by-mail/2", b, 400)
	call(t, a, "Admin", "smtp", c, 200)
	call(t, a, "Admin", "reset-by-mail/1", b, 403)
	call(t, a, "Admin", "reset-by-mail/2", b, 422)
	var n int
	if err := a.db.QueryRow("SELECT count(*) FROM password_resets").Scan(&n); err != nil || n != 0 {
		t.Fatal("code actif après un échec SMTP")
	}
	if err := a.exec(t.Context(), `INSERT INTO library_accounts(user_id,provider,server,subject) VALUES(2,'grimmory','server','alice'); INSERT INTO oidc_identities VALUES('issuer','bob',3,1)`); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Admin", "reset-by-mail/2", b, 403)
	call(t, a, "Admin", "reset-by-mail/3", b, 403)
}
