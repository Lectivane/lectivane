package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const removalPassword = "grande-bibliothèque-test"

func removalSession(t *testing.T, a *App, id int) string {
	t.Helper()
	secret, err := password(removalPassword, random())
	if err != nil {
		t.Fatal(err)
	}
	if err = a.exec(t.Context(), "UPDATE users SET password=? WHERE id=?", secret, id); err != nil {
		t.Fatal(err)
	}
	token := random()
	if err = a.exec(t.Context(), "INSERT INTO sessions VALUES(?,?,?)", digest(token), id, now()+600000); err != nil {
		t.Fatal(err)
	}
	return token
}
func removalCall(t *testing.T, a *App, key string, data M, want int) string {
	t.Helper()
	r := httptest.NewRequest("POST", "/api/account/delete", strings.NewReader(encoded(data)))
	r.Header.Set("X-Lectivane", "1")
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: cookie, Value: key})
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("delete: %d want %d %s", w.Code, want, w.Body.String())
	}
	if w.Code == 200 && !strings.Contains(w.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Fatal("session cookie retained")
	}
	return w.Body.String()
}
func assertAccountSQL(t *testing.T, a *App, q string, args ...any) {
	t.Helper()
	var ok bool
	if err := a.db.QueryRowContext(t.Context(), "SELECT "+q, args...).Scan(&ok); err != nil || !ok {
		t.Fatal(q, err)
	}
}
func TestRemoveLocalAccount(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	secret := removalSession(t, a, 5)
	data := M{"confirm": true, "current": removalPassword}
	removalCall(t, a, secret, M{"confirm": true, "current": removalPassword, "user": 4}, 400)
	removalCall(t, a, secret, M{"confirm": false, "current": removalPassword}, 400)
	removalCall(t, a, secret, M{"confirm": true, "current": "wrongpassword"}, 403)
	if e := a.exec(t.Context(), `INSERT INTO sessions VALUES('another',5,9999999999999);
 INSERT INTO profiles(user_id,display_name) VALUES(5,'Secret');
 INSERT INTO recipients VALUES(5,'old@example.org',1,'device@example.org');
 INSERT INTO policies VALUES(5,'{}',1);
 INSERT INTO reading_languages VALUES(5,'fr');
 INSERT INTO reader_shelf VALUES(5,'dune','read',1);
 INSERT INTO favorites VALUES(5,'dune');
 INSERT INTO availability_watches(user_id,book_id,format,created) VALUES(5,'dune','book',1);
 INSERT INTO discovery_layouts VALUES(5,'{}');
 INSERT INTO removed_request_times VALUES(5,1);
 INSERT INTO oidc_identities VALUES('issuer','sub',5,0);
 INSERT INTO library VALUES('personal:5','dune','audio'),('local','dune','book');
 INSERT INTO requests(id,user_id,book_id,format,status,note,filename) VALUES
 (11,5,'dune','book','done','Private','dune.epub'),(12,5,'dune','audio','running','Private',NULL);
 INSERT INTO request_mail VALUES(11,1,'hashed-recipient');
 INSERT INTO imports(request_id,target,destination,status,updated) VALUES(11,'email','old','queued',1);
 INSERT INTO outbox(payload) VALUES('{"id":11,"user":"Lecteur"}');
 INSERT INTO book_issues(id,user_id,book_id,format,origin,category,status,created,updated)
 VALUES(1,5,'dune','book','local','edition','open',1,1);
 INSERT INTO issue_events VALUES(1,1,5,1,'open','Private')`); e != nil {
		t.Fatal(e)
	}
	removalCall(t, a, secret, data, 409)
	assertAccountSQL(t, a, "EXISTS(SELECT 1 FROM profiles WHERE user_id=5)")
	if e := a.exec(t.Context(), "UPDATE requests SET status='pending' WHERE id=12"); e != nil {
		t.Fatal(e)
	}
	a.tickets["a"] = ticket{user: 5}
	a.tickets["b"] = ticket{user: 4}
	removalCall(t, a, secret, data, 200)
	removalCall(t, a, secret, data, 401)
	for _, table := range []string{"profiles", "sessions", "favorites", "recipients", "policies", "oidc_identities", "reading_languages", "removed_request_times", "reader_shelf", "availability_watches"} {
		assertAccountSQL(t, a, "NOT EXISTS(SELECT 1 FROM "+table+" WHERE user_id=5)")
	}
	for _, q := range []string{
		"NOT EXISTS(SELECT 1 FROM users WHERE id=5 OR name='Lecteur')",
		"NOT EXISTS(SELECT 1 FROM discovery_layouts WHERE owner=5)",
		"NOT EXISTS(SELECT 1 FROM library WHERE origin='personal:5')",
		"EXISTS(SELECT 1 FROM library WHERE origin='local' AND book_id='dune')",
		"EXISTS(SELECT 1 FROM requests WHERE id=11 AND user_id=-1 AND status='done' AND filename='dune.epub' AND note='')",
		"EXISTS(SELECT 1 FROM requests WHERE id=12 AND user_id=-1 AND status='cancelled')",
		"EXISTS(SELECT 1 FROM book_issues WHERE id=1 AND user_id=-1 AND status='open')",
		"EXISTS(SELECT 1 FROM issue_events WHERE id=1 AND user_id=-1 AND message='')",
		"NOT EXISTS(SELECT 1 FROM imports WHERE request_id=11)",
		"NOT EXISTS(SELECT 1 FROM request_mail WHERE request_id=11)",
		"NOT EXISTS(SELECT 1 FROM outbox WHERE json_extract(payload,'$.id')=11)",
	} {
		assertAccountSQL(t, a, q)
	}
	if postgresTesting() {
		assertAccountSQL(t, a, "NOT EXISTS(SELECT 1 FROM pg_constraint WHERE connamespace=current_schema()::regnamespace AND contype='f' AND NOT convalidated)")
	} else {
		assertAccountSQL(t, a, "NOT EXISTS(SELECT 1 FROM pragma_foreign_key_check)")
	}
	if len(a.tickets) != 1 || a.tickets["b"].user != 4 {
		t.Fatal("stale tickets")
	}
	for _, who := range []string{"Admin", "Alice"} {
		if strings.Contains(encoded(call(t, a, who, "state", nil, 200)["users"]), "Compte supprimé") {
			t.Fatal("history username in directory")
		}
	}
	call(t, a, "Admin", "users", M{"name": "Lecteur", "password": removalPassword}, 200)
	assertAccountSQL(t, a, "EXISTS(SELECT 1 FROM users WHERE id>5 AND name='Lecteur')")
}
func TestRemoveManagerAccount(t *testing.T) {
	a := communityApp(t)
	srv := mockReadingServer(t, "a")
	id := registerMock(t, a, "Alice", srv.URL, "a", 2, true)
	if e := a.exec(t.Context(), "INSERT INTO library_accounts VALUES(4,?,'url','u','Lou')", id); e != nil {
		t.Fatal(e)
	}
	if e := a.put(t.Context(), "send"+id, M{"enabled": true}); e != nil {
		t.Fatal(e)
	}
	removalCall(t, a, removalSession(t, a, 2), M{"confirm": true, "current": removalPassword}, 200)
	assertAccountSQL(t, a, "EXISTS(SELECT 1 FROM community_servers WHERE id=? AND retired=1 AND receive=0)", id)
	assertAccountSQL(t, a, "NOT EXISTS(SELECT 1 FROM library WHERE origin=?)", id)
	assertAccountSQL(t, a, "EXISTS(SELECT 1 FROM library_accounts JOIN users ON users.id=user_id WHERE user_id=4 AND provider=? AND enabled=0)", id)
	assertAccountSQL(t, a, "NOT EXISTS(SELECT 1 FROM users WHERE id=2)")
	if a.on("send" + id) {
		t.Fatal("import still enabled")
	}
}
func TestManagedAccountCannotSelfDelete(t *testing.T) {
	a := communityApp(t)
	data := M{"confirm": true, "current": removalPassword}
	removalCall(t, a, removalSession(t, a, 1), data, 403)
	call(t, a, "Local", "account/delete", data, 403)
	k, l := removalSession(t, a, 4), removalSession(t, a, 5)
	if e := a.exec(t.Context(), `INSERT INTO library_accounts VALUES(4,'grimmory','url','u','Lou');
 INSERT INTO oidc_identities VALUES('issuer','sub',5,1)`); e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{k, l} {
		if !strings.Contains(removalCall(t, a, key, data, 403), "administrateur") {
			t.Fatal("missing account manager explanation")
		}
	}
	assertAccountSQL(t, a, "(SELECT count(*) FROM users)=5")
}
func TestRemoveAdminPreservesAccess(t *testing.T) {
	a := testApp(t)
	data := M{"confirm": true, "current": removalPassword}
	key := removalSession(t, a, 1)
	removalCall(t, a, key, data, 409)
	if e := a.exec(t.Context(), "UPDATE users SET admin=1,enabled=0 WHERE id=2"); e != nil {
		t.Fatal(e)
	}
	removalCall(t, a, key, data, 409)
	if e := a.exec(t.Context(), "UPDATE users SET enabled=1 WHERE id=2"); e != nil {
		t.Fatal(e)
	}
	removalCall(t, a, key, data, 200)
	assertAccountSQL(t, a, "NOT EXISTS(SELECT 1 FROM users WHERE id=1)")
}
