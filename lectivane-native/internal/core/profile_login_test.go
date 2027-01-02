package core

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestProfileLoginOwner(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pw := random()
	file := filepath.Join(t.TempDir(), "pw")
	if err = os.WriteFile(file, []byte(pw), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Owner: "Admin", Offline: true, OwnerPasswordFile: file, Downloads: t.TempDir()}
	a, err := Start(ctx, s, cfg, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if a != nil {
			a.Close()
		}
	}()
	id := a.ownerID.Load()
	creds := M{"name": "Admin", "password": pw}
	_, prior := authTry(t, a, "login", creds, nil, 200)
	_, active := authTry(t, a, "login", creds, nil, 200)
	profile := M{"displayName": "SUPER-ADMIN", "theme": "device", "color": "sunset", "format": "all", "language": "any"}
	authTry(t, a, "profile", profile, active, 200)
	authTry(t, a, "login", creds, nil, 200)
	authTry(t, a, "users", M{"name": "Taken", "password": random()}, active, 200)
	profile["useDisplayForLogin"] = true
	authTry(t, a, "profile", profile, active, 403)
	profile["current"] = pw
	authTry(t, a, "profile", combine(profile, M{"displayName": "taken"}), active, 409)
	authTry(t, a, "profile", combine(profile, M{"address": "incorrect"}), active, 400)
	authTry(t, a, "security/status", M{}, prior, 200)
	authTry(t, a, "profile", profile, active, 200)
	authTry(t, a, "security/status", M{}, active, 200)
	authTry(t, a, "security/status", M{}, prior, 401)
	authTry(t, a, "login", creds, nil, 401)
	a.Close()
	cfg.OwnerPasswordFile = "missing"
	next, err := Start(ctx, s, cfg, fstest.MapFS{})
	if err != nil {
		a = nil
		t.Fatal(err)
	}
	a = next
	if a.ownerID.Load() != id {
		t.Fatal("owner changed on restart")
	}
	authTry(t, a, "login", M{"name": "SUPER-ADMIN", "password": pw}, nil, 200)
}

func TestProfileLoginManaged(t *testing.T) {
	a := &App{}
	for _, u := range []user{{Library: "kavita"}, {Proxy: true}, {OIDC: 1}} {
		if a.canRename(u) {
			t.Fatal("managed account can rename")
		}
		if err := a.saveProfile(t.Context(), u, "", input{UseDisplayForLogin: true}, "profile"); err == nil {
			t.Fatal("renamed")
		}
	}
}
