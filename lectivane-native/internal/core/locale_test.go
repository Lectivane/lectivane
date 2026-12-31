package core

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestInterfaceLanguages(t *testing.T) {
	a := communityApp(t)
	// Exercise the real embedded page markup, including the language bootstrapping
	// and the unauthenticated sign-in page.
	handler := a.routes(os.DirFS("../../public"))
	page := func(who, path string, want int) string {
		t.Helper()
		r := httptest.NewRequest("GET", path, nil)
		if who != "" {
			r.Header.Set("X-Lectivane-Proxy", a.cfg.Proxy)
			r.Header.Set("X-Lectivane-User", who)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s => %d", who, path, w.Code)
		}
		return w.Body.String()
	}
	check := func(who, lang string) {
		t.Helper()
		body := page(who, "/", 200)
		opening := interfaceText(lang, "Ouverture de votre bibliothèque…")
		if !strings.Contains(body, `<html lang="`+lang+`"`) || !strings.Contains(body, interfaceText(lang, "Filtres")) || !strings.Contains(body, "</html>") {
			t.Fatalf("%s expected %s, got %s", who, lang, limit(body, 90))
		}
		if !strings.Contains(body, `<p role="status">`+opening+`</p>`) || (lang != "fr" && opening == "Ouverture de votre bibliothèque…") {
			t.Fatalf("opening status for %s in %s", who, lang)
		}
	}
	check("Admin", "fr")
	for _, who := range []string{"Alice", "Lecteur"} {
		call(t, a, who, "interface/default", M{"language": "en"}, 403)
		if call(t, a, who, "state", nil, 200)["canSetInterfaceDefault"] != false {
			t.Fatal(who)
		}
	}
	call(t, a, "", "interface/default", M{"language": "en"}, 401)
	call(t, a, "Admin", "interface/default", M{"language": "de"}, 400)
	call(t, a, "Admin", "interface/default", M{"language": ""}, 400)
	profile := M{"displayName": "Accueil", "format": "book", "theme": "dark", "color": "ocean", "language": "fr", "interfaceLanguage": "pt"}
	call(t, a, "Lecteur", "profile", profile, 200)
	check("Lecteur", "pt")
	if !strings.Contains(page("Lecteur", "/", 200), `data-theme="dark"`) {
		t.Fatal("opening theme missing")
	}
	for lang, welcome := range map[string]string{"fr": "Bienvenue", "en": "Welcome", "it": "Benvenuto", "es": "Te damos la bienvenida", "pt": "Boas-vindas"} {
		call(t, a, "Admin", "interface/default", M{"language": lang}, 200)
		state := call(t, a, "Admin", "state", nil, 200)
		if state["defaultInterfaceLanguage"] != lang || state["canSetInterfaceDefault"] != true {
			t.Fatal(lang)
		}
		check("Admin", lang)
		check("Alice", lang)
		check("Lecteur", "pt")
		login := page("", "/connexion", 200)
		if !strings.Contains(login, `href="/licence?lang=`+lang+`"`) {
			t.Fatal("missing license link", lang)
		}
		license := page("", "/licence?lang="+lang, 200)
		if !strings.Contains(license, `<html lang="`+lang+`">`) || !strings.Contains(license, interfaceText(lang, "Licence et code source")) {
			t.Fatal("license", lang)
		}
		if !strings.Contains(login, welcome) || !strings.Contains(login, `lang="`+lang+`"`) || !strings.Contains(login, "</html>") {
			t.Fatal("login", lang, limit(login, 130))
		}
		if lang != "fr" {
			var labels map[string]string
			if json.Unmarshal([]byte(page("", "/locales/"+lang+".json", 200)), &labels) != nil || labels["Bienvenue"] != welcome || labels["Paramètres"] == "" {
				t.Fatal("missing catalogue", lang)
			}
		}
	}
	page("", "/locales/de.json", 404)
	call(t, a, "Admin", "interface/default", M{"language": "it"}, 200)
	profile["interfaceLanguage"] = "xx"
	call(t, a, "Lecteur", "profile", profile, 400)
	delete(profile, "interfaceLanguage")
	call(t, a, "Lecteur", "profile", profile, 200)
	call(t, a, "Lecteur", "theme", M{"theme": "light"}, 200)
	check("Lecteur", "pt")
	if !strings.Contains(page("Lecteur", "/", 200), `data-theme="light"`) {
		t.Fatal("opening theme unchanged")
	}
	state := call(t, a, "Lecteur", "state", nil, 200)
	if obj(state["profile"])["interfaceLanguage"] != "pt" || obj(state["discovery"])["language"] != "fr" || obj(state["profile"])["displayName"] != "Accueil" {
		t.Fatal("profile settings must remain independent")
	}
	profile["interfaceLanguage"] = ""
	call(t, a, "Lecteur", "profile", profile, 200)
	check("Lecteur", "it")
	call(t, a, "Admin", "interface/default", M{"language": "es"}, 200)
	check("Lecteur", "es")
}

func TestLicenseLinkIsPublicAndIndependentOfAccount(t *testing.T) {
	const source = "https://example.org/lectivane/releases/v1.zip"
	defaults, err := ReadDeployment(func(key string) string {
		if key == "LECTIVANE_SOURCE_URL" {
			return source
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	a := communityApp(t)
	a.cfg.Defaults = defaults
	h := a.routes(os.DirFS("../../public"))
	var public string
	for _, name := range []string{"", "Admin", "Alice", "Bob", "Lecteur"} {
		r := httptest.NewRequest("GET", "/licence?lang=en", nil)
		if name != "" {
			r.Header.Set("X-Lectivane-Proxy", a.cfg.Proxy)
			r.Header.Set("X-Lectivane-User", name)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		page := w.Body.String()
		if w.Code != 200 || !strings.Contains(page, `href="`+source+`"`) || !strings.Contains(page, "Source code for this version") ||
			strings.Contains(page, "does not specify") || (public != "" && public != page) {
			t.Fatal("inconsistent public source offer")
		}
		public = page
	}
}

func TestStandaloneLanguage(t *testing.T) {
	a := testApp(t)
	call(t, a, "Admin", "interface/default", M{"language": "es"}, 200)
	if call(t, a, "", "state", nil, 200)["defaultInterfaceLanguage"] != "es" {
		t.Fatal("guest language")
	}
	if a.cfg.Defaults.interfaceDefault(M{"language": "invalid"}) != "fr" || interfaceText("es", "missing entry") != "missing entry" {
		t.Fatal("fallback")
	}
}
