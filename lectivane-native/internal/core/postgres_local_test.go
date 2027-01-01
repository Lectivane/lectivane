package core

import (
	"net/url"
	"os"
	"testing"
)

func TestGuidedPostgresTLS(t *testing.T) {
	for _, tt := range []struct{ host, mode, want string }{
		{"postgresql17", "local", "disable"},
		{"postgresql17", "", "verify-full"},
		{"192.168.1.2", "local", "disable"},
		{"192.168.1.2", "verify-full", "verify-full"},
		{"HOST.DOCKER.INTERNAL", "local", "disable"},
		{"unraid.lan", "local", "disable"},
		{"pg.home.arpa.", "local", "disable"},
		{"pg.local", "local", "disable"},
		{"127.0.0.1", "local", "disable"},
		{"::1", "local", "disable"},
		{"fd00::7", "local", "disable"},
		{"::ffff:172.18.0.3", "local", "disable"},
		{"postgres.lan.example.org", "local", "verify-full"},
		{"192.168.1.2.example.org", "local", "verify-full"},
		{"203.0.113.1", "local", "verify-full"},
		{"2001:db8::1", "local", "verify-full"},
		{"172.32.0.1", "local", "verify-full"},
	} {
		in := databaseChoice{Host: tt.host, Port: "5432", Database: "library", User: "reader", Password: random() + " @:#/?&%", TLS: tt.mode}
		dsn, err := in.connection()
		if err != nil {
			t.Fatalf("rejected %s in %q mode", tt.host, tt.mode)
		}
		dir, data := t.TempDir(), t.TempDir()
		if err = saveSettings(dir, data, privateSettings{Engine: "postgresql", URL: dsn}); err != nil {
			t.Fatal(err)
		}
		saved, err := loadSettings(dir, data)
		if err != nil || saved == nil {
			t.Fatal("unable to read settings")
		}
		var d DeploymentDefaults
		if d.setGuidedPostgres(saved.URL) != nil || !d.guidedPostgres {
			t.Fatal("lost guided connection policy")
		}
		u, err := url.Parse(d.databaseURL)
		if err != nil || u.Hostname() != tt.host || u.Query().Get("sslmode") != tt.want {
			t.Errorf("unexpected connection policy for %s in %q mode", tt.host, tt.mode)
		} else if password, _ := u.User.Password(); password != in.Password {
			t.Fatal("password encoding")
		}
	}
}

func TestLocalPostgresAddresses(t *testing.T) {
	dialer := newLocalPostgresDialer()
	for address, allow := range map[string]bool{
		"127.0.0.1:5432": true, "10.0.0.1:5432": true, "172.17.0.8:5432": true,
		"192.168.1.2:5432": true, "[fc00::5]:5432": true, "[::1]:5432": true,
		"203.0.113.7:5432": false, "[::ffff:203.0.113.7]:5432": false,
		"[2001:db8::8]:5432": false, "0.0.0.0:5432": false, "169.254.1.1:5432": false,
		"postgresql17:5432": false, "invalid": false,
	} {
		if (dialer.Control("tcp", address, nil) == nil) != allow {
			t.Errorf("incorrect socket decision for %s", address)
		}
	}
}

func TestInstallRejectsInvalidTLS(t *testing.T) {
	s := testInstaller(t, t.TempDir(), t.TempDir())
	if err := s.prepare(""); err != nil {
		t.Fatal(err)
	}
	in := databaseChoice{Engine: "postgresql", Token: s.cfg.Setup, Host: "postgresql17", Port: "5432", Database: "library", User: "reader", Password: random()}
	for _, mode := range []string{"disable", "prefer", "require", "local&host=remote", "verify-full&sslmode=disable"} {
		in.TLS = mode
		submitChoice(t, s, "http://localhost", in, 400)
	}
	if fs, err := os.ReadDir(s.data); err != nil || len(fs) != 0 || s.active.Load() != nil {
		t.Fatal("unexpected initialization")
	}
}
