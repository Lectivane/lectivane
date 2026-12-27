package core

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestDeploymentValidation(t *testing.T) {
	defaults, err := ReadDeployment(func(string) string { return "" })
	if err != nil || defaults.interfaceDefault(nil) != "fr" || defaults.initialSyncMinutes() != 60 ||
		number(defaults.scheduler(nil)["parallel"]) != 2 || number(defaults.mailForm(nil)["maxMB"]) != 20 || str(defaults.mailForm(nil), "linkBase") != "" {
		t.Fatal("defaults changed", err)
	}
	for name, invalid := range map[string][]string{
		"LECTIVANE_DEFAULT_LANGUAGE":   {"de", "unknown"},
		"TZ":                           {"Invalid/Unknown", "../etc/passwd"},
		"LECTIVANE_SYNC_MINUTES":       {"-1", "1", "10081", "abc"},
		"LECTIVANE_PARALLEL_DOWNLOADS": {"0", "9", "2.1"},
		"LECTIVANE_MAIL_MAX_MB":        {"0", "101", "NaN"},
		"LECTIVANE_COVER_CACHE_MAX_MB": {"-1", "0", "8193", "2.1", "1GB"},
		"LECTIVANE_PUBLIC_URL":         {"http://example.org", "https://user:private@example.org", "https://example.org/private"},
		"LECTIVANE_SOURCE_URL":         {"http://example.org", "https://", "https://user:private@example.org", "https://example.org/?token=private", "https://example.org/#private", "javascript:alert(1)"},
	} {
		for _, value := range invalid {
			_, err := ReadDeployment(func(key string) string {
				if key == name {
					return value
				}
				return ""
			})
			if err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "private") {
				t.Errorf("validation %s: %v", name, err)
			}
		}
	}
}

func TestDeploymentPersistence(t *testing.T) {
	db := startDB(t)
	env := map[string]string{"LECTIVANE_DEFAULT_LANGUAGE": "EN", "TZ": "UTC", "LECTIVANE_SYNC_MINUTES": "45", "LECTIVANE_PARALLEL_DOWNLOADS": "3", "LECTIVANE_MAIL_MAX_MB": "35", "LECTIVANE_PUBLIC_URL": "https://reader.example.org/"}
	start := func() *App {
		t.Helper()
		d, err := ReadDeployment(func(k string) string { return env[k] })
		if err != nil {
			t.Fatal(err)
		}
		a, err := Start(t.Context(), db, Config{Defaults: d, Owner: "Admin", Proxy: random(), Offline: true, Downloads: t.TempDir()}, fstest.MapFS{})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	minutes := func(m M, id string) int64 {
		for _, s := range asList(m["services"]) {
			if str(obj(s), "id") == id {
				return number(obj(obj(s)["config"])["syncMinutes"])
			}
		}
		return -1
	}
	a := start()
	func() {
		defer a.Close()
		m := call(t, a, "Admin", "state", nil, 200)
		if m["defaultInterfaceLanguage"] != "en" || m["usesDeploymentLanguage"] != true || m["deploymentLanguage"] != "en" ||
			minutes(m, "grimmory") != 45 || number(obj(m["scheduler"])["parallel"]) != 3 ||
			number(obj(m["mail"])["maxMB"]) != 35 || obj(m["mail"])["linkBase"] != "https://reader.example.org" || yes(obj(m["mail"])["enabled"]) {
			t.Fatal("deployment settings missing")
		}
		if call(t, a, "Alice", "state", nil, 200)["deploymentLanguage"] != nil {
			t.Fatal("owner settings visible")
		}
		call(t, a, "Admin", "services/grimmory", M{"enabled": false}, 200)
		id := str(call(t, a, "Admin", "community/server", M{"provider": "komga", "label": "Albums", "url": "https://comics.example.org"}, 200), "id")
		cm := obj(call(t, a, "Admin", "state", nil, 200)["community"])
		if n := number(obj(obj(asList(cm["servers"])[0])["config"])["syncMinutes"]); n != 45 {
			t.Fatal("new community schedule", n)
		}
		call(t, a, "Admin", "community/connection", M{"id": id, "config": M{"enabled": false, "syncMinutes": 15}}, 200)
		call(t, a, "Admin", "interface/default", M{"language": "it"}, 200)
		call(t, a, "Alice", "profile", M{"theme": "light", "format": "book", "language": "fr", "color": "sunset", "interfaceLanguage": "pt"}, 200)
		call(t, a, "Admin", "scheduler", M{"parallel": 4}, 200)
		call(t, a, "Admin", "smtp", M{"enabled": false, "linkBase": "", "maxMB": 11}, 200)
	}()
	env["LECTIVANE_DEFAULT_LANGUAGE"] = "es"
	env["LECTIVANE_SYNC_MINUTES"] = "0"
	env["LECTIVANE_PARALLEL_DOWNLOADS"] = "1"
	env["LECTIVANE_MAIL_MAX_MB"] = "18"
	env["LECTIVANE_PUBLIC_URL"] = "https://other.example.org"
	a = start()
	defer a.Close()
	m := call(t, a, "Admin", "state", nil, 200)
	if m["defaultInterfaceLanguage"] != "it" || m["usesDeploymentLanguage"] != false || m["deploymentLanguage"] != "es" ||
		minutes(m, "grimmory") != 45 || minutes(m, "kavita") != 0 || number(obj(m["scheduler"])["parallel"]) != 4 ||
		number(obj(m["mail"])["maxMB"]) != 11 || obj(m["mail"])["linkBase"] != "" {
		t.Fatal("saved settings overwritten")
	}
	cm := obj(m["community"])
	if n := number(obj(obj(asList(cm["servers"])[0])["config"])["syncMinutes"]); n != 15 {
		t.Fatal("saved community schedule", n)
	}
	call(t, a, "Admin", "services/kavita", M{"enabled": false}, 200)
	var n int
	if err := db.db.QueryRow("SELECT sync_minutes FROM services WHERE id='kavita'").Scan(&n); err != nil || n != 0 {
		t.Fatal("manual", n, err)
	}
	call(t, a, "Alice", "interface/default", M{"language": "deployment"}, 403)
	call(t, a, "Admin", "interface/default", M{"language": "deployment"}, 200)
	m = call(t, a, "Alice", "state", nil, 200)
	if m["defaultInterfaceLanguage"] != "es" || obj(m["profile"])["interfaceLanguage"] != "pt" {
		t.Fatal("language priority")
	}
}
