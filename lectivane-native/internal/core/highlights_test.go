package core

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func samplePanorama(t *testing.T, width int) []byte {
	t.Helper()
	var b bytes.Buffer
	if e := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, width, 500)), nil); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}

func TestCommunityHighlightDefaults(t *testing.T) {
	a := communityApp(t)
	read := func(name string) M {
		t.Helper()
		return obj(call(t, a, name, "state", nil, 200)["highlights"])
	}
	change := M{"highlights": M{"source": "sales", "provider": "applebooks", "count": 3}}
	for _, name := range []string{"Admin", "Alice", "Bob", "Lecteur"} {
		h := read(name)
		if !yes(h["enabled"]) || h["source"] != "local" || h["provider"] != "" || number(h["count"]) != 5 || yes(h["autoArt"]) {
			t.Fatalf("unexpected initial highlights for %s: %v", name, h)
		}
		if name != "Admin" {
			call(t, a, name, "discovery/defaults", change, 403)
			call(t, a, name, "discovery/preferences", change, 403)
		}
	}
	call(t, a, "Admin", "discovery/defaults", change, 200)
	call(t, a, "Lecteur", "discovery/preferences", M{"layout": nil}, 200)
	for _, name := range []string{"Alice", "Bob", "Lecteur"} {
		if h := read(name); h["source"] != "sales" || h["provider"] != "applebooks" || number(h["count"]) != 3 {
			t.Fatalf("missing owner's selection for %s: %v", name, h)
		}
	}
}

func TestClassicHighlightsUpgradePreservesSettings(t *testing.T) {
	s := sqliteFixture(t)
	ctx := t.Context()
	for _, setting := range []struct {
		source, provider string
		enabled          bool
	}{{"auto", "", true}, {"sales", "applebooks", true}, {"auto", "", false}} {
		if err := s.exec(ctx, "UPDATE highlight_feed SET source=?,provider=?,enabled=? WHERE id=1", setting.source, setting.provider, setting.enabled); err != nil {
			t.Fatal(err)
		}
		// Replay the upgrade on an already configured temporary instance.
		if err := s.exec(ctx, "DELETE FROM go_migrations WHERE name='046_classic_highlights.sql'"); err != nil {
			t.Fatal(err)
		}
		if err := s.migrate(ctx); err != nil {
			t.Fatal(err)
		}
		var ok bool
		if err := s.db.QueryRowContext(ctx, "SELECT source=? AND provider=? AND enabled=? FROM highlight_feed WHERE id=1", setting.source, setting.provider, setting.enabled).Scan(&ok); err != nil || !ok {
			t.Fatalf("upgrade changed %+v: %v", setting, err)
		}
	}
}

func TestHighlightGallery(t *testing.T) {
	a := testApp(t)
	p := samplePanorama(t, 1400)
	config := M{"highlights": M{"source": "gallery"}}
	call(t, a, "Alice", "discovery/preferences", config, 403)
	call(t, a, "Admin", "discovery/defaults", M{"highlights": M{"source": "bogus"}}, 400)
	call(t, a, "Admin", "discovery/defaults", M{"highlights": M{"source": "feed"}}, 400)
	call(t, a, "Admin", "discovery/defaults", config, 200)
	post := M{"id": "dune", "picture": p}
	call(t, a, "Alice", "highlights", post, 403)
	call(t, a, "Admin", "highlights", post, 400)
	post["textless"] = true
	call(t, a, "Admin", "highlights", post, 200)
	state := obj(call(t, a, "Alice", "state", nil, 200)["highlights"])
	images := asList(state["items"])
	if len(images) != 1 || state["source"] != "gallery" || obj(images[0])["hash"] != digest(string(p)) {
		t.Fatal(state)
	}
	get := func(status int) {
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("GET", "/api/highlights/"+digest(string(p)), nil))
		if w.Code != status || status == 200 && (!bytes.Equal(w.Body.Bytes(), p) || w.Header().Get("Content-Type") != "image/jpeg") {
			t.Fatal(w.Code)
		}
	}
	get(200)
	call(t, a, "Admin", "highlights", M{"id": "dune", "textless": true, "focusX": 101}, 400)
	call(t, a, "Admin", "highlights", M{"id": "dune", "textless": true, "focusX": 0, "focusY": 76, "brightness": 85}, 200)
	art := obj(asList(a.highlights(t.Context(), user{})["items"])[0])
	if number(art["focusX"]) != 0 || number(art["focusY"]) != 76 || number(art["brightness"]) != 85 {
		t.Fatal(art)
	}
	get(200)
	call(t, a, "Admin", "discovery/defaults", M{"requireLogin": true}, 200)
	get(401)
	call(t, a, "Admin", "discovery/defaults", M{"requireLogin": false}, 200)
	post["picture"] = samplePanorama(t, 320)
	call(t, a, "Admin", "highlights", post, 400)
	get(200)
	call(t, a, "Admin", "highlights", M{"id": "dune", "remove": true}, 200)
	get(404)
}

