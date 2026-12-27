package core

import (
	"bytes"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type artTransport func(*http.Request) (*http.Response, error)

func (f artTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func artReply(data []byte) *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(data))}
}
func TestAdminArtSearch(t *testing.T) {
	a := testApp(t)
	const key = "test-only-secret"
	const route = "art/search"
	query := M{"q": "Dunes", "provider": "google"}
	call(t, a, "Alice", route, query, 403)
	call(t, a, "Admin", route, query, 400)
	a.cfg.Offline = false
	call(t, a, "Admin", route, query, 400)
	change := func(who string, opts M, status int) {
		call(t, a, who, "discovery/defaults", M{"highlights": combine(M{"source": "local"}, opts)}, status)
	}
	change("Alice", M{"serpKey": key}, 403)
	change("Admin", M{"serpKey": key}, 200)
	change("Admin", M{"serpKey": ""}, 200)
	for _, who := range []string{"Admin", "Alice", ""} {
		state := call(t, a, who, "state", nil, 200)
		if strings.Contains(encoded(state), key) || yes(obj(state["highlights"])["googleImages"]) != (who == "Admin") {
			t.Fatal("secret or status disclosure", who)
		}
	}
	a.client.Transport = artTransport(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		switch r.URL.Host {
		case "serpapi.com":
			if q.Get("engine") != "google_images" || q.Get("api_key") != key || q.Get("q") != "Dunes" {
				t.Error("wrong Google Images parameters")
			}
			entry := M{"title": "Mer et sable", "thumbnail": "https://photo.example/thumb.jpg", "link": "https://photo.example/source", "original": "https://photo.example/art.jpg", "original_width": 1600, "original_height": 500}
			return artReply([]byte(encoded(M{"images_results": []M{entry, entry, combine(entry, M{"original": "https://127.0.0.1/local"}), combine(entry, M{"original": "https://photo.example/cover", "original_width": 310})}}))), nil
		case "api.openverse.org":
			if q.Get("q") != "Dunes" || q.Has("aspect_ratio") || q.Has("size") || q.Has("api_key") || r.Header.Get("Authorization") != "" {
				t.Error("wrong Openverse search parameters")
			}
			entry := M{"title": "Désert", "creator": "Camille", "license": "cc0", "width": 1600, "height": 500, "foreign_landing_url": "https://photo.example/source", "thumbnail": "https://photo.example/thumb.jpg", "url": "https://photo.example/art.jpg"}
			return artReply([]byte(encoded(M{"results": []M{entry, entry, combine(entry, M{"mature": true, "url": "https://photo.example/adult.jpg"}), combine(entry, M{"width": 400, "url": "https://photo.example/small.jpg"})}}))), nil
		case "commons.wikimedia.org":
			if q.Get("api_key") != "" {
				t.Error("sent key to third party")
			}
			if q.Get("pageids") == "8" {
				return artReply([]byte(`{"query":{"pages":[{"pageid":8,"imageinfo":[{"thumburl":"https://photo.example/art.jpg"}]}]}}`)), nil
			}
			if q.Get("gsrsearch") != "Dunes" {
				t.Error("wrong search")
			}
			return artReply([]byte(`{"query":{"pages":[{"pageid":8,"title":"File:Dunes.jpg","imageinfo":[{"url":"https://photo.example/huge.jpg","thumburl":"https://photo.example/thumb.jpg","descriptionurl":"https://photo.example/source","mime":"image/jpeg","width":5800,"height":2480}]}]}}`)), nil
		default:
			t.Fatalf("unexpected host %s", r.URL.Host)
		}
		return nil, nil
	})
	image := samplePanorama(t, 1600)
	a.artClient.Transport = artTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "photo.example" || !among(r.URL.Path, "/thumb.jpg", "/art.jpg") || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "" {
			t.Fatal("unexpected preview")
		}
		return artReply(image), nil
	})
	for _, p := range []string{"openverse", "google", "commons"} {
		query["provider"] = p
		res := call(t, a, "Admin", route, query, 200)
		items := asList(res["items"])
		if len(items) != 1 || strings.Contains(encoded(res), "art.jpg") || strings.Contains(encoded(res), key) {
			t.Fatal("unexpected image set")
		}
		if p == "openverse" && str(obj(items[0]), "title") != "CC0 · Camille · Désert" {
			t.Fatal("missing Openverse credit")
		}
		token := str(obj(items[0]), "token")
		endpoint := "art/preview?token=" + token
		call(t, a, "Alice", endpoint, nil, 404)
		call(t, a, "Admin", "art/preview?token=bogus", nil, 404)
		for _, size := range []string{"0", "1"} {
			r := httptest.NewRequest("GET", "/api/"+endpoint+"&full="+size, nil)
			r.Header.Set("X-Lectivane-Proxy", a.cfg.Proxy)
			r.Header.Set("X-Lectivane-User", "Admin")
			w := httptest.NewRecorder()
			a.ServeHTTP(w, r)
			cfg, e := jpeg.DecodeConfig(w.Body)
			if e != nil || cfg.Width != map[string]int{"0": 360, "1": 1600}[size] || w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
				t.Fatal("preview", size, w.Code, cfg, e)
			}
		}
		a.lock.Lock()
		cached := a.artResults[token]
		cached.uid = 999
		a.artResults[token] = cached
		a.lock.Unlock()
		call(t, a, "Admin", endpoint, nil, 404)
	}
	change("Admin", M{"clearKey": true}, 200)
	if str(a.config("highlightSearch"), "key") != "" {
		t.Fatal("secret retained")
	}
}
func TestOpenverseCommonsThumbnails(t *testing.T) {
	const root = "https://upload.wikimedia.org/wikipedia/commons/"
	const file = "a/a1/Soleil.jpg"
	small, large := openversePictures("preview", root+file, 4000, 1600)
	if small != root+"thumb/"+file+"/330px-Soleil.jpg" || large != root+"thumb/"+file+"/1920px-Soleil.jpg" {
		t.Fatal(small, large)
	}
	small, large = openversePictures("preview", "https://photo.example/art.jpg", 4000, 1600)
	if small != "preview" || large != "https://photo.example/art.jpg" {
		t.Fatal(small, large)
	}
}
func TestArtPreviewGuards(t *testing.T) {
	for _, s := range []string{"http://test.example", "https://127.0.0.1/x", "https://[::1]/", "https://x.local/x", "https://192.168.10.11/", "https://name:pass@example.com/", "https://example.com:8080"} {
		if artURL(s) {
			t.Error(s)
		}
	}
	for _, data := range [][]byte{samplePanorama(t, 600), []byte("<svg/>"), []byte("<html>")} {
		if _, e := cleanArt(data, true); e == nil {
			t.Fatal("invalid image accepted")
		}
	}
}
