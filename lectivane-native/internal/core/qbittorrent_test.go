package core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTorrentResponse(t *testing.T) {
	for _, raw := range []string{"Ok.\n", `{"added":true}`, `{"success_count":0,"pending_count":1,"failure_count":0,"added_torrent_ids":[]}`, `{"success_count":1,"failure_count":0,"pending_count":0,"added_torrent_ids":["id"]}`} {
		if err := checkTorrentResponse([]byte(raw)); err != nil {
			t.Errorf("%s: %v", raw, err)
		}
	}
	for _, raw := range []string{"Fails.", "", "<html>Login</html>", `{"message":"added"}`, `{"added":false}`, `{"added":[]}`, `{"success_count":0,"pending_count":0,"failure_count":1}`} {
		if checkTorrentResponse([]byte(raw)) == nil {
			t.Errorf("faux positif %q", raw)
		}
	}
}

func TestTorrentResumeWithoutResubmitting(t *testing.T) {
	a := testApp(t)
	var sent atomic.Int32
	tag := "lectivane-" + strings.Repeat("a", 28)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/torrents/add":
			if r.FormValue("tags") != "lectivane" {
				t.Error("Étiquette par défaut inattendue")
			}
			sent.Add(1)
			w.WriteHeader(202)
			fmt.Fprint(w, `{"success_count":0,"failure_count":0,"pending_count":1,"added_torrent_ids":[]}`)
		case "/api/v2/torrents/info":
			if r.URL.Query().Get("tag") == tag {
				send(w, 200, []M{{"tags": tag, "progress": 1, "completed": 3400, "state": "uploading", "content_path": "/incoming/verified.epub"}})
				return
			}
			candidate := M{"name": "Dune.Frank.Herbert.epub", "added_on": now()/1000 - 12, "tags": tag}
			send(w, 200, []M{combine(candidate, M{"name": "Dune.Autre.Auteur.epub"}), combine(candidate, M{"tags": "unrelated"}), combine(candidate, M{"added_on": 1}), candidate})
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c := M{"url": srv.URL, "auth": "token", "enabled": true, "token": "qbt_" + strings.Repeat("x", 28)}
	call(t, a, "Admin", "services/torrent", c, 200)
	if remote, err := a.dispatch(t.Context(), c, M{"source": "torrent", "url": "https://index.invalid/book"}); err != nil || !strings.HasPrefix(remote, qbWaiting) {
		t.Fatal("ajout différé", err)
	}
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	updated := now()
	err := a.exec(t.Context(), `UPDATE requests SET status='failed',source='torrent',error='Torrent refusé par qBittorrent.',options='{"source":"torrent","chosenLabel":"Dune.Frank.Herbert.epub"}',updated=? WHERE id=1`, updated)
	if err != nil {
		t.Fatal(err)
	}
	call(t, a, "Admin", "requests/1/retry", M{}, 409)
	call(t, a, "Alice", "requests/1/recover", M{"updated": updated}, 403)
	call(t, a, "Admin", "requests/1/recover", M{"updated": updated - 10}, 409)
	call(t, a, "Admin", "requests/1/recover", M{"updated": updated}, 200)
	waitFor(t, func() bool {
		a.wake()
		r, _ := a.requestRow(t.Context(), 1)
		return r["status"] == "done" && r["remote"] == tag
	})
	if sent.Load() != 1 {
		t.Fatal("double envoi lors de la reprise")
	}
}