func TestLocalHighlightFromLibraryEdition(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	if err := a.saveBooks(ctx, []M{
		shape(M{"id": "grimmory:other", "title": "Dune", "author": "Autre auteur"}),
		shape(M{"id": "grimmory:edition", "title": "Dune", "author": "Herbert, Frank", "seriesNumber": "1", "provider": "Grimmory", "description": "Résumé privé"}),
	}); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Admin", "discovery/defaults", M{"highlights": M{"enabled": true, "source": "local", "localIds": []string{"dune"}}}, 200)
	put := func(id string, width int) string {
		p := samplePanorama(t, width)
		call(t, a, "Admin", "highlights", M{"id": id, "picture": p, "textless": true, "focusX": 40}, 200)
		return digest(string(p))
	}
	put("grimmory:other", 1200)
	if len(asList(a.highlights(ctx, user{})["items"])) != 0 {
		t.Fatal("unrelated artwork visible")
	}
	put("grimmory:edition", 1400)
	put("dune", 1600)
	for _, name := range []string{"Alice", ""} {
		h := obj(call(t, a, name, "state", nil, 200)["highlights"])
		if len(asList(h["items"])) != 0 || yes(h["autoArt"]) || encoded(h["localIds"]) != "[\"dune\"]" {
			t.Fatalf("unexpected override for %q: %v", name, h)
		}
	}
	call(t, a, "Admin", "discovery/defaults", M{"highlights": M{"enabled": true, "source": "gallery"}}, 200)
	if len(asList(a.highlights(ctx, user{Admin: 1})["items"])) == 0 {
		t.Fatal("the gallery must be retained for other sources")
	}
}
func TestHighlightFeed(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	p := samplePanorama(t, 1500)
	var failures atomic.Bool
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failures.Load() {
			http.Error(w, "erreur", http.StatusServiceUnavailable)
			return
		}
		switch r.URL.Path {
		case "/feed.json":
			fmt.Fprint(w, `{"items":[
    {"title":"Livre","author":"Écrivain","language":"fr","textless":true,"background":"fond.jpg","release":{"url":"secret"}},
    {"title":"Couverture","author":"A","cover":"img.jpg","textless":true,"background":"img.jpg"},
    {"title":"Texte","author":"A","background":"texte.jpg"},
    {"title":"Externe","author":"A","textless":true,"background":"https://example.org/fond.jpg"}
   ]}`)
		case "/fond.jpg":
			requests.Add(1)
			w.Write(p)
		default:
			t.Errorf("image interdite %s", r.URL.Path)
		}
	}))
	defer server.Close()
	uri := server.URL + "/feed.json"
	call(t, a, "Admin", "discovery/defaults", M{"highlights": M{"source": "feed", "url": uri}}, 200)
	if err := a.syncHighlights(ctx, uri); err != nil {
		t.Fatal(err)
	}
	prev := a.highlights(ctx, user{})
	items := asList(prev["items"])
	if len(items) != 1 || obj(items[0])["title"] != "Livre" || requests.Load() != 1 || strings.Contains(encoded(prev), server.URL) || strings.Contains(encoded(prev), "secret") {
		t.Fatal(prev)
	}
	id := str(obj(items[0]), "id")
	if b, e := a.book(ctx, id); e != nil || b["release"] != nil {
		t.Fatal(b, e)
	}
	failures.Store(true)
	if err := a.syncHighlights(ctx, uri); err == nil {
		t.Fatal("panne non détectée")
	}
	if next := a.highlights(ctx, user{}); encoded(next) != encoded(prev) {
		t.Fatal(next)
	}
	call(t, a, "Admin", "discovery/defaults", M{"highlights": M{"source": "local"}}, 200)
	if len(asList(a.highlights(ctx, user{Admin: 1})["items"])) != 0 {
		t.Fatal("ancien flux toujours visible")
	}
}
