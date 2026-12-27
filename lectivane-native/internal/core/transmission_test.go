package core

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTransmissionSwitchAndDelivery(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	inbox := t.TempDir()
	t.Setenv("INCOMING_DIR", inbox)
	if err := os.WriteFile(filepath.Join(inbox, "Dune.epub"), []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	var adds, progress atomic.Int32
	hash := strings.Repeat("a", 40)
	magnetURL := "magnet:?xt=urn:btih:" + hash
	const password = "example-pass-transmission"
	const oldPassword = "example-pass-qbt"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "qa" || p != password {
			w.WriteHeader(401)
			return
		}
		if r.Method != "POST" || r.URL.Path != "/prefix/transmission/rpc" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("Route RPC incorrecte %s", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		session := "first"
		if adds.Load() > 0 {
			session = "renewed"
		}
		if r.Header.Get(transmissionSessionHeader) != session {
			w.Header().Set(transmissionSessionHeader, session)
			w.WriteHeader(409)
			return
		}
		var req M
		if json.NewDecoder(r.Body).Decode(&req) != nil || req["jsonrpc"] != "2.0" {
			t.Error("Commande RPC")
			w.WriteHeader(400)
			return
		}
		args := obj(req["params"])
		var result M
		switch req["method"] {
		case "session_get":
			result = M{"version": "4.1.5 (test)", "download_dir": "/finished"}
		case "torrent_add":
			if args["filename"] != magnetURL || args["paused"] != false || len(args) != 3 || encoded(args["labels"]) != encoded([]string{"lectivane"}) {
				t.Error("Paramètres d’ajout")
			}
			adds.Add(1)
			result = M{"torrent_added": M{"hash_string": hash, "id": 2}}
		case "torrent_get":
			if encoded(args["ids"]) != encoded([]string{hash}) {
				t.Error("Le suivi doit cibler le hash")
			}
			fraction := float64(progress.Load()) / 100
			result = M{"torrents": []M{{"hash_string": hash, "status": 4, "error": 0, "metadata_percent_complete": 1, "percent_done": fraction, "left_until_done": 4 * (1 - fraction), "total_size": 4, "have_valid": 4 * fraction, "download_dir": "/finished", "name": "Dune.epub"}}}
		default:
			t.Error("Méthode inattendue", req["method"])
		}
		send(w, 200, M{"jsonrpc": "2.0", "id": req["id"], "result": result})
	}))
	defer srv.Close()

	// Simulate a pre-upgrade qBittorrent profile on the very same host and login.
	qb := M{"enabled": true, "url": srv.URL + "/prefix", "auth": "password", "username": "qa", "password": oldPassword, "category": "books", "retrieval": "api"}
	if err := a.put(ctx, "torrent", qb); err != nil {
		t.Fatal(err)
	}
	tr := combine(qb, M{"client": "transmission", "password": "", "retrieval": "api", "token": "ignored"})
	call(t, a, "Admin", "services/torrent", tr, 400)
	tr["password"] = password
	call(t, a, "Alice", "test/torrent", tr, 403)
	call(t, a, "Admin", "services/torrent", combine(tr, M{"client": "unknown"}), 400)
	call(t, a, "Admin", "services/torrent", combine(tr, M{"auth": "token"}), 400)
	test := call(t, a, "Admin", "test/torrent", tr, 200)
	if test["suggestedPrefix"] != "/finished" || torrentClient(a.config("torrent")) != "qbittorrent" || adds.Load() != 0 {
		t.Fatal("Le test doit rester en lecture seule")
	}
	tr["prefix"] = test["suggestedPrefix"]
	call(t, a, "Admin", "services/torrent", tr, 200)
	active := a.config("torrent")
	if torrentClient(active) != "transmission" || active["retrieval"] != "folder" || active["category"] != nil || active["token"] != nil {
		t.Fatal("Champs qBittorrent transmis à Transmission")
	}
	for _, name := range []string{"Admin", "Alice"} {
		state := encoded(call(t, a, name, "state", nil, 200))
		if strings.Contains(state, oldPassword) || strings.Contains(state, password) {
			t.Fatal("Secret divulgué")
		}
	}
	progress.Store(25)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	call(t, a, "Admin", "requests/1/approve", M{"source": "torrent", "url": magnetURL}, 200)
	waitFor(t, func() bool {
		a.wake()
		r, _ := a.requestRow(ctx, 1)
		return number(r["progress"]) == 25 && number(r["bytes"]) == 1
	})
	// Switch back while the download is running. An old request still uses qBittorrent.
	qb["password"] = ""
	call(t, a, "Admin", "services/torrent", qb, 200)
	if a.config("torrent")["password"] != oldPassword || a.transferConfig(M{"status": "done", "source": "torrent", "remote": "lectivane-old"})["category"] != "books" {
		t.Fatal("Ancien profil non récupéré")
	}
	progress.Store(100)
	waitFor(t, func() bool { a.wake(); r, _ := a.requestRow(ctx, 1); return r["status"] == "done" })
	r, _ := a.requestRow(ctx, 1)
	if r["remote"] != transmissionPrefix+hash || r["client_path"] != "/finished/Dune.epub" || adds.Load() != 1 {
		t.Fatal("Suivi interrompu ou double envoi")
	}
	f, err := a.prepareTorrent(ctx, r, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	state := call(t, a, "Alice", "state", nil, 200)
	if strings.Contains(encoded(state), hash) || obj(asList(state["requests"])[0])["torrentClient"] != "transmission" {
		t.Fatal("Client affiché ou confidentialité du suivi")
	}
	tr["password"] = ""
	call(t, a, "Admin", "services/torrent", tr, 200)
	if a.config("torrent")["password"] != password {
		t.Fatal("Le mot de passe Transmission a été perdu")
	}
	call(t, a, "Admin", "services/torrent", combine(tr, M{"url": "http://other.invalid"}), 400)
}

