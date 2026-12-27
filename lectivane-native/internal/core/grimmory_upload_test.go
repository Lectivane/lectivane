package core

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestGrimmoryConfirmationByDestination(t *testing.T) {
	a := communityApp(t)
	var pages atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login":
			fmt.Fprint(w, `{"accessToken":"mock"}`)
		case "/api/v1/books/page":
			pages.Add(1)
			if r.URL.Query().Get("facet") != "library:3" || r.URL.Query().Get("size") != "24" || r.Header.Get("Authorization") != "Bearer mock" {
				t.Error("wrong page")
			}
			fmt.Fprint(w, `{"content":[{"id":91,"libraryId":3,"primaryFile":{"fileSizeKb":44267,"fileName":"Gaston [LV-17] (2019).pdf"}}]}`)
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c := M{"url": srv.URL, "mode": "upload", "libraryId": "3", "pathId": "4", "enabled": true, "formats": []any{"book"}}
	ctx := t.Context()
	if e := a.put(ctx, "sendgrimmory", c); e != nil {
		t.Fatal(e)
	}
	if e := a.exec(ctx, `INSERT INTO requests(id,user_id,book_id,format,status,bytes,filename) VALUES(17,4,'dune','book','done',45329576,'Gaston.pdf')`); e != nil {
		t.Fatal(e)
	}
	r, e := a.requestRow(ctx, 17)
	if e != nil {
		t.Fatal(e)
	}
	_, key, e := a.route(ctx, r, "grimmory", false)
	if e != nil {
		t.Fatal(e)
	}
	if e = a.exec(ctx, `INSERT INTO imports(request_id,target,status,destination,updated) VALUES(17,'grimmory','accepted',?,?)`, key, now()); e != nil {
		t.Fatal(e)
	}
	a.confirmGrimmoryUploads(ctx, "grimmory")
	var status string
	if e = a.db.QueryRow("SELECT status FROM imports WHERE target='grimmory' AND request_id=17").Scan(&status); e != nil || status != "confirmed" || pages.Load() != 1 {
		t.Fatal(e, status, pages.Load())
	}
	for _, f := range []M{
		{"libraryId": 1, "id": 91, "primaryFile": M{"fileSizeKb": 44267, "fileName": "Gaston [LV-17].pdf"}},
		{"libraryId": 3, "id": 91, "primaryFile": M{"fileSizeKb": 44267, "fileName": "Gaston [LV-170].pdf"}},
		{"libraryId": 3, "id": 91, "primaryFile": M{"fileSizeKb": 44267, "fileName": "Gaston [LV-17].epub"}},
		{"libraryId": 3, "id": 91, "primaryFile": M{"fileSizeKb": 44, "fileName": "Gaston [LV-17].pdf"}},
	} {
		if grimmoryFileListed([]any{f}, "3", 17, "Gaston.pdf", 45329576) {
			t.Fatal("false confirmation", f)
		}
	}
}

func TestGrimmoryRejectsOversizeBeforeTransfer(t *testing.T) {
	a := communityApp(t)
	var uploads, limit atomic.Int32
	limit.Store(100)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login":
			fmt.Fprint(w, `{"accessToken":"mock"}`)
		case "/api/v1/libraries":
			fmt.Fprint(w, `[{"id":3,"paths":[{"id":4}]}]`)
		case "/api/v1/settings":
			if r.Header.Get("Authorization") != "Bearer mock" || r.Method != "GET" {
				t.Error("bad settings request")
			}
			fmt.Fprintf(w, `{"maxFileUploadSizeInMb":%d,"hidden":"not-for-ui"}`, limit.Load())
		case "/api/v1/files/upload":
			uploads.Add(1)
			if _, err := io.Copy(io.Discard, r.Body); err != nil {
				t.Error(err)
			}
			w.WriteHeader(204)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c := M{"url": srv.URL, "mode": "upload", "libraryId": "3", "pathId": "4"}
	info, err := a.testDestination(t.Context(), "grimmory", c)
	if err != nil || !strings.Contains(encoded(info), "100 Mio") || strings.Contains(encoded(info), "not-for-ui") {
		t.Fatal(info, err)
	}
	f, err := os.CreateTemp(t.TempDir(), "album-*.pdf")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = f.Truncate(165696246); err != nil {
		t.Fatal(err)
	}
	_, err = a.upload(t.Context(), "grimmory", c, f, "Gaston.pdf")
	if err == nil || !strings.Contains(err.Error(), "100 Mio") || !strings.Contains(err.Error(), "158,0 Mio") || uploads.Load() != 0 {
		t.Fatal(err, uploads.Load())
	}
	limit.Store(256)
	if _, err = a.upload(t.Context(), "grimmory", c, f, "Gaston.pdf"); err != nil || uploads.Load() != 1 {
		t.Fatal(err, uploads.Load())
	}
}

