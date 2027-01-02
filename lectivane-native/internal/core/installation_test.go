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
	"testing/fstest"
)

func TestConnectorLogos(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "logos.json")
	if logos, err := readConnectorLogos(dir); err != nil || logos != nil {
		t.Fatal("optional artwork must not be required")
	}
	for _, raw := range [][]byte{[]byte(`{"plex.png":"YWJj"}`), make([]byte, 524289)} {
		if err := os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
		if logos, err := readConnectorLogos(dir); err == nil || logos != nil {
			t.Fatal("unexpected artwork accepted")
		}
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := readConnectorLogos(dir); err == nil {
		t.Fatal("directory accepted as a pack")
	}
	assets := fstest.MapFS{"assets/logos/plex.png.svg": {Data: []byte("<svg/>")}}
	cfg := Config{}
	for _, want := range []struct{ mime, content string }{{"image/svg+xml", "<svg/>"}, {"image/png", "image"}} {
		for _, method := range []string{"GET", "HEAD"} {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(method, "/assets/logos/plex.png?v=2", nil)
			if !cfg.serveConnectorLogo(w, r, assets, "assets/logos/plex.png") || w.Code != 200 || w.Header().Get("Content-Type") != want.mime ||
				method == "GET" && w.Body.String() != want.content || method == "HEAD" && w.Body.Len() != 0 {
				t.Fatal(method, w.Code, w.Header())
			}
		}
		cfg.connectorLogos = map[string][]byte{"plex.png": []byte("image")}
	}
	for _, name := range []string{"logos.json", "assets/logos/../plex.png", "assets/logos/config/setup-code", "assets/logos/unknown.jpg"} {
		if cfg.serveConnectorLogo(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil), assets, name) {
			t.Fatal("unexpected asset", name)
		}
	}
}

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
		{"192.168.1.2:8795", "http://192.168.1.2:8795", true},
		{"192.168.1.2:8795", "http://192.168.1.2:8792", false},
		{"192.168.1.2:8795", "http://192.168.1.2:8795/", false},
		{"192.168.1.2:8795", "http://other@192.168.1.2:8795", false},
		{"10.1.2.3", "http://10.1.2.3", true},
		{"[fd00::2]:8792", "http://[fd00::2]:8792", true},
		{"172.31.0.4", "http://172.31.0.4", true},
		{"172.32.0.4", "http://172.32.0.4", false},
		{"nas.local", "http://nas.local", true},
		{"nas.lan.invalid", "http://nas.lan.invalid", false},
		{"reader.example", "https://reader.example", true},
	} {
		r := httptest.NewRequest("POST", "http://"+tt.host+"/api/installation", nil)
		r.RemoteAddr = "192.168.1.30:49155"
		r.Header.Set("Origin", tt.origin)
		if (&Server{}).validInstallOrigin(r) != tt.ok {
			t.Errorf("unexpected origin decision for %s on %s", tt.origin, tt.host)
		}
	}
}

func TestInstallLAN(t *testing.T) {
	s := testInstaller(t, t.TempDir(), t.TempDir())
	s.cfg.Setup = random()
	if err := s.prepare(""); err != nil {
		t.Fatal(err)
	}
	const origin = "http://192.168.1.2:8795"
	const peer = "192.168.1.50:58121"
	request := func(addr string, body databaseChoice, want int) {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", origin+"/api/installation", bytes.NewReader(b))
		r.RemoteAddr = addr
		r.Header.Set("X-Forwarded-For", peer)
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Lectivane", "1")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want || strings.Contains(w.Body.String(), s.cfg.Setup) {
			t.Fatalf("LAN setup returned %d, want %d", w.Code, want)
		}
	}
	for _, tt := range []struct {
		addr          string
		secure, allow bool
	}{{"203.0.113.7:51111", false, false}, {peer, true, false}, {peer, false, true}} {
		s.cfg.Secure = tt.secure
		r := httptest.NewRequest("GET", origin+"/", nil)
		r.RemoteAddr = tt.addr
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		page := w.Body.String()
		if (strings.Contains(page, `data-local-http="true"`) != tt.allow) || strings.Contains(page, "setup-code") || !strings.Contains(page, "SETUP_TOKEN") || strings.Contains(page, s.cfg.Setup) {
			t.Fatal("incorrect LAN or explicit setup code guidance")
		}
		if !tt.allow {
			request(tt.addr, databaseChoice{Engine: "sqlite", Token: s.cfg.Setup}, 403)
		}
	}
	request(peer, databaseChoice{Engine: "postgresql", Host: "/tmp", Token: s.cfg.Setup}, 400)
	request(peer, databaseChoice{Engine: "sqlite", Token: s.cfg.Setup}, 200)
	if app := s.active.Load(); app == nil || app.cfg.Setup != s.cfg.Setup {
		t.Fatal("owner creation must still require the same code")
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
		if w.Code != 200 || !strings.Contains(page, `lang="`+lang+`"`) || !strings.Contains(page, "<code>docker exec lectivane cat /config/setup-code</code>") || !strings.Contains(page, "</html>") || strings.Contains(page, s.cfg.Setup) || lang != "fr" && strings.Contains(page, "Choisissez votre base") {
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
