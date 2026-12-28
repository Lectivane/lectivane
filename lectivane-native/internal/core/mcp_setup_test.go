package core

import (
	"strings"
	"testing"
)

func TestMCPSetupAccessAndSecret(t *testing.T) {
	a := communityApp(t)
	const endpoint = "mcp/setup"
	call(t, a, "", endpoint, nil, 401)
	for _, name := range []string{"Alice", "Lecteur"} {
		call(t, a, name, endpoint, nil, 403)
		call(t, a, name, "mcp/access", M{"mode": "propose", "setup": true}, 403)
	}
	start := call(t, a, "Admin", endpoint, nil, 200)
	if yes(start["enabled"]) || !strings.Contains(str(start, "panel"), "Activer et créer une clé") {
		t.Fatal("missing activation step")
	}
	saved := call(t, a, "Admin", "mcp/access", M{"mode": "propose", "setup": true}, 200)
	key, panel := str(saved, "key"), str(saved, "panel")
	if !strings.HasPrefix(key, "lv_mcp_") || strings.Contains(panel, key) ||
		!strings.Contains(panel, `type="password" readonly autocomplete="off"`) || !strings.Contains(panel, `type="checkbox" required`) {
		t.Fatal("key must be delivered separately, once, and rotation must require confirmation")
	}
	opened := call(t, a, "Admin", endpoint, nil, 200)
	html := str(opened, "panel")
	if !yes(opened["enabled"]) || opened["key"] != nil || strings.Contains(html, "data-mcp-key") || strings.Contains(html, key) || !strings.Contains(html, "propose_metadata_batch") {
		t.Fatal("unexpected state on reopening")
	}
	call(t, a, "Admin", "mcp/access", M{"mode": "off"}, 200)
	if yes(call(t, a, "Admin", endpoint, nil, 200)["enabled"]) {
		t.Fatal("revoked access")
	}
}

func TestMCPSetupPermissionsAndLanguages(t *testing.T) {
	for _, lang := range []string{"fr", "en", "es", "it", "pt"} {
		for mask := range 8 {
			v := mcpSetupView{Lang: lang, Enabled: true, Offline: mask&1 != 0, Online: mask&2 != 0, Proposals: mask&4 != 0}
			result, err := v.render()
			if err != nil {
				t.Fatal(err)
			}
			html := str(result, "panel")
			for term, want := range map[string]bool{
				interfaceText(lang, "Tester la connexion"): true,
				`data-form="mcp-lookup"`:                   !v.Offline,
				`name="online"`:                            !v.Offline,
				"book_details":                             true, "lookup_metadata": v.Online && !v.Offline,
				"propose_metadata_batch": v.Proposals, "illustrationRef": v.Proposals,
				"data-mcp-key": false,
			} {
				if strings.Contains(html, term) != want {
					t.Errorf("%s %d: unexpected %q", lang, mask, term)
				}
			}
			_, prompts, found := strings.Cut(html, `data-guide-pane="2"`)
			if !found || !strings.Contains(prompts, "search_library") {
				t.Fatal("missing prompts")
			}
			for _, term := range []string{"http:", "https:", "Bearer", "TOKEN", "lv_mcp_"} {
				if strings.Contains(prompts, term) {
					t.Fatal("configuration in prompt", lang, term)
				}
			}
		}
	}
}
