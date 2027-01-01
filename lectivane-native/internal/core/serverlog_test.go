package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestStartupMessage(t *testing.T) {
	s := testInstaller(t, t.TempDir(), t.TempDir())
	s.cfg.Setup = random()
	s.cfg.Defaults.databaseURL = "postgresql://" + random() + "@db.invalid/secret"
	addr := &net.TCPAddr{IP: net.IPv6unspecified, Port: 8792}
	plain := s.StartupMessage(addr, false, false)
	for _, fragment := range []string{"Setup required", "Internal port   8792 / TCP", "SETUP_TOKEN", "Thank you", "Your books"} {
		if !strings.Contains(plain, fragment) {
			t.Fatal(fragment)
		}
	}
	for _, fragment := range []string{"[::]", "\x1b", s.cfg.Setup, "/config/setup-code", "db.invalid"} {
		if strings.Contains(plain, fragment) {
			t.Fatal("unexpected data in Docker output")
		}
	}
	s.generated = true
	s.cfg.Defaults.publicURL = "https://books.example.org"
	colored := s.StartupMessage(addr, false, true)
	if !strings.Contains(colored, "\x1b[38;5;209m") || !strings.Contains(colored, "/config/setup-code") || strings.Contains(colored, "SETUP_TOKEN") || !strings.Contains(colored, "https://books.example.org") {
		t.Fatal("setup instructions")
	}
	s.cfg.Defaults = DeploymentDefaults{}
	s.dir = ""
	if err := s.prepare(""); err != nil {
		t.Fatal(err)
	}
	addr.IP = net.IPv4(127, 0, 0, 1)
	if s.StartupMessage(addr, false, false) != "Lectivane test · http://127.0.0.1:8792\n" {
		t.Fatal("script output changed")
	}
	if msg := s.StartupMessage(addr, true, true); !strings.Contains(msg, "Server started") || !strings.Contains(msg, "http://127.0.0.1:8792") || strings.Contains(msg, "setup-code") {
		t.Fatal("local output")
	}
	addr.IP = net.IPv4zero
	if strings.Contains(s.StartupMessage(addr, true, false), "0.0.0.0") {
		t.Fatal("wildcard link")
	}
}

func TestServerLogPrivacy(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	var console bytes.Buffer
	logger, closeLog, err := OpenServerLog(&console, "debug", dir)
	if err != nil {
		t.Fatal(err)
	}
	old := slog.Default()
	slog.SetDefault(logger)
	defer slog.SetDefault(old)
	defer closeLog()
	secret := random()
	request := func(path string, status int) {
		req := httptest.NewRequest("POST", "http://localhost"+path+"?token="+secret, strings.NewReader(secret))
		req.Header.Set("Authorization", "Bearer "+secret)
		req.Header.Set("X-Request-ID", secret)
		w := httptest.NewRecorder()
		logHTTP(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if status == 500 {
				panic(secret)
			}
			w.WriteHeader(status)
		})).ServeHTTP(w, req)
		if w.Code != status {
			t.Errorf("status %d", w.Code)
		}
	}
	request("/health", 200)
	if console.Len() != 0 {
		t.Fatal("health noise")
	}
	request("/kobo/"+secret, 200)
	request("/api/installation", 403)
	request("/api/login", 500)
	_, _ = HTTPErrorLog{}.Write([]byte(secret))
	closeLog()
	log, err := os.ReadFile(filepath.Join(dir, logNames[0]))
	if err != nil {
		t.Fatal(err)
	}
	for _, output := range []string{string(log), console.String()} {
		if strings.Contains(output, secret) || strings.Contains(output, "\x1b") || !strings.Contains(output, "installation") || !strings.Contains(output, "403") || !strings.Contains(output, "HTTP handler failed") || !strings.Contains(output, "connection failed") {
			t.Fatal("unexpected HTTP diagnostic")
		}
	}
	for line := range bytes.SplitSeq(bytes.TrimSpace(log), []byte("\n")) {
		if !json.Valid(line) {
			t.Fatal("invalid log record")
		}
	}
}

func TestServerLogLevels(t *testing.T) {
	for level, want := range map[string]int{"off": 0, "error": 1, "warn": 2, "": 3, "info": 3, "debug": 4} {
		var dst bytes.Buffer
		dir := ""
		if level == "off" {
			dir = t.TempDir()
		}
		log, done, err := OpenServerLog(&dst, level, dir)
		if err != nil {
			t.Fatal(err)
		}
		log.Debug("detail")
		log.Info("start")
		log.Warn("warning")
		log.Error("failure")
		done()
		if bytes.Count(dst.Bytes(), []byte("\n")) != want {
			t.Fatal(level)
		}
		if dir != "" {
			if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
				t.Fatal("logs created while off")
			}
		}
	}
	if _, _, err := OpenServerLog(&bytes.Buffer{}, "everything", ""); err == nil {
		t.Fatal("unknown level")
	}
	var dst bytes.Buffer
	logger, closeLog, err := OpenServerLog(&dst, "info", filepath.Join(t.TempDir(), "missing"))
	if err != nil {
		t.Fatal(err)
	}
	logger.Info("started")
	closeLog()
	if !strings.Contains(dst.String(), "console only") || !strings.Contains(dst.String(), "started") {
		t.Fatal("no fallback")
	}
}

func TestServerLogRotation(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	var dst bytes.Buffer
	for range 2 {
		f, err := openLogFiles(dir, &dst, 80)
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for i := range 40 {
			wg.Go(func() {
				if _, err := fmt.Fprintf(f, "%07d\n", i); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		f.close()
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 3 || dst.Len() != 0 {
			t.Fatal("rotation failed")
		}
		for _, e := range entries {
			info, err := e.Info()
			if err != nil || info.Size() != 80 {
				t.Fatal("limit not enforced")
			}
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "reserved"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, logNames[2]), filepath.Join(dir, "reserved", logNames[2])); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, logNames[2]), 0700); err != nil {
		t.Fatal(err)
	}
	f, err := openLogFiles(dir, &dst, 80)
	if err != nil {
		t.Fatal(err)
	}
	defer f.close()
	if _, err = f.Write([]byte("next")); err == nil || !strings.Contains(dst.String(), "console only") {
		t.Fatal("unsafe rollover")
	}
	if info, err := os.Lstat(filepath.Join(dir, logNames[2])); err != nil || !info.IsDir() {
		t.Fatal("unexpected file replaced")
	}
}
