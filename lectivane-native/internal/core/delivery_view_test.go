package core

import (
	"os"
	"strings"
	"testing"
)

// The browser tests consume these same examples, including the distinction
// between an accepted shipment, a confirmed import and a routing problem.
func TestDeliveryBrowserFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/deliveries.json")
	if err != nil {
		t.Fatal(err)
	}
	sample := decode(string(raw))
	labels, diagnostics := obj(sample["deliveryLabels"]), obj(sample["diagnostics"])
	if len(labels) == 0 || len(diagnostics) != 2 {
		t.Fatal("incomplete browser fixture")
	}
	var items []M
	for key := range labels {
		target, status, _ := strings.Cut(key, ":")
		items = append(items, M{"target": target, "status": status})
	}
	errors := M{}
	for code, example := range diagnostics {
		item := M{"target": "grimmory", "status": "failed", "error": obj(example)["error"]}
		items = append(items, item)
		errors[code] = item
	}
	row := M{"imports": items, "status": "done", "filename": "book.epub", "format": "book"}
	requestControls{viewer: user{ID: 1, Admin: 1}}.apply(row, M{"book": "auto"}, items, true, true)
	got := deliveryLabels([]M{row}, "fr")
	if encoded(got) != encoded(labels) || encoded(errors) != encoded(diagnostics) {
		t.Fatalf("delivery contract changed: %s %s", encoded(got), encoded(errors))
	}
}

func TestDeliveryCaption(t *testing.T) {
	for _, tc := range []struct{ target, status, tone, label string }{
		{"email", "mailed", "done", "Mail envoyé"},
		{"email", "linked", "done", "Lien envoyé par mail"},
		{"email", "queued", "queued", "Mail en attente"},
		{"email", "failed", "failed", "Échec de l’envoi du mail"},
		{"email", "oversize", "oversize", "Pièce jointe trop grande · Mail non envoyé"},
		{"email", "running", "running", "Envoi du mail en cours"},
		{"kavita", "offered", "offered", "En attente d’accord · Kavita"},
		{"grimmory", "declined", "declined", "Import non retenu · Grimmory"},
		{"grimmory", "failed", "failed", "Échec de l’import · Grimmory"},
		{"grimmory", "accepted", "waiting", "Envoyé à Grimmory"},
		{"grimmory", "confirmed", "done", "Importé dans Grimmory"},
		{"komga", "present", "done", "Déjà présent dans Komga"},
		{"komga", "delivered", "waiting", "Déposé pour Komga"},
		{"kavita", "deferred", "waiting", "Import après synchronisation · Kavita"},
		{"kavita", "running", "running", "Import en cours · Kavita"},
		{"kavita", "queued", "queued", "Import en attente · Kavita"},
		{"kavita-private", "offered", "offered", "En attente d’accord · la bibliothèque"},
	} {
		c := deliveryCaption(tc.target, tc.status, "fr")
		if c["tone"] != tc.tone || c["label"] != tc.label || (c["check"] != nil) != among(tc.status, "accepted", "delivered") {
			t.Errorf("%s %s: %v", tc.target, tc.status, c)
		}
		for _, lang := range []string{"en", "es", "it", "pt"} {
			local := deliveryCaption(tc.target, tc.status, lang)
			for _, k := range []string{"label", "hint", "check"} {
				if c[k] != nil && (str(local, k) == "" || c[k] == local[k]) {
					t.Errorf("missing %s %s: %s %s", lang, k, tc.target, tc.status)
				}
			}
		}
	}
}

func TestDeliveryRecoveryControls(t *testing.T) {
	owner := user{ID: 1, Admin: 1}
	for _, tc := range []struct{ target, status, filename, message, want string }{
		{"grimmory", "failed", "file.epub", "HTTP 413", "destination"},
		{"grimmory", "failed", "file.epub", "HTTP 404", "destination"},
		{"grimmory", "failed", "file.epub", "HTTP 500", "deferImport"},
		{"grimmory", "failed", "", "HTTP 500", ""},
		{"kavita", "deferred", "file.epub", "", "cancelDeferred"},
		{"kavita-private", "deferred", "file.epub", "", ""},
		{"grimmory", "accepted", "file.epub", "", "scanGrimmory"},
		{"grimmory", "confirmed", "file.epub", "", ""},
		{"email", "failed", "file.epub", "", ""},
	} {
		for _, viewer := range []user{owner, {ID: 2}, {ID: 3, Role: "manager"}} {
			item := M{"status": tc.status, "target": tc.target, "error": tc.message}
			row := M{"filename": tc.filename, "user_id": 2, "status": "done", "format": "book"}
			requestControls{viewer: viewer}.apply(row, M{"book": "auto"}, []M{item}, true, true)
			if action := str(item, "action"); viewer.ID == 1 && action != tc.want || viewer.ID != 1 && action != "" {
				t.Errorf("viewer %d delivery %+v unexpected action %q", viewer.ID, tc, action)
			}
		}
	}
}

func TestDeliveryStateAndActivity(t *testing.T) {
	a := testApp(t)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	if err := a.exec(t.Context(), "INSERT INTO imports(request_id,target,destination,status,error,updated) SELECT id,'grimmory','test','failed','HTTP 413',updated FROM requests WHERE book_id='dune'"); err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{"Admin", "Alice"} {
		for _, endpoint := range []string{"state", "activity", "activity?lang=en"} {
			view := call(t, a, who, endpoint, nil, 200)
			item := obj(asList(obj(asList(view["requests"])[0])["imports"])[0])
			labels := obj(view["deliveryLabels"])
			english := strings.HasSuffix(endpoint, "=en")
			caption := str(obj(labels["grimmory:failed"]), "label")
			if len(labels) != 1 || caption == "" || (caption == "Échec de l’import · Grimmory") == english ||
				(item["action"] == "destination") != (who == "Admin") || !strings.Contains(str(item, "advice"), "413") || item["error"] != "HTTP 413" {
				t.Fatalf("delivery for %s on %s: %v %v", who, endpoint, labels, item)
			}
		}
	}
}