func TestQBSharedLabel(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	h1, h2 := strings.Repeat("a", 40), strings.Repeat("b", 40)
	links := []string{"magnet:?xt=urn:btih:" + h1, "https://index.invalid/second?key=a%2Bb"}
	var sent, lookups atomic.Int32
	var wrong atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/torrents/fetchMetadata":
			if src, err := url.PathUnescape(r.FormValue("source")); err != nil || src != links[1] {
				t.Error("wrong metadata source")
			}
			if lookups.Add(1) == 1 {
				send(w, 202, M{})
				return
			}
			send(w, 200, M{"torrent_id": h2})
		case "/api/v2/torrents/info":
			query := r.URL.Query()
			h := query.Get("hashes")
			if !among(h, h1, h2) || query.Has("tag") {
				t.Error("le suivi doit cibler le hash")
			}
			if sent.Load() == 0 || h == h2 && sent.Load() == 1 {
				send(w, 200, []M{})
				return
			}
			if wrong.Load() {
				h = h2
			}
			send(w, 200, []M{{"hash": h, "state": "uploading", "progress": 1, "tags": "Club BD", "content_path": "/incoming/" + h + ".pdf"}})
		case "/api/v2/torrents/add":
			n := int(sent.Add(1))
			if n > len(links) || r.FormValue("urls") != links[n-1] || r.FormValue("category") != "READARR" || r.FormValue("tags") != "Club BD" || len(r.MultipartForm.Value["tags"]) != 1 {
				t.Error("ajout inattendu")
			}
			if n == 1 {
				fmt.Fprint(w, "Ok.")
				return
			}
			send(w, 200, M{"added_torrent_ids": []string{h2}})
		default:
			t.Errorf("action imprévue %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c := M{"auth": "none", "url": srv.URL, "enabled": true, "tag": "  Club BD ", "category": "READARR"}
	for _, tag := range []any{"lectivane,autre", "A\nB", strings.Repeat("è", 65), 42} {
		if _, e := a.serviceConfig("torrent", combine(c, M{"tag": tag})); e == nil {
			t.Errorf("étiquette invalide acceptée %q", tag)
		}
	}
	call(t, a, "Admin", "services/torrent", c, 200)
	c = a.torrentProfile("qbittorrent")
	if c["tag"] != "Club BD" || c["category"] != "READARR" {
		t.Fatal("réglages mal enregistrés")
	}
	for i, h := range []string{h1, h2} {
		id, e := a.dispatch(ctx, c, M{"source": "torrent", "url": links[i]})
		if e != nil || id != qbPrefix+h {
			t.Fatalf("ajout %d %q %v", i, id, e)
		}
	}
	for _, h := range []string{h2, h1} {
		s, e := a.inspect(ctx, combine(c, M{"tag": "Autre"}), M{"source": "torrent"}, qbPrefix+h)
		if e != nil || !s.done || s.torrentHash != h || s.clientPath != "/incoming/"+h+".pdf" {
			t.Fatal("transfert mal associé", e)
		}
	}
	if _, e := a.addQB(ctx, c, M{"url": links[0]}); e == nil || sent.Load() != 2 {
		t.Fatal("double envoi")
	}
	wrong.Store(true)
	if _, e := a.inspect(ctx, c, M{"source": "torrent"}, qbPrefix+h1); e == nil {
		t.Fatal("hash inattendu accepté")
	}
	if _, e := a.inspect(ctx, c, M{"source": "torrent"}, "lectivane"); e == nil {
		t.Fatal("étiquette commune utilisée comme identifiant")
	}
	if got := magnetID("magnet:?xt=urn:btmh:1220" + strings.Repeat("c", 64)); got != strings.Repeat("c", 40) {
		t.Fatal("identifiant v2")
	}
}

func TestQBLegacyWaiting(t *testing.T) {
	a := testApp(t)
	h1, h2, h3 := strings.Repeat("1", 40), strings.Repeat("2", 40), strings.Repeat("3", 40)
	p := qbPending{Since: now() / 1000, Tag: "lectivane", Category: "READARR", Previous: []string{h1}}
	var ambiguous atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("tag") != p.Tag || r.URL.Query().Get("category") != p.Category {
			t.Error("filtres absents")
		}
		b := M{"hash": h1, "name": "Mon livre", "tags": p.Tag, "category": p.Category, "added_on": p.Since}
		rows := []M{b, combine(b, M{"hash": h2}), combine(b, M{"hash": h3, "name": "Un autre livre"}), combine(b, M{"hash": h3, "tags": "autre"}), combine(b, M{"hash": h3, "added_on": p.Since - 100})}
		if ambiguous.Load() {
			rows = append(rows, combine(b, M{"hash": h3}))
		}
		send(w, 200, rows)
	}))
	defer srv.Close()
	c := M{"auth": "none", "url": srv.URL}
	resolve := func(title string) (string, error) {
		return a.resolvePending(t.Context(), c, M{"releaseTitle": title}, qbWaiting+encoded(p))
	}
	if id, e := resolve("Mon livre"); e != nil || id != qbPrefix+h2 {
		t.Fatal(id, e)
	}
	if _, e := resolve(""); e == nil {
		t.Fatal("étiquette seule")
	}
	if id, e := a.resolvePending(t.Context(), c, M{"infoHash": h2, "releaseTitle": "Titre différent"}, qbWaiting+encoded(p)); e != nil || id != qbPrefix+h2 {
		t.Fatal("ID Prowlarr", id, e)
	}
	ambiguous.Store(true)
	if _, e := resolve("Mon livre"); e == nil {
		t.Fatal("titre ambigu")
	}
}
