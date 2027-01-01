package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestStartupColors(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("LECTIVANE_COLOR", "auto")
	if !startupColor(true) || startupColor(false) {
		t.Fatal("automatic terminal detection")
	}
	t.Setenv("TERM", "dumb")
	if startupColor(true) {
		t.Fatal("dumb terminal")
	}
	t.Setenv("LECTIVANE_COLOR", "always")
	if !startupColor(false) {
		t.Fatal("explicit Docker color")
	}
	t.Setenv("NO_COLOR", "1")
	if startupColor(true) {
		t.Fatal("NO_COLOR ignored")
	}
	t.Setenv("NO_COLOR", "")
	t.Setenv("LECTIVANE_COLOR", "never")
	if startupColor(true) {
		t.Fatal("color override")
	}
}

func TestHealthChecksExpectedServer(t *testing.T) {
	good := `{"version":"` + version + `","ok":true,"engine":"go"}`
	for _, tt := range []struct {
		body   string
		status int
		ok     bool
	}{
		{good, http.StatusOK, true},
		{good, http.StatusServiceUnavailable, false},
		{good, http.StatusFound, false},
		{"<html></html>", http.StatusOK, false},
		{`{"ok":true,"version":"other","engine":"go"}`, http.StatusOK, false},
		{good + "extra", http.StatusOK, false},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/health" {
				t.Error("unexpected request")
			}
			if tt.status == http.StatusFound {
				w.Header().Set("Location", "/other")
			}
			w.WriteHeader(tt.status)
			_, _ = w.Write([]byte(tt.body))
		}))
		_, port, err := net.SplitHostPort(s.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("PORT", port)
		err = run(t.Context(), []string{"-health"})
		s.Close()
		if (err == nil) != tt.ok {
			t.Fatalf("status %d body %q, err %v", tt.status, tt.body, err)
		}
	}
}

func TestRejectedEnvironmentDoesNotCreateDatabase(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DATA_DIR", dir)
	t.Setenv("HOST", "127.0.0.1")
	t.Setenv("PORT", "0")
	t.Setenv("PROXY_AUTH_SECRET", "short")
	if err := run(t.Context(), nil); err == nil || err.Error() != "le secret du proxy est trop court" {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "lectivane-native.sqlite")); !os.IsNotExist(err) {
		t.Fatalf("unexpected database: %v", err)
	}
}
