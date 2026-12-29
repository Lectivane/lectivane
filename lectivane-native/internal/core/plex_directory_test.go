package core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPlexSelectedReaderAcross20Servers(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	ctx := t.Context()
	exec := func(q string, args ...any) {
		t.Helper()
		if err := a.exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	const alice = 13
	const bob = 6
	server := func(i int) string { return fmt.Sprintf("plex-%012x", i+1) }
	var resources []M
	for i := range 20 {
		m := i + 102
		switch i {
		case alice:
			m = 2
		case bob:
			m = 3
		default:
			exec("INSERT INTO users(id,name,password,admin) VALUES(?,?,?,0)", m, fmt.Sprintf("M%02d", i), "-")
			exec("INSERT INTO community_managers(user_id) VALUES(?)", m)
		}
		machine := fmt.Sprintf("test%02d", i)
		exec("INSERT INTO community_servers(id,provider,label,url,manager,approved) VALUES(?,'plex',?,?,?,1)", server(i), fmt.Sprintf("Salon%02d", i), plexMachine(machine), m)
		resources = append(resources, M{"name": "Salon", "provides": "server", "owned": false, "clientIdentifier": machine})
	}
	a.cfg.Offline = false
	roster := `<MediaContainer><User id="773" username="Camille" email="private@example.invalid" restricted="0">
 <Server machineIdentifier="test13" pending="0" numLibraries="2"/>
 <Server machineIdentifier="test06" pending="0" allLibraries="1"/>
 </User>
 <User id="774" username="Managed" restricted="1"><Server machineIdentifier="test13"/></User>
 <User id="775" username="Pending"><Server machineIdentifier="test13" pending="1"/></User>
 <User id="776" username="Other"><Server machineIdentifier="test11"/></User>
 <User id="777" username="NotShared"><Server machineIdentifier="test13" numLibraries="0"/></User>
 <User id="778" username="Owner"><Server machineIdentifier="test13"/></User>
 <User id="773" username="Duplicate"><Server machineIdentifier="test13"/></User></MediaContainer>`
	directoryCalls := 0
	account := M{"id": 773, "username": "Camille"}
	a.client.Transport = artTransport(func(r *http.Request) (*http.Response, error) {
		var reply any
		switch r.URL.Path {
		case "/api/v2/pins":
			reply = M{"id": 13, "code": "longtestcode"}
		case "/api/v2/pins/13":
			reply = M{"id": 13, "authToken": random()}
		case "/api/v2/user":
			reply = account
		case "/api/users/":
			directoryCalls++
			if r.Header.Get("X-Plex-Token") == "" || r.Header.Get("Accept") != "application/xml" || r.URL.Host != "plex.tv" {
				t.Fatal("unexpected directory request")
			}
			return artReply([]byte(roster)), nil
		case "/api/v2/resources":
			reply = resources
		default:
			t.Fatal("unexpected URL", r.URL.Path)
		}
		return artReply([]byte(encoded(reply))), nil
	})
	flow := func(b M, expect bool) *http.Request {
		t.Helper()
		req := func() *http.Request { return httptest.NewRequest("POST", "/api/plex/finish", nil) }
		w := httptest.NewRecorder()
		start, e := a.plexStart(w, req(), user{}, b)
		if e != nil {
			t.Fatal(e)
		}
		r := req()
		for _, c := range w.Result().Cookies() {
			r.AddCookie(c)
		}
		w = httptest.NewRecorder()
		_, e = a.plexFinish(w, r, user{}, M{"state": obj(start)["state"]})
		if (e == nil) != expect {
			t.Fatal("finish", expect, e)
		}
		if !expect && len(w.Result().Cookies()) != 0 {
			t.Fatal("cookie after denial")
		}
		result := req()
		for _, c := range w.Result().Cookies() {
			result.AddCookie(c)
		}
		return result
	}

	manager := user{ID: 2, Role: "manager"}
	other := user{ID: 3, Role: "manager"}
	owner := user{ID: 1, Admin: 1, Role: "owner"}
	source := server(alice)
	for _, u := range []user{owner, other, {}, {ID: 2, Role: "reader"}} {
		if _, e := a.plexStart(httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil), u, M{"directory": source}); e == nil {
			t.Fatal("directory available outside manager scope")
		}
	}
	signIn := httptest.NewRecorder()
	a.signIn(signIn, httptest.NewRequest("GET", "/connexion", nil))
	if s := signIn.Body.String(); !strings.Contains(s, "Continuer avec Plex") || strings.Contains(s, "Salon") || strings.Contains(s, source) || strings.Contains(s, "plexSource") {
		t.Fatal("public selector leaked server info")
	}
	flow(nil, false)
	account = M{"id": 778, "username": "Owner"}
	preview := func(u user, id string, ok bool) M {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/plex/start", nil)
		v, err := a.plexStart(w, r, u, M{"directory": id})
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range w.Result().Cookies() {
			r.AddCookie(c)
		}
		out, err := a.plexFinish(httptest.NewRecorder(), r, u, M{"state": obj(v)["state"]})
		if (err == nil) != ok {
			t.Fatal(err, ok)
		}
		if ok {
			s := encoded(out)
			if strings.Contains(s, "test13") || strings.Contains(s, "private@") || strings.Contains(s, `"subject"`) || strings.Contains(s, `"authToken"`) {
				t.Fatal("directory leaked remote attributes")
			}
		}
		return obj(out)
	}
	preview(manager, source, false)
	if directoryCalls != 0 {
		t.Fatal("using a member account as the server owner")
	}
	resources[alice]["owned"] = true
	resources[bob]["owned"] = true
	directory := preview(manager, source, true)
	if encoded(directory["rows"]) != `[["Camille","0","Nouveau lecteur"]]` {
		t.Fatal(directory["rows"])
	}
	preview(other, server(bob), true)
	selection := func(u user) M {
		return M{"token": a.directories[u.ID].token, "keys": []string{"0"}}
	}
	a1, b1 := selection(manager), selection(other)
	if _, err := a.importDirectory(ctx, other, a1); err == nil {
		t.Fatal("cross-account preview")
	}
	if _, err := a.plexInvite(ctx, manager, a1); err == nil {
		t.Fatal("unwarranted invitation")
	}
	if result, err := a.importDirectory(ctx, manager, a1); err != nil || number(result["added"]) != 1 {
		t.Fatal("import", err, result)
	}
	if _, err := a.importDirectory(ctx, manager, a1); err == nil {
		t.Fatal("preview was reusable")
	}
	if result, err := a.importDirectory(ctx, other, b1); err != nil || number(result["existing"]) != 1 || number(result["added"]) != 0 {
		t.Fatal("takeover", err, result)
	}
	if s := encoded(preview(other, server(bob), true)["rows"]); s != `[["Camille","","Déjà présent"]]` {
		t.Fatal("unexpected duplicate", s)
	}
	var n int
	if err := a.db.QueryRow("SELECT count(*) FROM library_accounts WHERE subject=? AND server=?", "773", plexIssuer).Scan(&n); err != nil || n != 1 {
		t.Fatal("duplicate profile", n, err)
	}
	account = M{"id": 773, "username": "Camille"}
	check := func() int64 {
		t.Helper()
		u, e := a.identity(flow(nil, true))
		if e != nil || u.Library != server(alice) || u.Admin != 0 {
			t.Fatal("wrong account", u, e)
		}
		return u.ID
	}
	uid := check()
	account["username"] = "CamilleRenamed"
	if check() != uid {
		t.Fatal("wrong account after rename")
	}

	account["id"] = 774
	account["username"] = "Camille"
	flow(nil, false)

	account["id"] = 773
	all := resources
	resources = append(append([]M{}, all[:alice]...), all[alice+1:]...)
	flow(nil, false)

	resources = all
	if err := a.manageReader(ctx, manager, M{"user": uid, "action": "active", "enabled": false}); err != nil {
		t.Fatal(err)
	}
	flow(nil, false)
	if err := a.manageReader(ctx, manager, M{"user": uid, "action": "active", "enabled": true}); err != nil {
		t.Fatal(err)
	}
	if check() != uid {
		t.Fatal("duplicate on reactivation")
	}
	account = M{"id": 778, "username": "Owner"}
	roster = strings.ReplaceAll(roster, "773", "889")
	preview(manager, source, true)
	exec("UPDATE community_servers SET approved=0 WHERE id=?", server(alice))
	if _, err := a.importDirectory(ctx, manager, selection(manager)); err == nil {
		t.Fatal("inactive server admitted new readers")
	}
	account = M{"id": 773, "username": "Camille"}
	flow(nil, false)
}

