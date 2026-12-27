package core

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProfileAvatars(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	sponsorReader(t, a, 4)
	base := M{"theme": "light", "format": "all", "language": "fr", "color": "ocean"}
	picture := func(w int) string {
		var buffer bytes.Buffer
		if err := jpeg.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, w, 192)), nil); err != nil {
			t.Fatal(err)
		}
		buffer.WriteString("discard-me")
		return base64.StdEncoding.EncodeToString(buffer.Bytes())
	}
	payload := combine(base, M{"avatarChoice": "photo", "photo": picture(192)})
	read := func(name, key string, want int) {
		r := httptest.NewRequest(http.MethodGet, "/api/avatars/"+key, nil)
		if name != "" {
			r.Header.Set("X-Lectivane-Proxy", a.cfg.Proxy)
			r.Header.Set("X-Lectivane-User", name)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("photo %q got %d want %d", name, w.Code, want)
		}
		if want == 200 {
			cfg, err := jpeg.DecodeConfig(bytes.NewReader(w.Body.Bytes()))
			if err != nil || cfg.Width != 192 || cfg.Height != 192 || w.Header().Get("Content-Type") != "image/jpeg" || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") || strings.Contains(w.Body.String(), "discard-me") {
				t.Fatal("unfiltered photo", err)
			}
		}
	}
	state := func(name string) string {
		p := obj(call(t, a, name, "state", nil, 200)["profile"])
		if p["photo"] != nil {
			t.Fatal("photo embedded in state")
		}
		return str(p, "avatar")
	}
	for _, name := range []string{"Admin", "Alice", "Local"} {
		call(t, a, name, "profile", payload, 200)
		key := state(name)
		if !strings.HasPrefix(key, "photo-") {
			t.Fatal("missing photo")
		}
		read(name, key, 200)
		read("", key, 401)
		read("Lecteur", key, 404)
		read("Bob", key, 404)
		read("Admin", key, 200)
		if name == "Local" {
			read("Alice", key, 200)
		}
		call(t, a, name, "profile", base, 200)
		if state(name) != key {
			t.Fatal("unrelated change lost photo")
		}
		call(t, a, name, "profile", combine(base, M{"avatarChoice": "holmes"}), 200)
		if state(name) != "holmes" {
			t.Fatal("missing portrait")
		}
		read(name, key, 404)
		for _, portrait := range []string{"dorian", "prince", "scheherazade", "dartagnan", "bagheera", "anne", "mermaid", "quixote", "lupin"} {
			call(t, a, name, "profile", combine(base, M{"avatarChoice": portrait}), 200)
			if got := state(name); got != portrait {
				t.Fatalf("profile %s got %q, want %q", name, got, portrait)
			}
		}
		call(t, a, name, "profile", base, 200)
		if state(name) != "lupin" {
			t.Fatal("unrelated change lost portrait")
		}
		call(t, a, name, "profile", combine(base, M{"avatarChoice": ""}), 200)
		if state(name) != "" {
			t.Fatal("initials not restored")
		}
	}
	for _, b := range []M{{"avatarChoice": "../unsafe"}, {"avatarChoice": "photo", "photo": picture(193)}, {"avatarChoice": "photo", "photo": "bad"}, {"avatarChoice": "nemo", "photo": "data"}, {"photo": "data"}} {
		call(t, a, "Local", "profile", combine(base, b), 400)
	}
	call(t, a, "Local", "profile", combine(payload, M{"address": "bad address"}), 400)
	if state("Local") != "" {
		t.Fatal("invalid profile partially saved")
	}
}
