package core

import (
	"strings"
	"testing"
)

func TestSelfFormDiscovery(t *testing.T) {
	selectValues := func(s, key string) string {
		t.Helper()
		_, part, ok := strings.Cut(s, `name="`+key+`"`)
		if !ok {
			t.Fatal("missing field " + key)
		}
		options, _, _ := strings.Cut(part, "</select>")
		return options
	}
	render := func(rules M) string {
		p := panel{lang: "fr"}
		selected := "pt"
		p.profileLanguages(&selected, "it")
		p.profileDiscovery(profile{Format: "manga"}, rules, "fr")
		return p.String()
	}
	body := render(M{"book": "deny", "audio": "deny", "bd": "request", "manga": "auto"})
	allowed := selectValues(body, "format")
	if !strings.Contains(allowed, `value="manga" selected`) || !strings.Contains(allowed, `value="bd"`) || strings.Contains(allowed, `value="audio"`) || strings.Contains(allowed, `value="book"`) {
		t.Error("wrong allowed categories")
	}
	other := selectValues(render(M{"audio": "request", "book": "deny"}), "format")
	if !strings.Contains(other, `value="all" selected`) || strings.Contains(other, `value="manga"`) || strings.Contains(other, `value="bd"`) {
		t.Error("blocked opening category")
	}
	if !strings.Contains(render(M{"book": "deny", "audio": "deny"}), "désactivées pour tous les formats") {
		t.Error("no read-only notice")
	}
	lang := selectValues(body, "interfaceLanguage")
	if !strings.Contains(lang, `value="pt" selected>Português`) || !strings.Contains(lang, "Suivre la langue du serveur · Italiano") || !strings.Contains(selectValues(body, "language"), `value="fr" selected>Français`) {
		t.Error("reading and interface language must be independent")
	}
}

func TestSelfFormAccess(t *testing.T) {
	a := communityAppAt(t, "")
	call(t, a, "", "forms/self/profile", nil, 401)
	call(t, a, "Admin", "forms/self/delete", nil, 403)
	call(t, a, "Local", "forms/self/link", nil, 403)
	call(t, a, "Local", "forms/self/unlink", nil, 403)
	for who, id := range map[string]int{"Alice": 2, "Local": 5} {
		body := str(callWithAuth(t, a, who, removalSession(t, a, id), "forms/self/delete", nil, 200), "html")
		for _, key := range []string{`data-form="deleteAccount"`, `name="current"`, `maxlength="256" required`, `name="confirm" required`, "Annuler"} {
			if !strings.Contains(body, key) {
				t.Errorf("missing confirmation: %s", key)
			}
		}
		if strings.Contains(body, "connexions seront retirées") != (who == "Alice") {
			t.Error("incorrect impact of removing a manager")
		}
	}
	// Proxy and remote accounts can still edit preferences.
	for _, op := range []string{"rename", "delete", "link", "password"} {
		for _, u := range []user{{ID: 2, Library: "kavita"}, {ID: 2, Proxy: true}, {ID: 2, OIDC: 1, Managed: new(1)}} {
			if _, err := a.selfForm(t.Context(), u, op); err == nil {
				t.Errorf("%s should be hidden", op)
			}
		}
	}
	if err := a.exec(t.Context(), `INSERT INTO recipients(user_id,address,device,automatic) VALUES(2,'alice@example.org','',1)`); err != nil {
		t.Fatal(err)
	}
	alice := str(call(t, a, "Alice", "forms/self/profile", nil, 200), "html")
	local := str(call(t, a, "Local", "forms/self/profile", nil, 200), "html")
	if strings.Contains(local, "alice@example.org") || !strings.Contains(alice, "alice@example.org") || !strings.Contains(alice, `name="automatic" checked`) || !strings.Contains(local, `name="automatic" disabled`) {
		t.Error("incorrect mail scope")
	}
}

func TestSelfFormPortraits(t *testing.T) {
	if len(visiblePortraits) != 9 && len(visiblePortraits) != 18 {
		t.Fatal("sheet must be complete")
	}
	for i, art := range visiblePortraits {
		key := art.value
		if _, _, err := prepareAvatar(&key, ""); err != nil {
			t.Fatal("picker offers unknown portrait", i)
		}
		p := panel{}
		p.profileFields("nom <test>", profile{Display: "<profil>", Avatar: key, Rename: true})
		s := p.String()
		if strings.Contains(s, "<test>") || strings.Contains(s, "<profil>") || !strings.Contains(s, `name="useDisplayForLogin"`) || !strings.Contains(s, `data-mode="classic"><legend>`) || !strings.Contains(s, `value="`+key+`" aria-label="`+art.label+`" checked`) {
			t.Error("portrait, escaping or actions", key)
		}
		if strings.Count(s, `name="portrait"`) != len(visiblePortraits) || strings.Count(s, `name="color"`) != 5 {
			t.Fatal("wrong number of choices")
		}
	}
	p := panel{}
	key := "photo-" + random()
	p.profileFields("local", profile{Avatar: key})
	body := p.String()
	if !strings.Contains(body, "/api/avatars/"+key) || !strings.Contains(body, `data-mode="initials" hidden disabled`) || strings.Contains(body, `name="current"`) || strings.Contains(body, `aria-describedby="photoHint" required`) {
		t.Fatal("photo must preserve the upload until explicitly changed")
	}
	if validPhotoKey("photo-" + strings.Repeat("x", 64)) {
		t.Error("invalid photo token")
	}
}
