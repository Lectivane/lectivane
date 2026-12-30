package core

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestReaderProfileAndGroup(t *testing.T) {
	a := communityApp(t)
	a.cancel()
	a.wg.Wait()
	ctx := t.Context()
	sponsorReader(t, a, 4)
	const group = "reader-group"
	call(t, a, "Local", group, M{"action": "list"}, 403)
	list := call(t, a, "Alice", group, M{"action": "list"}, 200)
	if html := str(list, "html"); strings.Count(html, `class="lvRecommended"`) != 1 || !strings.Contains(html, `Lecteur autonome <span class="lvRecommended">Recommandé</span>`) {
		t.Fatal("expected a single recommendation on the autonomous reader profile")
	}
	if len(asList(list["entries"])) != 1 || !strings.Contains(str(list, "html"), `name="preserve" checked`) {
		t.Fatal("wrong scope")
	}
	data := M{"action": "preview", "users": []int{4, 5}, "preserve": true, "profile": M{"mode": "catalog"}}
	call(t, a, "Alice", group, data, 403)
	call(t, a, "Admin", group, combine(data, M{"users": []int{2}}), 403)
	call(t, a, "Admin", group, combine(data, M{"users": []int{4, 4}}), 403)
	call(t, a, "Alice", "account-rights", M{"user": 4, "policy": M{"sharedAudio": false, "daily": 11, "torrent": "deny"}}, 200)
	preview := call(t, a, "Admin", group, data, 200)
	if number(preview["count"]) != 1 {
		t.Fatal(preview)
	}
	apply := combine(data, M{"action": "apply", "preview": preview["preview"]})
	call(t, a, "Admin", group, combine(apply, M{"preserve": false}), 409)
	call(t, a, "Admin", group, apply, 200)
	call(t, a, "Admin", group, apply, 409)
	if obj(a.policy(5)["rules"])["sharing"] != "catalog" || obj(a.policy(4)["rules"])["sharing"] == "catalog" {
		t.Fatal("exception lost")
	}
	data["preserve"] = false
	preview = call(t, a, "Admin", group, data, 200)
	call(t, a, "Admin", group, combine(apply, M{"preview": preview["preview"], "preserve": false}), 200)
	rules := obj(a.policy(4)["rules"])
	if permission(sharedRules(rules), "book") != "deny" || permission(rules, "book") != "request" || rules["torrent"] != "deny" || number(a.policy(4)["daily"]) != 11 {
		t.Fatal("unrelated grants changed", rules)
	}
	call(t, a, "Alice", "account-rights", M{"user": 4, "policy": M{"sharing": "library", "sharedAudio": false, "manga": "deny"}}, 200)
	effective := sharedRules(obj(a.policy(4)["rules"]))
	if permission(effective, "book") == "deny" || permission(effective, "audio") != "deny" || permission(effective, "manga") != "deny" {
		t.Fatal(effective)
	}
	// A first login inherits only the profile for the exact connector and server.
	if e := a.write(ctx, func(tx *sql.Tx) error {
		_, e := rememberProfile(tx, user{ID: 1}, directoryPreview{provider: "kavita", base: "https://k.invalid"}, M{"mode": "catalog", "remember": true})
		if e != nil {
			return e
		}
		for i, url := range []string{"https://k.invalid", "https://other.invalid"} {
			id, e := createLibraryReader(tx, "kavita", url, text(i), "New"+text(i))
			if e != nil {
				return e
			}
			var raw string
			if e = tx.QueryRow("SELECT rules FROM policies WHERE user_id=?", id).Scan(&raw); e != nil {
				return e
			}
			if (decode(raw)["sharing"] == "catalog") != (i == 0) {
				t.Fatal("profile scope")
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}

func TestReaderAccessFiles(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	srv := mockReadingServer(t, "a")
	id := registerMock(t, a, "Alice", srv.URL, "a", 2, false)
	var book string
	if err := a.db.QueryRow("SELECT book_id FROM library WHERE origin=?", id).Scan(&book); err != nil {
		t.Fatal(err)
	}
	sponsorReader(t, a, 4)
	cfg := M{"username": "reader", "askFiles": true, "enabled": true, "syncMinutes": 0}
	call(t, a, "Alice", "community/connection", M{"id": id, "config": cfg}, 200)
	body := str(call(t, a, "Alice", "forms/account/4?view=center", nil, 200), "html")
	if !strings.Contains(body, `data-rule="ask"`) || !strings.Contains(body, `name="sharing" value="library" checked`) || strings.Contains(body, srv.URL) {
		t.Fatal("invalid simulation")
	}
	call(t, a, "Alice", "account-rights", M{"user": 4, "policy": M{"sharing": "catalog"}}, 200)
	call(t, a, "Local", "community/request-file", M{"origin": id, "book": book, "format": "book"}, 403)
	if files, err := a.availableFiles(ctx, user{ID: 4}, id, book, "book"); len(files) != 0 || err == nil {
		t.Fatal("catalogue only")
	}
	call(t, a, "Alice", "account-rights", M{"user": 4, "policy": M{"sharing": "library"}}, 200)
	call(t, a, "Local", "community/request-file", M{"origin": id, "book": book, "format": "book"}, 200)
}

func TestReaderDelegatedTorrent(t *testing.T) {
	for _, scenario := range []string{"unique", "duplicate", "volume", "limit", "revoke", "disabled"} {
		t.Run(scenario, func(t *testing.T) {
			a := communityApp(t)
			a.cancel()
			a.wg.Wait()
			ctx := t.Context()
			var hits atomic.Int32
			idx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				file := M{"protocol": "torrent", "title": "Frank Herbert Dune FR PDF", "size": 43, "seeders": 6, "downloadUrl": "https://index.invalid/first"}
				if scenario == "volume" {
					file["title"] = "Frank Herbert Dune Tome 2 FR PDF"
				}
				if scenario == "limit" {
					file["size"] = 10 << 20
				}
				rows := []M{file}
				if scenario == "duplicate" {
					rows = append(rows, combine(file, M{"title": "Frank Herbert Dune FR EPUB", "downloadUrl": "https://index.invalid/second"}))
				}
				send(w, 200, rows)
			}))
			defer idx.Close()
			sponsorReader(t, a, 4)
			const resources = "community/resources"
			call(t, a, "Admin", resources, M{"action": "delegate", "manager": 2, "revision": 0}, 200)
			call(t, a, "Alice", resources, M{"action": "save", "revision": 1, "daily": 10, "volumeMB": 20, "readerMB": 2,
				"prowlarr": M{"url": idx.URL, "key": random()}, "torrent": M{"url": "https://client.invalid", "client": "qbittorrent", "retrieval": "api", "auth": "token", "token": "qbt_" + strings.Repeat("X", 28)}}, 200)
			call(t, a, "Admin", resources, M{"action": "approve", "manager": 2, "revision": 2}, 200)
			automatic := M{"user": 4, "torrentAccess": M{"mode": "auto", "manager": 2, "revision": 2}}
			call(t, a, "Alice", "account-rights", automatic, 403)
			opt := M{"action": "limits", "manager": 2, "maxDaily": 10, "maxMB": 20, "revision": 2, "readerAuto": true}
			call(t, a, "Alice", resources, opt, 403)
			call(t, a, "Admin", resources, opt, 200)
			call(t, a, "Bob", "account-rights", automatic, 403)
			call(t, a, "Local", "account-rights", automatic, 403)
			call(t, a, "Alice", "account-rights", automatic, 200)
			html := str(call(t, a, "Alice", "forms/account/4?view=center", nil, 200), "html")
			if !strings.Contains(html, `name="readerTorrent" value="auto" checked`) || strings.Contains(html, idx.URL) {
				t.Fatal("controls")
			}
			ask := M{"id": "dune", "format": "book"}
			call(t, a, "Local", "suggestions", ask, 403)
			if scenario == "disabled" {
				call(t, a, "Alice", "account-rights", M{"user": 4, "policy": M{"torrent": "deny"}}, 200)
			}
			call(t, a, "Local", "requests", ask, 200)
			row, err := a.requestRow(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "disabled" {
				if row["status"] != "pending" || hits.Load() > 0 {
					t.Fatal("disabled")
				}
				return
			}
			if row["status"] != "waiting" || number(row["responsible"]) != 2 {
				t.Fatal(row["status"])
			}
			if scenario == "revoke" {
				call(t, a, "Admin", resources, combine(opt, M{"readerAuto": false}), 200)
			}
			a.autoSelect(ctx, row)
			fresh, err := a.requestRow(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "unique" {
				if fresh["status"] != "queued" || fresh["source"] != "torrent" || hits.Load() < 1 {
					t.Fatal(fresh["status"], hits.Load(), fresh["phase"])
				}
				call(t, a, "Admin", resources, combine(opt, M{"readerAuto": false}), 200)
				fresh, err = a.requestRow(ctx, 1)
				if err != nil {
					t.Fatal(err)
				}
				call(t, a, "Admin", resources, opt, 200)
				if a.access(ctx, 4).autoReader() {
					t.Fatal("old grant revived")
				}
			}
			if fresh["status"] != "pending" || fresh["options"] != nil || fresh["phase"] != nil || scenario == "revoke" && hits.Load() != 0 {
				t.Fatal(fresh["status"], hits.Load())
			}
		})
	}
}