func TestPlexInvitationFallback(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	a.cfg.Offline = false
	ctx := t.Context()
	manager := user{ID: 2, Role: "manager"}
	id := "plex-0123456789ab"
	machine := plexMachine("home")
	if err := a.exec(ctx, "INSERT INTO community_servers(id,provider,label,url,manager,approved) VALUES(?,'plex','My Plex',?,2,1)", id, machine); err != nil {
		t.Fatal(err)
	}
	a.client.Transport = artTransport(func(*http.Request) (*http.Response, error) { return artReply([]byte("<not-a-list/>")), nil })
	f := plexFlow{directory: id, expires: now() + 300000, servers: map[string]string{"only": machine}}
	invite := func() string {
		t.Helper()
		dir, err := a.previewPlex(ctx, manager, f, headers{}, 778)
		if err != nil || !strings.Contains(str(dir, "html"), "cm-plex-invite") {
			t.Fatal(err)
		}
		token := M{"token": a.directories[2].token}
		out, err := a.plexInvite(ctx, manager, token)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = a.plexInvite(ctx, manager, token); err == nil {
			t.Fatal("replayed preview")
		}
		return digest(strings.TrimPrefix(str(out, "path"), "/connexion#plex-invite="))
	}
	key := invite()
	fresh := invite()
	use := func(hash, machine string, ok bool) {
		t.Helper()
		w := httptest.NewRecorder()
		out, err := a.plexReader(ctx, w, plexFlow{invite: hash, expires: now() + 10000, servers: map[string]string{"only": machine}}, "89", "Camille")
		if (err == nil) != ok || ok != yes(obj(out)["requested"]) || len(w.Result().Cookies()) != 0 {
			t.Fatal("unexpected invitation outcome", err)
		}
	}
	use(key, machine, false)
	use(fresh, plexMachine("other"), false)
	use(fresh, machine, true)
	use(fresh, machine, false)
	use("", machine, false)
	key = invite()
	if err := a.exec(ctx, "UPDATE plex_invitations SET expires=1"); err != nil {
		t.Fatal(err)
	}
	use(key, machine, false)
	key = invite()
	if err := a.exec(ctx, "UPDATE community_servers SET approved=0 WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	use(key, machine, false)
}
