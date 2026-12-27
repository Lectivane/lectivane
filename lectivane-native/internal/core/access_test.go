package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHomeAccess(t *testing.T) {
	a := testApp(t)
	get := func(method, path string, c *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s => %d, attendu %d", method, path, w.Code, want)
		}
		return w
	}
	get("GET", "/", nil, 200)
	call(t, a, "Alice", "discovery/defaults", M{"requireLogin": true}, 403)
	call(t, a, "Alice", "discovery/preferences", M{"requireLogin": true}, 400)
	call(t, a, "Admin", "discovery/defaults", M{"requireLogin": "true"}, 400)
	call(t, a, "Admin", "discovery/defaults", M{"requireLogin": true, "layout": []M{}}, 400)
	get("GET", "/", nil, 200)
	call(t, a, "Admin", "discovery/defaults", M{"requireLogin": true, "layout": defs.Layout}, 200)
	call(t, a, "Admin", "discovery/defaults", M{"layout": nil}, 200)
	if !yes(call(t, a, "Admin", "state", nil, 200)["requireLogin"]) {
		t.Fatal("accès réinitialisé")
	}
	if call(t, a, "Alice", "state", nil, 200)["requireLogin"] != nil {
		t.Fatal("paramètre d’administration exposé")
	}
	for _, path := range []string{"/", "/index.html", "/?lang=fr"} {
		for _, method := range []string{"GET", "HEAD"} {
			w := get(method, path, nil, 303)
			if w.Header().Get("Location") != "/connexion" || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
				t.Fatal("redirection privée")
			}
		}
	}
	for _, path := range []string{"state?lang=fr", "search?q=Dune", "events", "covers/dune"} {
		if len(call(t, a, "", path, nil, 401)) != 1 {
			t.Fatal("fuite")
		}
	}
	get("GET", "/health", nil, 200)
	public := get("GET", "/licence", nil, 200).Body.String()
	if !strings.Contains(public, "AGPL-3.0-only") || !strings.Contains(public, "https://github.com/Lectivane/lectivane") ||
		!strings.Contains(public, "Cette instance ne précise pas") || strings.Contains(public, "Code source de cette version") {
		t.Fatal("licence publique ou indication de version indisponible")
	}
	if get("HEAD", "/licence", nil, 200).Body.Len() != 0 {
		t.Fatal("HEAD avec contenu")
	}
	if err := a.put(t.Context(), "oidc", M{"enabled": true, "secret": "NE-PAS-TRANSMETTRE", "label": "<Marque>"}); err != nil {
		t.Fatal(err)
	}
	html := get("GET", "/connexion?apercu=1", nil, 200).Body.String()
	for _, s := range []string{"NE-PAS-TRANSMETTRE", "<Marque>", "data-preview", "searchbar", "ZgotmplZ"} {
		if strings.Contains(html, s) {
			t.Fatal("contenu inattendu", s)
		}
	}
	for _, s := range []string{"&lt;Marque&gt;", "/api/login", "signin.js", "/assets/icons.svg#Eye", "pequod", "monte"} {
		if !strings.Contains(html, s) {
			t.Fatal("contenu absent", s)
		}
	}
	for _, art := range illustrations {
		if !strings.Contains(html, `data-file="`+art.File+`"`) {
			t.Fatal("illustration absente", art.File)
		}
	}
	if get("GET", "/?oidc=denied", nil, 303).Header().Get("Location") != "/connexion?oidc=denied" {
		t.Fatal("erreur OIDC perdue")
	}
	raw := random()
	call(t, a, "Admin", "users", M{"name": "Visitor", "password": raw}, 200)
	post := func(op string, b M, c *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/"+op, strings.NewReader(encoded(b)))
		r.Header.Set("X-Lectivane", "1")
		r.Header.Set("Content-Type", "application/json")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(op, w.Code)
		}
		return w
	}
	for _, sessionOnly := range []bool{false, true} {
		w := post("login", M{"name": "Visitor", "password": raw, "sessionOnly": sessionOnly}, nil)
		c := w.Result().Cookies()[0]
		if !c.HttpOnly || (c.MaxAge == 0) != sessionOnly {
			t.Fatal("durée de session")
		}
		get("GET", "/", c, 200)
		get("GET", "/api/state", c, 200)
		get("GET", "/connexion?apercu=1", c, 303)
		post("logout", M{}, c)
		get("GET", "/", c, 303)
	}
	call(t, a, "Admin", "discovery/defaults", M{"requireLogin": false}, 200)
	get("GET", "/", nil, 200)
	call(t, a, "", "state", nil, 200)
	if e := a.exec(t.Context(), "DELETE FROM site_access"); e != nil {
		t.Fatal(e)
	}
	get("GET", "/", nil, 500)
	get("GET", "/api/state", nil, 500)
}
