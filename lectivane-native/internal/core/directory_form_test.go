package core

import (
	"strings"
	"testing"
)

func TestDirectoryFormsScope(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	a.cfg.Offline = false
	server := mockReadingServer(t, "test")
	id := registerMock(t, a, "Alice", server.URL, "test", 2, true)
	call(t, a, "Local", "forms/directory/list", nil, 403)
	call(t, a, "Admin", "forms/directory/"+id, nil, 403)
	call(t, a, "Bob", "forms/directory/"+id, nil, 403)
	for _, who := range []string{"Alice", "Admin", "Bob"} {
		body := str(call(t, a, who, "forms/directory/list", nil, 200), "html")
		if strings.Contains(body, id) != (who == "Alice") {
			t.Errorf("foreign directory visible or owner missing for %s", who)
		}
	}
	form := str(call(t, a, "Alice", "forms/directory/"+id, nil, 200), "html")
	if !strings.Contains(form, server.URL) || !strings.Contains(form, "Lier mon compte personnel") || strings.Contains(form, "secrettest") {
		t.Fatal("directory advice or credentials")
	}
	params := M{"provider": id, "username": "Manager", "password": random(), "server": server.URL, "render": true}
	list := call(t, a, "Alice", "account-import/preview", params, 200)
	rows := asList(list["rows"])
	if len(rows) != 1 || len(asList(rows[0])) != 3 || text(asList(rows[0])[1]) != "0" || list["entries"] != nil || strings.Contains(encoded(list), str(params, "password")) {
		t.Fatal("unexpected preview or private data")
	}
	body := str(list, "html")
	if !strings.Contains(body, "1 compte à importer") || !strings.Contains(body, "Sélectionner les comptes visibles") || strings.Contains(body, `name="allReaders" checked`) || strings.Contains(body, `name="readerKey"`) || !strings.Contains(body, `name="importProfile" value="library" checked`) || !strings.Contains(body, `type="submit" class="btn primary" disabled`) {
		t.Fatal("selection must be explicit")
	}
	if err := a.exec(t.Context(), "INSERT INTO manager_links(server,manager,base,subject,login) VALUES(?,2,?,'10','Lou')", id, server.URL); err != nil {
		t.Fatal(err)
	}
	list = call(t, a, "Alice", "account-import/preview", params, 200)
	row := asList(asList(list["rows"])[0])
	if row[1] != "" || row[2] != "Compte personnel lié" || strings.Contains(str(list, "html"), "Lier mon compte personnel") || strings.Contains(str(list, "html"), "Importer la sélection") {
		t.Fatal("personal reader must not be selectable")
	}
}

func TestDirectoryFormProviders(t *testing.T) {
	a := directoryTestApp(t)
	for _, provider := range []string{"grimmory", "bookorbit", "komga", "kavita", "calibre", "jellyfin", "audiobookshelf"} {
		cfg := M{"url": "https://books.example.org", "enabled": true, "allowLogin": true, "username": "private-login", "password": random()}
		if err := a.exec(t.Context(), upsertService, provider, encoded(cfg)); err != nil {
			t.Fatal(err)
		}
		form := str(call(t, a, "Admin", "forms/directory/"+provider, nil, 200), "html")
		if !strings.Contains(form, `type="password" value=""`) || !strings.Contains(form, "Aucun compte n’est importé") || strings.Contains(form, "private-login") || strings.Contains(form, "Lier mon compte personnel") {
			t.Errorf("incorrect advice for %s", provider)
		}
		if strings.Contains(form, `type="email"`) != (provider == "komga") {
			t.Errorf("unexpected login field for %s", provider)
		}
		if among(provider, "grimmory", "bookorbit") && !strings.Contains(form, "OPDS") {
			t.Error("missing OPDS help")
		}
	}
	if err := a.exec(t.Context(), upsertService, "bookorbit", encoded(M{"enabled": true, "url": "https://books.example.org"})); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Admin", "forms/directory/bookorbit", nil, 400)
	list := str(call(t, a, "Admin", "forms/directory/list", nil, 200), "html")
	if !strings.Contains(list, `data-action="service" data-id="bookorbit"`) || !strings.Contains(list, `data-action="loadReaders" data-id="grimmory"`) || strings.Contains(list, "smtp") {
		t.Error("wrong application list")
	}
}

func TestDirectoryFormPersonalRows(t *testing.T) {
	p := panel{lang: "fr"}
	rows := []M{{"login": "<Lou>", "key": "0", "status": "namesake"}, {"login": "Alice", "key": "1", "status": "new"}, {"login": "inactive", "status": "inactive"}}
	view := p.directorySelection("komga", M{"onlyImported": true}, "token", rows, 2)
	body := str(view, "html")
	if !strings.Contains(body, "2 comptes à importer") || !strings.Contains(body, "2 entrée(s)") || strings.Contains(body, "sans import.") || strings.Contains(body, "<Lou>") {
		t.Fatal("selection metadata")
	}
	compact := view["rows"].([][3]string)
	if !strings.Contains(compact[0][2], "Homonyme") || compact[2][1] != "" {
		t.Fatal("status mapping")
	}
}
