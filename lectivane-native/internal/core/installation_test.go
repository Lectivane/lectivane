package core

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testInstaller(t *testing.T, dir, data string) *Server {
	t.Helper()
	s := &Server{ctx: t.Context(), data: data, dir: dir, cfg: Config{Downloads: t.TempDir(), Offline: true, Version: "test"}, ui: os.DirFS("../../public")}
	t.Cleanup(s.Close)
	return s
}

func submitChoice(t *testing.T, s *Server, origin string, in databaseChoice, want int) {
	t.Helper()
	b, _ := json.Marshal(in)
	r := httptest.NewRequest("POST", "http://localhost/api/installation", bytes.NewReader(b))
	r.Header.Set("Origin", origin)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Lectivane", "1")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != want || (in.Token != "" && strings.Contains(w.Body.String(), in.Token)) || (in.Password != "" && strings.Contains(w.Body.String(), in.Password)) {
		t.Fatalf("installation status %d, want %d", w.Code, want)
	}
}

func TestInstallationLocalOrigins(t *testing.T) {
	for _, tt := range []struct {
		host, origin string
		ok           bool
	}{
		{"sqlite.localhost:8802", "http://sqlite.localhost:8802", true},
		{"pg.localhost:8803", "http://sqlite.localhost:8802", false},
		{"pg.localhost:8803", "http://pg.localhost:8802", false},
		{"pg.localhost.example", "http://pg.localhost.example", false},
		{"notlocalhost", "http://notlocalhost", false},
		{"192.168.1.3:8792", "http://192.168.1.3:8792", false},
		{"reader.example", "https://reader.example", true},
	} {
		r := httptest.NewRequest("POST", "http://"+tt.host+"/api/installation", nil)
		r.Header.Set("Origin", tt.origin)
		if secureInstallOrigin(r) != tt.ok {
			t.Errorf("unexpected origin decision for %s on %s", tt.origin, tt.host)
		}
	}
}

func TestInstallGuidedSQLite(t *testing.T) {
	dir, data := t.TempDir(), t.TempDir()
	s := testInstaller(t, dir, data)
	if err := s.prepare(""); err != nil {
		t.Fatal(err)
	}
	code, err := privateFile(filepath.Join(dir, codeName))
	if err != nil || len(code) < 20 {
		t.Fatal("setup code not created")
	}
	for _, lang := range []string{"fr", "en", "es", "it", "pt"} {
		s.cfg.Defaults.language = lang
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		page := w.Body.String()
		if w.Code != 200 || !strings.Contains(page, `lang="`+lang+`"`) || !strings.Contains(page, "/config/setup-code") || !strings.Contains(page, "</html>") || strings.Contains(page, s.cfg.Setup) || lang != "fr" && strings.Contains(page, "Choisissez votre base") {
			t.Fatalf("unexpected setup page for %s", lang)
		}
	}
	for path, want := range map[string]int{"/health": 200, "/api/state": 404, "/config/setup-code": 404, "/installation.js": 200, "/assets/mark.svg": 200} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want || path == "/health" && !strings.Contains(w.Body.String(), `"databaseReady":false`) {
			t.Errorf("path %s status %d", path, w.Code)
		}
	}
	in := databaseChoice{Engine: "sqlite", Token: strings.TrimSpace(string(code))}
	submitChoice(t, s, "https://external.invalid", in, 403)
	submitChoice(t, s, "", in, 403)
	submitChoice(t, s, "http://localhost", databaseChoice{Engine: "sqlite", Token: "invalid"}, 403)
	submitChoice(t, s, "http://localhost", in, 429)
	if fs, _ := os.ReadDir(data); len(fs) != 0 {
		t.Fatal("database created before confirmation")
	}
	s.Close()
	s = testInstaller(t, dir, data)
	if err = s.prepare(""); err != nil {
		t.Fatal(err)
	}
	submitChoice(t, s, "http://localhost", databaseChoice{Engine: "postgresql", Token: in.Token, Password: random(), Host: "/tmp"}, 400)
	if fs, _ := os.ReadDir(data); len(fs) != 0 {
		t.Fatal("invalid PG created SQLite")
	}
	submitChoice(t, s, "http://localhost", in, 200)
	if a := s.active.Load(); a == nil || a.cfg.Setup != in.Token {
		t.Fatal("setup lost its protection")
	}
	s.Close()
	s = testInstaller(t, dir, data)
	if err = s.prepare(""); err != nil || s.active.Load() == nil || s.active.Load().cfg.Setup != in.Token {
		t.Fatal("unable to restart", err)
	}
	s.Close()
	for _, other := range []*Server{testInstaller(t, t.TempDir(), data), testInstaller(t, dir, t.TempDir())} {
		if other.prepare("") == nil {
			t.Fatal("accepted missing volume")
		}
	}
	if testInstaller(t, dir, data).prepare("postgresql") == nil {
		t.Fatal("accepted engine change")
	}
}

func TestInstallDirectAndUpgrade(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		data, dir := t.TempDir(), t.TempDir()
		engine := "sqlite"
		if legacy {
			db, e := Open(t.Context(), data)
			if e != nil {
				t.Fatal(e)
			}
			db.Close()
			engine = ""
		}
		s := testInstaller(t, dir, data)
		if e := s.prepare(engine); e != nil || s.active.Load() == nil {
			t.Fatal("sqlite direct", e)
		}
		s.Close()
		if _, e := os.Stat(filepath.Join(dir, codeName)); !os.IsNotExist(e) {
			t.Fatal("unexpected wizard")
		}
	}
	for _, engine := range []string{"postgresql", "other"} {
		s := testInstaller(t, t.TempDir(), t.TempDir())
		if s.prepare(engine) == nil {
			t.Fatal(engine)
		}
	}
	s := testInstaller(t, t.TempDir(), t.TempDir())
	if err := os.WriteFile(filepath.Join(s.data, ".postgresql"), []byte("Lectivane"), 0600); err != nil {
		t.Fatal(err)
	}
	if s.prepare("") == nil {
		t.Fatal("postgres fell back to sqlite")
	}
}

func TestInstallSecretPair(t *testing.T) {
	dir, data := t.TempDir(), t.TempDir()
	in := databaseChoice{Host: "postgres.internal", Port: "5432", User: "reader", Database: "library", Password: random() + " @:#/%"}
	dsn, err := in.connection()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("invalid connection")
	}
	if pw, _ := parsed.User.Password(); pw != in.Password || parsed.Query().Get("sslmode") != "verify-full" {
		t.Fatal("wrong TLS or encoding")
	}
	p := privateSettings{Engine: "postgresql", URL: dsn}
	if err = saveSettings(dir, data, p); err != nil {
		t.Fatal(err)
	}
	if saveSettings(dir, data, p) == nil {
		t.Fatal("overwritten settings")
	}
	b, err := privateFile(filepath.Join(dir, sealedName))
	if err != nil || bytes.Contains(b, []byte(in.Host)) || bytes.Contains(b, []byte(dsn)) {
		t.Fatal("exposed connection")
	}
	other := t.TempDir()
	if err = saveSettings(t.TempDir(), other, p); err != nil {
		t.Fatal(err)
	}
	if _, err = loadSettings(dir, other); err == nil {
		t.Fatal("mismatched volumes")
	}
	b[len(b)-1] ^= 1
	if err = os.WriteFile(filepath.Join(dir, sealedName), b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = loadSettings(dir, data); err == nil {
		t.Fatal("accepted corrupt file")
	}
}
