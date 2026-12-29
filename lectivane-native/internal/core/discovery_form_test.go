package core

import (
	"strings"
	"testing"
)

func TestDiscoveryFormRoles(t *testing.T) {
	a := testApp(t)
	const path = "forms/discovery"
	guest := str(call(t, a, "", path, nil, 200), "html")
	for _, token := range []string{"data-recent", "data-origin", "data-source", `name="requireLogin"`, `data-section="recent"`} {
		if strings.Contains(guest, token) {
			t.Fatalf("private settings in guest editor %s", token)
		}
	}
	for _, token := range []string{`name="language"`, `data-section="requested"`, `data-action="moveUp"`, `data-scope="preferences"`, `id="feedStatus"`} {
		if !strings.Contains(guest, token) {
			t.Fatalf("missing guest control %s", token)
		}
	}
	mine := str(call(t, a, "Alice", path, nil, 200), "html")
	for _, token := range []string{"data-recent", "data-source", "data-origin", `value="local"`, `value="selection"`, "Serveur · ", "Lectivane"} {
		if !strings.Contains(mine, token) {
			t.Fatalf("missing personal option %s", token)
		}
	}
	const ownerPath = "forms/home?view=layout"
	call(t, a, "Alice", ownerPath, nil, 403)
	owner := str(call(t, a, "Admin", ownerPath, nil, 200), "html")
	if strings.Contains(owner, "Serveur · ") || !strings.Contains(owner, `data-scope="defaults"`) || !strings.Contains(owner, `name="requireLogin"`) || strings.Count(owner, "<form") != 1 {
		t.Error("wrong default controls")
	}
	call(t, a, "Admin", "discovery/defaults", M{"requireLogin": true}, 200)
	call(t, a, "", path, nil, 401)
	call(t, a, "Alice", path, nil, 200)
}

func TestHomeVersionRoundTrip(t *testing.T) {
	a := testApp(t)
	const path = "state?homeVersion="
	first := call(t, a, "Alice", path, nil, 200)
	version := str(first, "homeVersion")
	if version == "" || len(asList(first["catalogue"])) == 0 || first["highlights"] == nil {
		t.Fatal("missing initial selection")
	}
	if strings.Contains(encoded(obj(first["discovery"])["sources"]), `"choices"`) {
		t.Fatal("editing options on the main screen")
	}
	second := call(t, a, "Alice", path+version, nil, 200)
	if second["homeVersion"] != version || second["discovery"] != nil || second["catalogue"] != nil || second["highlights"] != nil || second["profile"] == nil {
		t.Fatal("unchanged or unrelated fields")
	}
	for _, other := range []string{"Admin", ""} {
		if got := call(t, a, other, path+version, nil, 200); got["homeVersion"] == version || got["discovery"] == nil {
			t.Fatal("cross-account reuse")
		}
	}
	call(t, a, "Alice", "discovery/preferences", M{"language": "it"}, 200)
	changed := call(t, a, "Alice", path+version, nil, 200)
	if changed["homeVersion"] == version || obj(changed["discovery"])["language"] != "it" {
		t.Fatal("stale edition language")
	}
	legacy := call(t, a, "Alice", "state", nil, 200)
	if !strings.Contains(encoded(obj(legacy["discovery"])["sources"]), `"choices"`) {
		t.Fatal("legacy editor missing")
	}
}

func TestDiscoveryOriginInheritance(t *testing.T) {
	defaults := []M{{"id": "recent", "libraries": []string{"kavita"}}}
	check := func(row M, want string, checked bool) {
		t.Helper()
		p := panel{lang: "fr"}
		p.recentOptions(false, defaults, row, []string{"local", "kavita"})
		html := p.String()
		if !strings.Contains(html, `<option value="`+want+`" selected`) || strings.Contains(html, `value="kavita" checked`) != checked {
			t.Fatal(html)
		}
		if strings.Count(html, `value="kavita"`) != 1 || strings.Contains(html, "<img") {
			t.Error("duplicate or unescaped origin")
		}
	}
	check(M{}, "", true)
	check(M{"libraries": []string{}}, "all", false)
	check(M{"libraries": []string{"kavita", "<img>"}}, "selection", true)
}
