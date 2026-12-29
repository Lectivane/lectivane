package core

import (
	"slices"
	"strings"
	"testing"
)

func TestRequestPolicyView(t *testing.T) {
	for _, test := range []struct {
		name    string
		rules   M
		manual  bool
		want    [][2]string
		formats []string
		review  string
	}{
		{"default", M{}, false, [][2]string{{"books", "Livres"}, {"audio", "Livres audio"}, {"comics", "Mangas et BD"}}, []string{"book", "audio"}, "request"},
		{"manga", M{"book": "deny", "audio": "deny", "manga": "request"}, false, [][2]string{{"comics", "Mangas"}}, []string{"book"}, "request"},
		{"bd", M{"book": "deny", "bd": "auto", "audio": "deny"}, false, [][2]string{{"comics", "BD"}}, []string{"book"}, "request"},
		{"audio", M{"book": "deny"}, false, [][2]string{{"audio", "Livres audio"}}, []string{"audio"}, "deny"},
		{"none", M{"book": "deny", "audio": "deny"}, false, nil, nil, "deny"},
		{"delegated", M{"book": "auto", "bd": "deny", "audio": "deny"}, true, nil, []string{"book"}, "request"},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := encoded(test.rules)
			result := requestPolicyView(test.rules, test.manual, "fr")
			modes := obj(result["rules"])
			if !slices.Equal(result["scopes"].([][2]string), test.want) || !slices.Equal(result["formats"].([]string), test.formats) || modes["review"] != test.review {
				t.Fatalf("choices: %v", result)
			}
			for _, kind := range []string{"book", "audio", "manga", "bd"} {
				want := permission(test.rules, kind)
				if test.manual && want == "auto" {
					want = "request"
				}
				if modes[kind] != want {
					t.Errorf("%s: %v", kind, modes)
				}
			}
			if encoded(test.rules) != before {
				t.Fatal("stored rules changed")
			}
		})
	}
}

func TestRequestPolicyViewState(t *testing.T) {
	a := testApp(t)
	for _, name := range []string{"Alice", "Admin"} {
		legacy := obj(call(t, a, name, "state", nil, 200)["policy"])
		view := obj(call(t, a, name, "state?policy=display&forms=lazy", nil, 200)["policy"])
		if legacy["scopes"] != nil || view["scopes"] == nil || str(view, "summary") == "" || str(view, "version") == "" {
			t.Fatal("unexpected state", name, view)
		}
		if len(obj(view["rules"])) != 5 {
			t.Fatal("unexpected permissions")
		}
	}
	first := requestPolicyView(M{"book": "auto", "torrent": "deny"}, false, "en")
	second := requestPolicyView(M{"book": "auto", "torrent": "request"}, false, "en")
	if first["version"] == second["version"] || strings.Contains(encoded(first), "torrent") || strings.Contains(str(first, "summary"), "Livre") {
		t.Fatal(first)
	}
}
