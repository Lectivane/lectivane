package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCoverOwnerClear(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	const path = "cover-cache"
	preview := M{"action": "preview"}
	for _, name := range []string{"Alice", "Lecteur"} {
		for _, b := range []M{preview, {"action": "save", "days": 1}, {"action": "clear", "through": 1, "confirm": true}} {
			call(t, a, name, path, b, 403)
		}
		if call(t, a, name, "state", nil, 200)["coverCache"] != nil {
			t.Fatal("private shortcut")
		}
	}
	if !yes(call(t, a, "Admin", "state", nil, 200)["coverCache"]) {
		t.Fatal("missing shortcut")
	}
	if number(call(t, a, "Admin", path, preview, 200)["days"]) != 30 {
		t.Fatal("default retention")
	}
	for _, v := range []any{0, 366, 1.5, "bad"} {
		call(t, a, "Admin", path, M{"action": "save", "days": v}, 400)
	}
	d := &a.thumbs
	put := func(k string, n int) {
		t.Helper()
		if err := d.put(ctx, k, "bnf", make([]byte, n), now()+90*day, 0); err != nil {
			t.Fatal(err)
		}
	}
	put("old", 10000)
	put("one", 110000)
	put("two", 120000)
	if _, err := d.db.Exec("UPDATE covers SET created=? WHERE cache_key='old'", now()-7*day); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Admin", path, M{"action": "save", "days": 3}, 200)
	if number(a.config("coverCache")["days"]) != 3 {
		t.Fatal("not persisted")
	}
	snap := call(t, a, "Admin", path, preview, 200)
	if number(snap["count"]) != 2 || number(snap["bytes"]) != 230000 {
		t.Fatal(snap)
	}
	call(t, a, "Admin", path, M{"action": "clear", "through": snap["through"]}, 400)
	put("after-preview", 6000)
	result := call(t, a, "Admin", path, M{"action": "clear", "through": snap["through"], "confirm": true}, 200)
	if number(result["freed"]) <= 0 || number(result["removed"]) != 2 || number(obj(result["after"])["bytes"]) != 6000 || number(result["freed"]) != number(obj(result["before"])["disk"])-number(obj(result["after"])["disk"]) {
		t.Fatal(result)
	}
	put("late", 5000)
	if _, _, ok := d.get(ctx, "late"); ok {
		t.Fatal("in-flight request restored data after purge")
	}
	if _, err := a.book(ctx, "dune"); err != nil {
		t.Fatal("catalogue affected", err)
	}
}
func TestCoverRetentionAndLRU(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	d := &s.thumbs
	d.budget = 100
	for _, key := range []string{"a", "b"} {
		if err = d.put(ctx, key, "bnf", make([]byte, 40), now()+day, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = d.db.Exec("UPDATE covers SET touched=? WHERE cache_key='b'", now()-day); err != nil {
		t.Fatal(err)
	}
	if err = d.put(ctx, "c", "bnf", make([]byte, 40), now()+day, 0); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := d.get(ctx, "b"); ok {
		t.Fatal("least recently viewed retained")
	}
	s.Close()
	s, err = Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, key := range []string{"a", "c"} {
		if _, _, ok := s.thumbs.get(ctx, key); !ok {
			t.Fatal("missing after reopen", key)
		}
	}
	for _, cc := range []string{"private", "no-store", "max-age=0", "no-cache", "public, s-maxage=10"} {
		if coverDeadline(http.Header{"Cache-Control": {cc}, "Age": {"12"}}) > now() {
			t.Fatal(cc)
		}
	}
}
func TestOptionalCoverHTTP(t *testing.T) {
	a := directoryTestApp(t)
	a.cfg.Offline = true
	ctx := t.Context()
	if err := a.put(ctx, "applebooks", M{"enabled": true}); err != nil {
		t.Fatal(err)
	}
	const isbn = "9782266320481"
	book := shape(M{"id": "apple:42", "title": "Exemple", "cover": "https://is1-ssl.mzstatic.com/example.jpg", "isbn": isbn, "formats": []string{"book"}})
	if err := a.saveBooks(ctx, []M{book}); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		url  string
		want int
	}{
		{"cover?id=apple:42&format=book", 204},
		{"jacket?id=apple:42&format=book&isbn=" + isbn, 204},
		{"cover?id=apple:42&format=unknown", 404},
		{"cover?id=apple:99&format=book", 404},
		{"jacket?id=apple:42&format=book&isbn=9782266320480", 404},
		{"jacket?id=apple:42&format=audio&isbn=" + isbn, 404},
	} {
		r := httptest.NewRequest(http.MethodGet, "/api/books/"+tt.url, nil)
		w := httptest.NewRecorder()
		if strings.HasPrefix(tt.url, "cover") {
			if err := a.metadataCover(ctx, w, r, user{ID: 1}); err != nil {
				problem(w, err)
			}
		} else if err := a.jacket(ctx, w, r, user{ID: 1}); err != nil {
			problem(w, err)
		}
		if w.Code != tt.want || tt.want == 204 && (w.Body.Len() != 0 || w.Header().Get("Cache-Control") != "private, no-store") {
			t.Errorf("%s: got %d, want %d", tt.url, w.Code, tt.want)
		}
	}
}

func TestSharedMetadataCover(t *testing.T) {
	a := directoryTestApp(t)
	ctx := t.Context()
	if e := a.put(ctx, "applebooks", M{"enabled": true}); e != nil {
		t.Fatal(e)
	}
	book := shape(M{"id": "apple:42", "title": "Test", "cover": "https://is1-ssl.mzstatic.com/example.jpg", "formats": []string{"book"}})
	if e := a.saveBooks(ctx, []M{book}); e != nil {
		t.Fatal(e)
	}
	pic := testPoster(t, 260, 390, 1)
	var calls atomic.Int32
	a.artClient.Transport = artTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "is1-ssl.mzstatic.com" {
			t.Error("wrong provider")
		}
		calls.Add(1)
		return artReply(pic), nil
	})
	get := func(id int64, tag string, want int) string {
		req := httptest.NewRequest("GET", "/api/books/cover?id=apple:42&format=book", nil)
		req.Header.Set("If-None-Match", tag)
		w := httptest.NewRecorder()
		if e := a.metadataCover(ctx, w, req, user{ID: id}); e != nil {
			problem(w, e)
		}
		if w.Code != want {
			t.Errorf("status %d expected %d", w.Code, want)
		}
		return w.Header().Get("ETag")
	}
	var wg sync.WaitGroup
	for id := range 6 {
		wg.Go(func() { get(int64(id), "", 200) })
	}
	wg.Wait()
	get(3, get(1, "", 200), 304)
	if calls.Load() != 1 {
		t.Fatal("shared fetch", calls.Load())
	}
	if e := a.put(ctx, "applebooks", M{"enabled": false}); e != nil {
		t.Fatal(e)
	}
	get(1, "", 404)
	if allowedCover("applebooks", "https://127.0.0.1/x") || allowedCover("applebooks", "https://mzstatic.com.example.org/test.jpg") {
		t.Fatal("untrusted host")
	}
}