func TestTransmissionLegacyAndSafeguards(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	hash := strings.Repeat("b", 40)
	var adds, mode atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("Authentification inattendue")
		}
		var req M
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			w.WriteHeader(400)
			return
		}
		var args M
		switch req["method"] {
		case "session_get":
			send(w, 200, M{"result": "method name not recognized", "arguments": M{}})
			return
		case "session-get":
			args = M{"version": "4.0.6", "download-dir": "/ready"}
		case "torrent-add":
			if encoded(obj(req["arguments"])["labels"]) != encoded([]string{"BD Club"}) {
				t.Error("Étiquette Transmission incorrecte")
			}
			adds.Add(1)
			if mode.Load() == 1 {
				args = M{"torrent-duplicate": M{"hashString": hash}}
			} else {
				args = M{"torrent-added": M{"hashString": hash}}
			}
		case "torrent-get":
			row := M{"status": 6, "error": 0, "percentDone": 1, "metadataPercentComplete": 1, "leftUntilDone": 0, "haveValid": 16, "totalSize": 16, "hashString": hash, "downloadDir": "/ready", "name": "Album.cbz"}
			switch mode.Load() {
			case 2:
				row["status"] = 2
			case 3:
				row["metadataPercentComplete"] = 0
			case 4:
				row["hashString"] = strings.Repeat("c", 40)
			case 5:
				row["name"] = "../unexpected.epub"
			case 6:
				row["error"] = 3
			case 7:
				delete(row, "leftUntilDone")
			case 8:
				row["haveValid"] = 10
			case 9:
				args = M{"torrents": []M{}}
			}
			if args == nil {
				args = M{"torrents": []M{row}}
			}
		default:
			t.Error("Dialecte RPC inattendu")
		}
		send(w, 200, M{"arguments": args, "result": "success"})
	}))
	defer srv.Close()
	c := M{"auth": "none", "tag": "BD Club", "url": srv.URL + "/transmission/rpc", "enabled": true, "client": "transmission"}
	call(t, a, "Admin", "services/torrent", c, 200)
	opts := M{"source": "torrent", "url": "https://index.invalid/album.torrent"}
	remote, err := a.dispatch(ctx, c, opts)
	if err != nil {
		t.Fatal(err)
	}
	mode.Store(1)
	if _, err = a.dispatch(ctx, c, opts); err == nil {
		t.Fatal("Doublon adopté")
	}
	for k := int32(2); k <= 9; k++ {
		mode.Store(k)
		status, err := a.inspect(ctx, c, opts, remote)
		if status.done || (k >= 4) != (err != nil) {
			t.Fatalf("État invalide %d déclaré terminé ou accepté, %v", k, err)
		}
	}
	mode.Store(0)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	updated := now()
	err = a.exec(ctx, `UPDATE requests SET status='failed',source='torrent',remote=?,options=?,updated=? WHERE id=1`, remote, encoded(combine(opts, M{"torrentClient": "transmission"})), updated)
	if err != nil {
		t.Fatal(err)
	}
	call(t, a, "Admin", "requests/1/retry", M{}, 409)
	call(t, a, "Admin", "requests/1/recover", M{"updated": updated}, 200)
	waitFor(t, func() bool {
		a.wake()
		r, _ := a.requestRow(ctx, 1)
		return r["status"] == "done" && r["client_path"] == "/ready/Album.cbz"
	})
	if adds.Load() != 2 {
		t.Fatal("Réémission pendant la reprise")
	}
}

func TestTransmissionErrorsAndURL(t *testing.T) {
	for in, want := range map[string]string{"http://host:9091": "http://host:9091/transmission/rpc", "https://host/path/transmission/web/": "https://host/path/transmission/rpc", "https://host/custom/rpc": "https://host/custom/rpc"} {
		if transmissionURL(in) != want {
			t.Error(in)
		}
	}
	a := testApp(t)
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/unavailable/rpc":
			w.Header().Set(transmissionSessionHeader, fmt.Sprint(n.Add(1)))
			w.WriteHeader(409)
		case "/bad/rpc":
			w.WriteHeader(401)
		case "/redirect/rpc":
			http.Redirect(w, r, "/leak", http.StatusTemporaryRedirect)
		case "/leak":
			t.Error("Redirection suivie")
		default:
			send(w, 200, M{"jsonrpc": "2.0", "id": 1, "error": M{"message": "secret-tracker"}})
		}
	}))
	defer srv.Close()
	for _, path := range []string{"unavailable", "bad", "redirect", "error"} {
		_, err := a.testTransmission(t.Context(), M{"url": srv.URL + "/" + path + "/rpc"})
		if err == nil || strings.Contains(err.Error(), "secret-tracker") {
			t.Fatal("Erreur Transmission non gérée", path)
		}
	}
	if n.Load() != 2 {
		t.Fatal("Trop de tentatives de session")
	}
}
