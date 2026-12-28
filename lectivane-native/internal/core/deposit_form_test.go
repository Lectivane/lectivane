package core

import (
	"strings"
	"testing"
)

func TestDepositFormPerAccount(t *testing.T) {
	a := communityApp(t)
	const path = "forms/deposits"
	call(t, a, "", path, nil, 401)
	call(t, a, "Alice", path, nil, 403)
	call(t, a, "Admin", "deposits/grant", M{"user": 4, "extensions": []string{"cbz", "epub", "pdf"}}, 200)
	call(t, a, "Admin", "policies/4", M{"book": "request", "manga": "deny", "bd": "deny", "audio": "deny"}, 200)
	uploadFixture(t, a, "Local", "Mon roman.epub", fixtureArchive(t, true), 200)
	response := call(t, a, "Local", path, nil, 200)
	h := str(response, "html")
	if !strings.Contains(h, `accept=".epub,.pdf"`) || strings.Contains(h, ".cbz") || strings.Contains(h, "Mon roman") || len(asList(response["drafts"])) != 1 || number(response["maxBytes"]) != maxBytes() {
		t.Fatal(h)
	}
	if strings.Contains(h, "Les sources actives") || !strings.Contains(h, "Mode hors ligne") {
		t.Fatal("offline notice")
	}
	if len(asList(call(t, a, "Admin", path, nil, 200)["drafts"])) != 0 {
		t.Fatal("cross-account draft")
	}
	call(t, a, "Admin", "deposits/grant", M{"user": 4, "extensions": []string{}}, 200)
	call(t, a, "Local", path, nil, 403)
}

func TestDepositFormUsesServerLimits(t *testing.T) {
	p := panel{lang: "fr"}
	p.depositWorkspace(map[string][]string{"pdf": {"book"}, "invalid": {"book"}}, false)
	p.depositEditor()
	h := p.String()
	if strings.Contains(h, "invalid") || !strings.Contains(h, "Les sources actives") || strings.Contains(h, "Mode hors ligne") {
		t.Fatal(h)
	}
	for key, limit := range depositLimits {
		name := `name="` + key + `"`
		_, after, found := strings.Cut(h, name)
		elem, _, _ := strings.Cut(after, ">")
		if !found || !strings.Contains(elem, `maxlength="`+text(limit)+`"`) || strings.Count(h, name) != 1 {
			t.Errorf("%s %q", key, elem)
		}
	}
}
