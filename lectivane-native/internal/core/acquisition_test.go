package core

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPrivateAcquisition(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var ownerHits, indexHits, sent atomic.Int32
	owner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { ownerHits.Add(1); w.WriteHeader(403) }))
	defer owner.Close()
	must(a.put(ctx, "prowlarr", M{"url": owner.URL, "enabled": true, "key": "owner-secret"}))
	must(a.put(ctx, "torrent", M{"url": owner.URL, "enabled": true}))
	idx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		indexHits.Add(1)
		if r.Header.Get("X-Api-Key") != "alice-indexer" || r.URL.Path != "/api/v1/search" {
			w.WriteHeader(403)
			return
		}
		fmt.Fprint(w, `[{"protocol":"torrent","title":"Frank Herbert Dune FR PDF","size":43,"seeders":6,"downloadUrl":"https://index.invalid/fichier"},{"protocol":"usenet","title":"Frank Herbert Dune FR PDF","downloadUrl":"https://index.invalid/usenet"}]`)
	}))
	defer idx.Close()
	key := "qbt_" + strings.Repeat("X", 28)
	client := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/api/v2/torrents/fetchMetadata":
			send(w, 200, M{"hash": strings.Repeat("c", 40)})
		case "/api/v2/torrents/add":
			if r.FormValue("tags") != "Club" {
				t.Error("Étiquette privée incorrecte")
			}
			sent.Add(1)
			fmt.Fprint(w, "Ok.")
		case "/api/v2/torrents/info":
			if sent.Load() == 0 {
				send(w, 200, []M{})
				return
			}
			send(w, 200, []M{{"hash": strings.Repeat("c", 40), "tags": "Club", "state": "uploading", "progress": 1, "completed": 43, "content_path": "/incoming/dune.pdf"}})
		default:
			w.WriteHeader(404)
		}
	}))
	defer client.Close()
	common, personal := t.TempDir(), t.TempDir()
	const pdf = "%PDF-1.6\n/Title(Dune) /Author(Frank Herbert)\n%%EOF\n"
	must(os.WriteFile(filepath.Join(common, "dune.pdf"), []byte("%PDF-1.7 wrong"), 0600))
	must(os.WriteFile(filepath.Join(personal, "dune.pdf"), []byte(pdf), 0600))
	t.Setenv("INCOMING_DIR", common)
	t.Setenv(incomingEnv(2), personal)
	service := M{"action": "save", "revision": 1, "daily": 5, "volumeMB": 20, "readerMB": 2,
		"prowlarr": M{"url": idx.URL, "key": "alice-indexer"}, "torrent": M{"tag": "Club", "url": client.URL, "client": "qbittorrent", "retrieval": "folder", "auth": "token", "token": key}}
	const path = "community/resources"
	ask := M{"id": "dune", "format": "book"}
	call(t, a, "Local", "suggestions", ask, 403)
	call(t, a, "Alice", path, service, 403)
	enable := M{"manager": 2, "action": "delegate", "revision": 0}
	call(t, a, "Alice", path, enable, 403)
	call(t, a, "Admin", path, enable, 200)
	call(t, a, "Admin", path, enable, 409)
	call(t, a, "Admin", "community/sponsor", M{"user": 4, "manager": 2, "action": "assign"}, 200)
	call(t, a, "Bob", "community/sponsor", M{"user": 4, "action": "accept"}, 403)
	if !a.access(ctx, 4).requestOnly {
		t.Fatal("pending reader using credentials")
	}
	call(t, a, "Alice", "community/sponsor", M{"user": 4, "action": "accept"}, 200)
	call(t, a, "Alice", path, service, 200)
	approval := M{"action": "approve", "manager": 2, "revision": 2}
	call(t, a, "Alice", path, approval, 403)
	call(t, a, "Bob", path, approval, 403)
	call(t, a, "Local", "suggestions", ask, 403)
	call(t, a, "Alice", "suggestions", ask, 200)
	if indexHits.Load() != 0 || ownerHits.Load() != 0 {
		t.Fatal("search before approval")
	}
	call(t, a, "Admin", path, approval, 200)
	if err := a.write(ctx, func(tx *sql.Tx) error {
		p := loadAccess(ctx, tx, 4)
		r := M{"user_id": 4}
		if limits(tx, p, r, 2<<20, true) != nil || limits(tx, p, r, 2<<20+1, true) == nil {
			t.Fatal("reader volume limit")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{"Alice", "Admin", "Bob", "Local"} {
		state := encoded(call(t, a, who, "state", nil, 200))
		if strings.Contains(state, "alice-indexer") || strings.Contains(state, key) || strings.Contains(state, "owner-secret") {
			t.Fatal("secret in state", who)
		}
		if (who == "Bob" || who == "Local") && strings.Contains(state, idx.URL) {
			t.Fatal("private URL", who)
		}
	}
	must(a.exec(ctx, `INSERT OR REPLACE INTO policies(user_id,rules,daily) VALUES(4,'{"book":"request","torrent":"allow"}',2)`))
	call(t, a, "Local", "requests", ask, 200)
	call(t, a, "Local", "requests/1/releases", ask, 403)
	offers := func() M {
		t.Helper()
		result := call(t, a, "Alice", "requests/1/releases", ask, 200)
		rows := asList(result["rows"])
		if len(rows) != 1 || obj(rows[0])["source"] != "torrent" || strings.Contains(encoded(result), "index.invalid") {
			t.Fatal("scoped results", len(rows), result["errors"])
		}
		return M{"ticket": obj(rows[0])["ticket"]}
	}
	old := offers()
	service["revision"] = 2
	call(t, a, "Alice", path, service, 200)
	call(t, a, "Alice", "requests/1/approve", old, 409)
	for _, who := range []string{"Admin", "Bob"} {
		rows := call(t, a, who, "state", nil, 200)["requests"]
		if len(asList(rows)) != 0 {
			t.Fatal("private request visible to", who)
		}
		call(t, a, who, "requests/1/approve", M{"proposal": true}, 403)
		call(t, a, who, "requests/1/releases", ask, 403)
	}
	call(t, a, "Alice", "requests/1/approve", M{"source": "torrent", "binding": "2/3", "url": "https://invalid.invalid"}, 403)
	call(t, a, "Alice", "requests/1/approve", offers(), 200)
	get := func(status string) M {
		t.Helper()
		r, e := a.requestRow(ctx, 1)
		must(e)
		if r["status"] != status || number(r["responsible"]) != 2 {
			t.Fatal("unexpected state", r["status"], r["error"])
		}
		return r
	}
	a.process(ctx, get("queued"))
	r := get("running")
	service["revision"] = 3
	call(t, a, "Alice", path, service, 409)
	central := M{"action": "centralize", "manager": 2, "revision": 3}
	call(t, a, "Admin", path, central, 409)
	a.process(ctx, r)
	r = get("done")
	b, e := os.ReadFile(filepath.Join(a.cfg.Downloads, str(r, "filename")))
	must(e)
	if string(b) != pdf || ownerHits.Load() != 0 || sent.Load() != 1 || indexHits.Load() < 2 {
		t.Fatal("incorrect private copy or fallback", ownerHits.Load(), sent.Load(), indexHits.Load())
	}
	call(t, a, "Admin", path, M{"action": "suspend", "manager": 2, "revision": 3}, 200)
	if a.access(ctx, 4).active || yes(a.transferConfig(r)["enabled"]) {
		t.Fatal("suspended credentials")
	}
	call(t, a, "Alice", path, service, 403)
	call(t, a, "Admin", path, M{"action": "resume", "manager": 2, "revision": 3}, 200)
	if !a.access(ctx, 4).active {
		t.Fatal("resume")
	}
	call(t, a, "Alice", path, M{"action": "off", "revision": 3}, 200)
	if a.access(ctx, 4).active || a.access(ctx, 2).active {
		t.Fatal("implicit fallback after disconnect")
	}
	call(t, a, "Admin", path, central, 409)
	central["revision"] = 4
	call(t, a, "Admin", path, central, 200)
	if p := a.access(ctx, 4); p.manager != 0 || !p.requestOnly {
		t.Fatal("central route")
	}
	call(t, a, "Alice", "suggestions", ask, 403)
	service["revision"] = 5
	call(t, a, "Alice", path, service, 403)
}
func TestPrivateAccount(t *testing.T) {
	a := communityApp(t)
	call(t, a, "Admin", "users/2", M{"password": "ChangedByOwner123"}, 403)
	call(t, a, "Admin", "recipients/2", M{"address": "other@example.org"}, 403)
	call(t, a, "Admin", "users/2", M{"enabled": false}, 200)
	if a.access(t.Context(), 2).active {
		t.Fatal("disabled administrator")
	}
}

func TestPrivateWaitingAndPromotion(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	ctx := t.Context()
	call(t, a, "Local", "requests", M{"id": "dune", "format": "book"}, 200)
	rows := asList(call(t, a, "Local", "state", nil, 200)["requests"])
	if len(rows) != 1 || yes(obj(rows[0])["unassigned"]) || !a.access(ctx, 4).requestOnly {
		t.Fatal("missing waiting state")
	}
	sponsorReader(t, a, 4)
	call(t, a, "Admin", "community/resources", M{"manager": 2, "action": "delegate", "revision": 0}, 200)
	if a.access(ctx, 4).active {
		t.Fatal("no server configured")
	}
	if e := a.exec(ctx, "UPDATE manager_resources SET state='active' WHERE manager=2"); e != nil {
		t.Fatal(e)
	}
	call(t, a, "Admin", "community/resources", M{"manager": 2, "action": "limits", "maxDaily": 1, "maxMB": 10, "revision": 1}, 200)
	call(t, a, "Bob", "community/review", M{"action": "approve", "request": 1}, 403)
	call(t, a, "Alice", "community/review", M{"action": "approve", "request": 1}, 200)
	r, err := a.requestRow(ctx, 1)
	if err != nil || r["status"] != "waiting" || r["phase"] != "searching" {
		t.Fatal("approval without a proposal", err, r["status"], r["phase"])
	}
	if err = a.write(ctx, func(tx *sql.Tx) error {
		if limits(tx, loadAccess(ctx, tx, 4), M{"user_id": 4}, 0, true) == nil {
			t.Fatal("daily cap ignored")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	group := a.access(ctx, 4)
	for range 10 {
		if !group.allowSearch(4) {
			t.Fatal("unexpected throttling")
		}
	}
	if group.allowSearch(4) || !group.allowSearch(2) {
		t.Fatal("reader search limits")
	}
	call(t, a, "Admin", "community/role", M{"user": 4, "role": "manager", "quota": 1}, 200)
	if p := a.access(ctx, 4); p.manager != 0 || !p.requestOnly {
		t.Fatal("promotion reused services")
	}
	var n int
	if err = a.db.QueryRow("SELECT count(*) FROM sponsorship WHERE user_id=4").Scan(&n); err != nil || n != 0 {
		t.Fatal("stale sponsorship", err)
	}
}
func TestPrivateClientPin(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	old := M{"url": "https://old.invalid", "enabled": true}
	r := M{"source": "torrent", "user_id": 1, "status": "running", "options": encoded(M{"clientKey": clientIdentity(old)})}
	if e := a.put(ctx, "torrent", old); e != nil || !yes(a.transferConfig(r)["enabled"]) {
		t.Fatal("original client", e)
	}
	if e := a.put(ctx, "torrent", M{"url": "https://new.invalid", "enabled": true}); e != nil || yes(a.transferConfig(r)["enabled"]) {
		t.Fatal("job moved to another client", e)
	}
}
