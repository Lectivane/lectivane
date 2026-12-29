package core

import (
	"fmt"
	"strings"
	"testing"
)

func TestActivityPanelSourcesAndReadMarker(t *testing.T) {
	u := user{ID: 2}
	issues := []M{{"id": 8, "format": "book", "updated": 500, "status": "open", "book": M{"title": "Les îles <3"}}, {"id": 9, "purgeAt": 1000, "updated": 999, "book": M{"title": "Archivé"}}}
	receipts := []M{{"target": "kavita", "notify": false, "title": "Privé", "updated": 900}, {"target": "bookorbit", "notify": true, "title": "L’Odyssée", "request": 87, "status": "offered", "updated": 220}}
	confirmations := []M{{"label": "Ajout d’une bibliothèque", "library": "kavita-123", "tab": "all", "title": "Maison <1>", "updated": 778}, {"label": "Accès via Plex", "tab": "identities", "title": "Serveur", "updated": 777}}
	imports := []M{{"updated": 41, "target": "grimmory", "status": "accepted", "warning": "À examiner"}, {"updated": 510, "target": "email", "status": "mailed"}}
	request := M{"id": 1, "book": M{"title": "Un roman", "description": "Confidentiel", "file": "/private/path"}, "format": "book", "status": "done", "updated": 40, "latestImport": 1, "catalogueWarning": true, "imports": imports}
	panel := func(filter string, seen int64) M {
		return activityPanel(u, "fr", filter, 0, seen, []M{request}, issues, receipts, confirmations)
	}
	full := panel("all", 0)
	html := str(full, "html")
	if number(full["latest"]) != 778 || number(full["unread"]) != 5 {
		t.Fatal("incorrect counters")
	}
	if strings.Index(html, "Un roman") > strings.Index(html, "Les îles") || strings.Index(html, `data-action="readAll"`) > strings.Index(html, `class="activityTools"`) {
		t.Fatal("sort or toolbar")
	}
	assertTaskOutput(t, html, "Mail envoyé", "!Archivé", "!Privé", "Les îles &lt;3", `data-action="cm-decide" data-id="bookorbit"`, `data-request="87"`, `data-action="issue"`, `data-action="cm-access" data-id="kavita-123"`, "Maison &lt;1&gt;", `data-action="cm-tab" data-id="identities"`)
	assertTaskOutput(t, encoded(full), "!Confidentiel", "!/private/path")
	assertTaskOutput(t, str(panel("unread", 505), "html"), "Un roman", "!Les îles", "!L’Odyssée")
	assertTaskOutput(t, str(panel("problems", 0), "html"), "Catalogue à vérifier", "!Les îles", "!Maison")
	assertTaskOutput(t, str(panel("pending", 778), "html"), "Maison &lt;1&gt;", "!unseen", "!Un roman", "!Les îles")
	assertTaskOutput(t, str(panel("unread", 778), "html"), "!confirmationRow", "activityEmpty", `data-action="readAll" disabled`)
}

func TestActivityPanelBounds(t *testing.T) {
	var rows []M
	for i := range 31 {
		rows = append(rows, M{"id": i + 1, "updated": 700, "format": "audio", "status": "done", "book": M{"title": fmt.Sprintf("Roman %02d", i+1), "audioEdition": M{"isbn": "9782221127483", "description": "secret"}}})
	}
	first := activityPanel(user{ID: 4}, "fr", "all", 0, 0, rows, nil, nil, nil)
	last := activityPanel(user{ID: 4}, "fr", "all", 999, 0, rows, nil, nil, nil)
	if strings.Count(str(first, "html"), "data-activity-time=") != 12 || len(asList(first["covers"])) != 12 || number(first["unread"]) != 31 || number(last["index"]) != 2 {
		t.Fatal("page not bounded")
	}
	assertTaskOutput(t, str(first, "html"), "Roman 31", "Roman 20", "!Roman 19", `data-action="activityPage"`)
	assertTaskOutput(t, str(last, "html"), "Roman 01", "Roman 07", "!Roman 08")
	assertTaskOutput(t, encoded(last), "9782221127483", "!secret")
}

func TestActivityPageAccessAndRead(t *testing.T) {
	a := testApp(t)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	feed := func(name string) M { return call(t, a, name, "activity?feed=unread", nil, 200) }
	alice := feed("Alice")
	assertTaskOutput(t, str(alice, "html"), "Dune", "unseen", "!Alice")
	assertTaskOutput(t, str(feed("Admin"), "html"), "Dune", "Alice")
	assertTaskOutput(t, str(feed("Bob"), "html"), "!Dune", "!Alice")
	call(t, a, "Alice", "activity/read", M{"seen": alice["latest"]}, 200)
	assertTaskOutput(t, str(feed("Alice"), "html"), "!Dune")
	assertTaskOutput(t, str(feed("Admin"), "html"), "Dune")
	for _, path := range []string{"activity?feed=bad", "activity?feed=all&page=-1", "activity?feed=pending&page=9999999999999"} {
		call(t, a, "Alice", path, nil, 400)
	}
}