func TestCoverRecheckAfterSync(t *testing.T) {
	c := newLibraryCovers()
	calls := 0
	cl := &http.Client{Transport: artTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		res := artReply([]byte("\x89PNG\r\n\x1a\nart" + text(calls)))
		res.Header.Set("ETag", "v"+text(calls))
		if calls == 2 {
			if r.Header.Get("If-None-Match") != "v1" {
				t.Error("missing validator")
			}
			res.StatusCode = 304
		}
		return res, nil
	})}
	get := func(ctx context.Context) string {
		data, e := c.get(ctx, cl, "grimmory", "https://books.invalid/1", nil)
		if e != nil {
			t.Fatal(e)
		}
		return string(data)
	}
	ctx := t.Context()
	orig := get(ctx)
	for k, v := range c.images {
		v.at = v.at.Add(-47 * time.Hour)
		c.images[k] = v
	}
	c.synced("komga")
	if get(ctx) != orig || calls != 1 {
		t.Fatal("unrelated sync or ttl")
	}
	c.synced("grimmory")
	if get(ctx) != orig || calls != 2 {
		t.Fatal("conditional 304")
	}
	c.synced("grimmory")
	if !strings.HasSuffix(get(ctx), "3") {
		t.Fatal("replacement cover not loaded")
	}
	for k, v := range c.images {
		v.at = v.at.Add(-49 * time.Hour)
		c.images[k] = v
	}
	if get(ctx) == orig || calls != 4 {
		t.Fatal("48h expiration")
	}
}

func TestDeployCacheBudget(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	open := func(mb string) *Store {
		defaults, e := ReadDeployment(func(key string) string {
			if key == "LECTIVANE_COVER_CACHE_MAX_MB" {
				return mb
			}
			return ""
		})
		if e != nil {
			t.Fatal(e)
		}
		store, e := OpenWithDefaults(ctx, dir, defaults)
		if e != nil {
			t.Fatal(e)
		}
		return store
	}
	s := open("")
	if s.thumbs.budget != 256<<20 {
		t.Fatal("default budget")
	}
	s.Close()
	s = open("1024")
	for _, key := range []string{"old", "recent"} {
		if e := s.thumbs.put(ctx, key, "bnf", make([]byte, 600<<10), now()+day, 0); e != nil {
			t.Fatal(e)
		}
	}
	stats, err := s.thumbs.stats(ctx)
	if err != nil || number(stats["limit"]) != 1<<30 || number(stats["count"]) != 2 {
		t.Fatal(stats, err)
	}
	s.Close()
	s = open("1")
	defer s.Close()
	if _, _, ok := s.thumbs.get(ctx, "old"); ok {
		t.Fatal("reduced budget not applied at startup")
	}
	if _, _, ok := s.thumbs.get(ctx, "recent"); !ok {
		t.Fatal("recent entry evicted")
	}
}