func TestGrimmoryWatcherAvoidsTwoParsers(t *testing.T) {
	a := communityApp(t)
	var scans atomic.Int32
	var response atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/auth/login" {
			fmt.Fprint(w, `{"accessToken":"mock"}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer mock" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/api/v1/libraries":
			fmt.Fprint(w, response.Load().(string))
		case "/api/v1/libraries/3/refresh":
			if r.Method != "PUT" {
				t.Error("unexpected scan method")
			}
			scans.Add(1)
			w.WriteHeader(204)
		default:
			t.Error("unexpected call", r.URL.Path)
		}
	}))
	defer server.Close()
	c := M{"mode": "upload", "libraryId": "3", "url": server.URL}
	response.Store(`{"data":[{"id":1,"watch":false},{"id":3,"watch":true}]}`)
	if e := a.indexGrimmory(t.Context(), c, true); e != nil || scans.Load() != 0 {
		t.Fatal(e, scans.Load())
	}
	if e := a.scanGrimmory(t.Context(), c); e != nil || scans.Load() != 1 {
		t.Fatal("manual scan", e, scans.Load())
	}
	response.Store(`[{"id":1,"watch":false},{"id":3}]`)
	if e := a.indexGrimmory(t.Context(), c, true); e == nil || scans.Load() != 1 {
		t.Fatal("unknown watch", e, scans.Load())
	}
	response.Store(`[{"id":3,"watch":false}]`)
	if e := a.indexGrimmory(t.Context(), c, true); e != nil || scans.Load() != 2 {
		t.Fatal(e, scans.Load())
	}
}

func TestGrimmoryDirectLargePDF(t *testing.T) {
	a := communityApp(t)
	const size int64 = 165696246
	f, err := os.CreateTemp(t.TempDir(), "album*.pdf")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteAt([]byte("%PDF-1.6"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteAt([]byte("%%EOF"), size-5); err != nil {
		t.Fatal(err)
	}
	var attempts, accepted atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login":
			fmt.Fprint(w, `{"accessToken":"mock"}`)
		case "/api/v1/libraries":
			w.Header().Set("Cf-Ray", "example")
			fmt.Fprint(w, `[{"id":3,"name":"BD","paths":[{"id":4,"path":"/books/BD"}]}]`)
		case "/api/v1/files/upload":
			if r.Header.Get("Authorization") != "Bearer mock" || r.URL.Query().Get("libraryId") != "3" || r.URL.Query().Get("pathId") != "4" || r.ContentLength <= size {
				t.Error("wrong route or size")
				w.WriteHeader(400)
				return
			}
			if attempts.Add(1) == 1 {
				w.Header().Set("Cf-Ray", "example")
				w.WriteHeader(413)
				return
			}
			m, e := r.MultipartReader()
			if e != nil {
				t.Error(e)
				return
			}
			p, e := m.NextPart()
			if e != nil {
				t.Error(e)
				return
			}
			n, e := io.Copy(io.Discard, p)
			if e != nil || n != size || p.FileName() != "Album.pdf" || p.FormName() != "file" {
				t.Error(n, e)
				return
			}
			if _, e = m.NextPart(); e != io.EOF {
				t.Error(e)
				return
			}
			accepted.Add(1)
			w.WriteHeader(204)
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	c := M{"url": server.URL, "mode": "upload", "libraryId": "3", "pathId": "4", "username": "u", "password": "p"}
	info, err := a.testDestination(t.Context(), "grimmory", c)
	if err != nil || !strings.Contains(encoded(info), "Cloudflare") {
		t.Fatal(info, err)
	}
	_, err = a.upload(t.Context(), "grimmory", c, f, "Album.pdf")
	for _, s := range []string{"HTTP 413", "158,0 Mio", "Cloudflare"} {
		if err == nil || !strings.Contains(err.Error(), s) {
			t.Fatal(err)
		}
	}
	if attempts.Load() != 1 || accepted.Load() != 0 {
		t.Fatal("unexpected retry")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if _, err = a.upload(t.Context(), "grimmory", c, f, "Album.pdf"); err != nil || accepted.Load() != 1 || attempts.Load() != 2 {
		t.Fatal(err)
	}
	c["url"] = server.URL + "/missing"
	if err = a.scanGrimmory(t.Context(), c); err == nil || !strings.Contains(err.Error(), "404") || attempts.Load() != 2 {
		t.Fatal(err)
	}
	if _, err = a.testDestination(t.Context(), "grimmory", c); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatal(err)
	}
}
