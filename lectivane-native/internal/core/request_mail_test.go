package core

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCompletedTorrentToGrimmoryAndRequester(t *testing.T) {
	for _, direct := range []bool{false, true} {
		for _, want := range []bool{false, true} {
			t.Run(fmt.Sprintf("api=%v/mail=%v", direct, want), func(t *testing.T) {
				dir := t.TempDir()
				t.Setenv("INCOMING_DIR", dir)
				if direct {
					t.Setenv("INCOMING_DIR", "")
				}
				const tag = "lectivane-1111111111111111111111111111"
				hash := strings.Repeat("a", 40)
				token := "qbt_" + strings.Repeat("x", 28)
				contents := "%PDF-1.6 Test"
				file := filepath.Join(dir, "book.pdf")
				if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
					t.Fatal(err)
				}
				var uploads, checks, reads, scans atomic.Int32
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if strings.HasPrefix(r.URL.Path, "/api/v2/") && r.Header.Get("Authorization") != "Bearer "+token {
						w.WriteHeader(401)
						return
					}
					switch r.URL.Path {
					case "/api/v2/torrents/info":
						state := "uploading"
						if checks.Add(1) == 1 {
							state = "moving"
						}
						send(w, 200, []M{{"content_path": "/downloads/complete/book.pdf", "hash": hash, "tags": tag, "progress": 1, "state": state, "completed": len(contents)}})
					case "/api/v2/torrents/files":
						if r.URL.Query().Get("hash") != hash {
							w.WriteHeader(400)
							return
						}
						send(w, 200, []M{{"index": 0, "name": "cover.jpg"}, {"index": 1, "name": "book.opf"}, {"index": 2, "name": "../livre.pdf", "size": len(contents), "progress": 1, "priority": 1}})
					case "/api/v2/torrents/downloadFile":
						if r.URL.Query().Get("hash") != hash || r.URL.Query().Get("file") != "2" {
							w.WriteHeader(400)
							return
						}
						reads.Add(1)
						w.Header().Set("Content-Type", "application/pdf")
						fmt.Fprint(w, contents)
					case "/api/v1/auth/login":
						fmt.Fprint(w, `{"data":{"accessToken":"fake"}}`)
					case "/api/v1/libraries":
						fmt.Fprint(w, `[{"id":9,"watch":false}]`)
					case "/api/v1/libraries/9/refresh":
						if r.Method != "PUT" || r.Header.Get("Authorization") != "Bearer fake" || uploads.Load() != 1 {
							w.WriteHeader(400)
							return
						}
						scans.Add(1)
						if !want {
							w.WriteHeader(403)
							return
						}
						w.WriteHeader(204)
					case "/api/v1/files/upload":
						f, _, err := r.FormFile("file")
						if err != nil {
							w.WriteHeader(400)
							return
						}
						defer f.Close()
						data, _ := io.ReadAll(f)
						if string(data) != contents || r.Header.Get("Authorization") != "Bearer fake" || r.URL.Query().Get("libraryId") != "9" || r.URL.Query().Get("pathId") != "4" {
							w.WriteHeader(400)
							return
						}
						uploads.Add(1)
						w.WriteHeader(204)
					default:
						w.WriteHeader(404)
					}
				}))
				defer srv.Close()
				a := testApp(t)
				smtp, sent, messages := mailSink(t)
				smtp["test"] = false
				call(t, a, "Admin", "smtp", smtp, 200)
				call(t, a, "Admin", "recipients/2", M{"address": "reader@example.com", "automatic": !want}, 200)
				call(t, a, "Admin", "imports/grimmory", M{"enabled": true, "mode": "upload", "url": srv.URL, "formats": []string{"book"}, "username": "u", "password": "p", "libraryId": "9", "pathId": "4"}, 200)
				call(t, a, "Admin", "services/torrent", M{"url": srv.URL, "auth": "token", "enabled": true, "token": "qbt_" + strings.Repeat("x", 28), "prefix": "/downloads/complete"}, 200)
				call(t, a, "Alice", "requests", M{"id": "dune", "format": "book", "mail": want}, 200)
				if e := a.exec(t.Context(), `UPDATE requests SET source='torrent',remote=?,status='running',options='{"source":"torrent"}' WHERE id=1`, tag); e != nil {
					t.Fatal(e)
				}
				waitFor(t, func() bool {
					a.wake()
					jobs, e := a.query(t.Context(), "SELECT target,status,error FROM imports WHERE request_id=1")
					if e != nil {
						t.Fatal(e)
					}
					imported, mailed := false, false
					for _, j := range jobs {
						if j["status"] == "failed" {
							t.Fatal(j)
						}
						if j["target"] == "grimmory" {
							imported = j["status"] == "accepted" && scans.Load() == 1 && !a.busy("index:grimmory:1") && (want || strings.Contains(str(j, "error"), "403"))
						}
						if j["target"] == "email" {
							if !want {
								t.Fatal("envoi refusé par le lecteur")
							}
							mailed = j["status"] == "mailed"
						}
					}
					return imported && mailed == want
				})
				call(t, a, "Alice", "grimmory/refresh", M{"request": 1}, 403)
				if want {
					call(t, a, "Admin", "grimmory/refresh", M{"request": 1}, 200)
				} else {
					call(t, a, "Admin", "grimmory/refresh", M{"request": 1}, 400)
				}
				if scans.Load() != 2 || uploads.Load() != 1 {
					t.Fatal("la vérification doit relire le dossier sans renvoyer le fichier")
				}
				if !want {
					rows, err := a.requests(t.Context(), user{ID: 2})
					if err != nil || len(rows) != 1 {
						t.Fatal("demande du lecteur introuvable")
					}
					imports := asList(rows[0]["imports"])
					if len(imports) != 1 || obj(imports[0])["status"] != "accepted" || !strings.Contains(str(obj(imports[0]), "warning"), "403") {
						t.Fatal("un refus d’analyse ne doit pas annuler le transfert réussi")
					}
				}
				catalogue := M{"enabled": true, "url": srv.URL}
				if err := a.put(t.Context(), "grimmory", catalogue); err != nil {
					t.Fatal(err)
				}
				match := M{"id": "grimmory:1", "title": "Dune", "author": "Frank Herbert", "formats": []string{"book"}}
				if err := a.replaceInventory(t.Context(), "grimmory", catalogue, []M{match}, 0); err != nil {
					t.Fatal(err)
				}
				job, err := a.one(t.Context(), "SELECT status,error FROM imports WHERE request_id=1 AND target='grimmory'")
				if err != nil || job["status"] != "confirmed" || job["error"] != nil {
					t.Fatal("le catalogue doit confirmer la livraison et effacer l’avertissement")
				}
				if want {
					select {
					case m := <-messages:
						if !strings.Contains(m, "reader@example.com") || !strings.Contains(m, base64.StdEncoding.EncodeToString([]byte(contents))) {
							t.Fatal("message incomplet")
						}
					default:
						t.Fatal("message absent")
					}
					if sent.Load() != 1 || a.enqueue(t.Context(), 1, "email", user{}, nil) == nil {
						t.Fatal("mail en double")
					}
				} else if sent.Load() != 0 {
					t.Fatal("mail non demandé")
				}
				if data, err := os.ReadFile(file); err != nil || string(data) != contents || uploads.Load() != 1 || checks.Load() < 2 {
					t.Fatal("fichier déplacé ou import en double")
				}
				if direct && reads.Load() != 1 || !direct && reads.Load() != 0 {
					t.Fatal("nombre de lectures API", reads.Load())
				}
				waitFor(t, func() bool { items, err := os.ReadDir(a.cfg.Downloads); return err == nil && len(items) == 0 })
			})
		}
	}
}
func TestRequestMailConsentAndPath(t *testing.T) {
	a := testApp(t)
	smtp, _, _ := mailSink(t)
	smtp["test"] = false
	call(t, a, "Admin", "smtp", smtp, 200)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book", "mail": true}, 400)
	call(t, a, "Admin", "recipients/2", M{"address": "one@example.com"}, 200)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "audio", "mail": true}, 400)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book", "mail": true}, 200)
	call(t, a, "Admin", "recipients/2", M{"address": "new@example.com", "automatic": true}, 200)
	row, err := a.requestRow(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.route(t.Context(), row, "email", true); err == nil {
		t.Fatal("adresse modifiée")
	}
	t.Setenv("INCOMING_DIR", t.TempDir())
	for _, name := range []string{"/downloads/complete-2/file.pdf", "/downloads/complete/../file.pdf", "/other/book.epub"} {
		relative := incomingPath(M{"prefix": "/downloads/complete"}, M{"client_path": name}, "")
		if _, err := incoming(t.Context(), relative, "book", t.TempDir()); err == nil {
			t.Fatal("hors du dossier autorisé")
		}
	}
}
