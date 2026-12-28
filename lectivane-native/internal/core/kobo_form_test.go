package core

import (
	"strings"
	"testing"
)

func TestKoboFormUnavailable(t *testing.T) {
	a := communityAppAt(t, "")
	call(t, a, "", "forms/kobo", nil, 401)
	for _, who := range []string{"Admin", "Alice", "Local"} {
		body := str(call(t, a, who, "forms/kobo", nil, 200), "html")
		notice := str(call(t, a, who, "kobo", nil, 200), "notice")
		if !strings.Contains(body, "Synchronisation indisponible") || notice == "" || !strings.Contains(body, notice) || strings.Contains(body, "kobo-create") {
			t.Errorf("inconsistent help for %s", who)
		}
		for _, label := range []string{"LECTIVANE_PUBLIC_URL", "HTTPS"} {
			if strings.Contains(body, label) != (who == "Admin") {
				t.Errorf("technical instructions for %s", who)
			}
		}
		if who != "Admin" && !strings.Contains(body, "propriétaire de Lectivane") {
			t.Error("missing owner help")
		}
	}
}

func TestKoboFormPrivateAddress(t *testing.T) {
	a := communityAppAt(t, "https://books.example.org")
	settings := func(name string) string { return str(call(t, a, name, "forms/kobo", nil, 200), "html") }
	body := settings("Local")
	if !strings.Contains(body, "data-progress-kobo checked") || !strings.Contains(body, "kobo-create") || strings.Contains(body, "kobo-revoke") {
		t.Fatal("unpaired controls")
	}
	result := call(t, a, "Local", "kobo/pair", M{"render": true, "confirm": true, "progress": true}, 200)
	body = str(result, "html")
	if result["url"] != nil || !strings.Contains(body, `type="password"`) || strings.Count(body, "https://books.example.org/kobo/") != 1 || !strings.Contains(body, "kobo-copy") {
		t.Fatal("pairing should show a masked address once")
	}
	summary := obj(call(t, a, "Local", "state", nil, 200)["kobo"])
	paired := number(summary["paired"])
	body = settings("Local")
	if paired == 0 || strings.Count(body, `data-paired="`+text(paired)+`"`) != 3 || !strings.Contains(body, `aria-pressed="true"`) || strings.Contains(body, "https://books.example.org/kobo/") {
		t.Fatal("wrong controls or leaked private address")
	}
	if other := settings("Alice"); strings.Contains(other, "kobo-renew") || strings.Contains(other, "kobo-revoke") {
		t.Fatal("shared pairing")
	}
	call(t, a, "Local", "kobo/pair", M{"confirm": true, "paired": paired}, 200)
	call(t, a, "Local", "kobo/revoke", M{"confirm": true, "paired": paired}, 409)
	call(t, a, "Local", "kobo/progress", M{"paired": paired, "enabled": false}, 409)
	if !strings.Contains(settings("Local"), `aria-pressed="true"`) {
		t.Fatal("a stale action modified a new association")
	}
}
func TestKoboFormTranslations(t *testing.T) {
	for lang := range translations {
		p := panel{lang: lang}
		p.koboUnavailable(false)
		p.koboInstructions()
		p.koboProgress(M{"canProgress": true, "linked": true})
		for _, phrase := range []string{"Synchronisation indisponible", "Branchez la liseuse", "progression désactivée"} {
			if strings.Contains(p.String(), phrase) {
				t.Errorf("missing translation %s %s", lang, phrase)
			}
		}
	}
}
