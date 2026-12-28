package core

import (
	"strings"
	"testing"
)

func TestLibraryAdminForms(t *testing.T) {
	a := communityAppAt(t, "")
	open := func(name, op, id string, want int) string {
		t.Helper()
		return str(call(t, a, name, "forms/space/"+op+"/"+id, nil, want), "html")
	}
	open("Local", "new", "all", 403)
	open("Alice", "local", "all", 403)
	owner := open("Admin", "new", "all", 200)
	if strings.Count(owner, `name="provider"`) != len(defs.Libraries) || !strings.Contains(owner, `name="manager"`) || !strings.Contains(owner, `name="receive"`) {
		t.Fatal("owner needs all libraries and delegation controls")
	}
	form := open("Alice", "new", "all", 200)
	if strings.Contains(form, `name="manager"`) || strings.Contains(form, `name="receive"`) || !strings.Contains(form, "Envoyer la proposition") {
		t.Fatal("manager offered owner actions")
	}
	id := str(call(t, a, "Alice", "community/server", M{"provider": "grimmory", "label": "Chez Alice", "url": "https://library.invalid"}, 200), "id")
	open("Bob", "access", id, 403)
	open("Alice", "receive", id, 403)
	for _, who := range []string{"Admin", "Alice"} {
		body := open(who, "access", id, 200)
		if strings.Contains(body, `data-form="cm-access"`) != (who == "Admin") || !strings.Contains(body, `name="confirm" type="checkbox" required`) || !strings.Contains(body, `data-revision="1"`) {
			t.Error("wrong approval or revision", who)
		}
	}
	call(t, a, "Admin", "community/access", M{"id": id, "manager": 2, "receive": true, "revision": 1}, 200)
	open("Admin", "receive", id, 403)
	open("Bob", "receive", id, 403)
	open("Alice", "reception", id, 403)
	body := open("Alice", "receive", id, 200)
	if !strings.Contains(body, `name="path_manga"`) || !strings.Contains(body, `data-revision="2"`) {
		t.Fatal("wrong destination")
	}
	fields := M{"username": "livres", "password": random(), "bd": "ask", "ownOnly": "on", "path_bd": "0"}
	data := M{"id": id, "revision": 2, "fields": fields, "paths": M{"bd": M{"libraryId": "3", "pathId": "4", "label": "<Bande dessinée>"}}}
	call(t, a, "Alice", "community/receive", data, 200)
	stored := a.config("send" + id)
	if !yes(stored["ownOnly"]) || str(stored, "password") != fields["password"] || str(receiveRoute(stored, "bd"), "pathId") != "4" {
		t.Fatal("lost destination")
	}
	open("Alice", "reception", id, 200)
	open("Admin", "reception", id, 403)
	body = open("Alice", "receive", id, 200)
	if !strings.Contains(body, "&lt;Bande dessinée&gt;") || strings.Contains(body, str(fields, "password")) || !strings.Contains(body, `value="saved" selected`) {
		t.Fatal("saved path or credential redaction")
	}
	fields["path_bd"] = "saved"
	fields["password"] = ""
	call(t, a, "Alice", "community/receive", data, 409)
	fields["version"] = stored["version"]
	data["paths"] = nil
	data["revision"] = 1
	call(t, a, "Alice", "community/receive", data, 409)
	data["revision"] = 2
	call(t, a, "Alice", "community/receive", data, 200)
	updated := a.config("send" + id)
	if updated["password"] != stored["password"] || str(receiveRoute(updated, "bd"), "libraryId") != "3" {
		t.Fatal("lost stored credentials or path")
	}
}

func TestReceiveFormProviders(t *testing.T) {
	for _, test := range []struct {
		id                        string
		audio, book, paths, login bool
	}{
		{"kavita", false, true, false, false}, {"komga", false, true, false, false}, {"audiobookshelf", true, false, false, false}, {"jellyfin", true, true, false, false},
		{"calibre", true, true, false, true}, {"bookorbit", true, true, true, false}, {"grimmory", true, true, true, true},
	} {
		s := M{"provider": test.id, "id": test.id + "-123456abcdef", "label": "<Maison>"}
		p := panel{}
		body := str(p.receiveForm(s, M{"username": "<compte>", "password": random()}, "ask"), "html")
		for field, want := range map[string]bool{"audio": test.audio, "book": test.book, "path_bd": test.paths, "username": test.login, "password": !folderReceiver(test.id)} {
			if strings.Contains(body, `name="`+field+`"`) != want {
				t.Errorf("%s unexpected field %s", test.id, field)
			}
		}
		if !strings.Contains(body, "cmImportRule") || strings.Contains(body, "<Maison>") || strings.Contains(body, "<compte>") {
			t.Errorf("%s: wrong rule or escaping", test.id)
		}
	}
}

func TestReceiveSelection(t *testing.T) {
	target := M{"provider": "jellyfin", "revision": 4}
	request := M{"revision": 4, "fields": M{"bd": "ask", "folder_bd": "  BD ", "audio": "auto"}}
	result, err := receiveSelection(target, nil, request)
	if err != nil {
		t.Fatal(err)
	}
	c := obj(result["config"])
	if c["mode"] != "folder" || receiveRoute(c, "bd")["folder"] != "BD" || receiveRoute(c, "audio")["mode"] != "same" {
		t.Fatal("wrong folder choices")
	}
	for _, id := range []string{"bookorbit", "grimmory", "kavita", "komga", "audiobookshelf"} {
		target["provider"] = id
		if _, err := receiveSelection(target, nil, request); err == nil {
			t.Errorf("accepted missing destination or incompatible category %s", id)
		}
	}
}
