package core

import (
	"strings"
	"testing"
)

func TestCoverControlWorkflow(t *testing.T) {
	a := communityApp(t)
	const path = "cover-cache"
	settings := M{"action": "preview", "view": "settings"}
	for _, name := range []string{"Alice", "Lecteur"} {
		call(t, a, name, path, settings, 403)
	}
	render := func(b M) string {
		result := call(t, a, "Admin", path, b, 200)
		if len(result) != 1 {
			t.Fatal("unexpected cache data")
		}
		return str(result, "html")
	}
	body := render(settings)
	if !strings.Contains(body, `value="30" min="1" max="365" required`) || strings.Contains(body, `data-action="coverPreview"`) || !strings.Contains(body, `aria-describedby="cacheDuration"`) {
		t.Fatal("incorrect empty panel")
	}
	put := func(key string, n int) {
		t.Helper()
		if err := a.thumbs.put(t.Context(), key, "bnf", make([]byte, n), now()+90*day, 0); err != nil {
			t.Fatal(err)
		}
	}
	put("first", 120000)
	if !strings.Contains(render(settings), `data-action="coverPreview"`) {
		t.Fatal("missing estimate")
	}
	confirm := M{"action": "preview", "view": "confirm"}
	body = render(confirm)
	if !strings.Contains(body, `name="through" value="1"`) || !strings.Contains(body, `data-file-bytes="120000"`) || !strings.Contains(body, "Annuler") || !strings.Contains(body, "bibliothèques connectées") {
		t.Fatal("incorrect preview")
	}
	put("later", 4000)
	clear := M{"action": "clear", "through": 1, "view": "result"}
	call(t, a, "Admin", path, clear, 400)
	clear["confirm"] = true
	call(t, a, "Alice", path, clear, 403)
	call(t, a, "Admin", path, combine(clear, M{"view": "settings"}), 400)
	body = render(clear)
	for _, part := range []string{`scope="col">Avant`, `scope="col">Après`, `data-cover-count="2"`, `data-cover-count="1"`, "Espace libéré sur disque", "Nettoyage terminé"} {
		if !strings.Contains(body, part) {
			t.Fatalf("missing result %s", part)
		}
	}
	if !strings.Contains(render(settings), `data-file-bytes="4000"`) {
		t.Fatal("new cover lost")
	}
}
