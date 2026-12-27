package core

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLibraryCovers(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	auth := headers{"Authorization": "Basic abc"}
	uri := "https://library.invalid/cover"
	requests := 0
	up := true
	a.client.Transport = artTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		if up {
			return artReply([]byte("\x89PNG\r\n\x1a\nart")), nil
		}
		res := artReply(nil)
		res.StatusCode = 403
		return res, nil
	})
	c := a.covers
	if _, e := c.get(ctx, a.client, "grimmory", uri, auth); e != nil {
		t.Fatal(e)
	}
	up = false
	for i := range 10 {
		if _, e := c.get(ctx, a.client, "grimmory", uri+text(i), auth); e == nil {
			t.Fatal("should fail")
		}
	}
	if requests != 4 {
		t.Fatal("too many attempts", requests)
	}
	if _, e := c.get(ctx, a.client, "grimmory", uri, auth); e != nil || requests != 4 {
		t.Fatal("cache should remain available")
	}
	if _, e := c.get(ctx, a.client, "grimmory", uri, nil); e == nil {
		t.Fatal("credential change ignored")
	}
	up = true
	if _, e := c.get(ctx, a.client, "kavita", uri, nil); e != nil {
		t.Fatal("independent provider", e)
	}
	delete(c.failures, "grimmory")
	if e := a.put(ctx, "grimmory", M{"enabled": true, "url": "https://library.invalid"}); e != nil {
		t.Fatal(e)
	}
	if e := a.saveBooks(ctx, []M{shape(M{"id": "grimmory:1", "title": "Test", "opdsCover": uri})}); e != nil {
		t.Fatal(e)
	}
	if e := a.exec(ctx, "INSERT INTO library(origin,book_id,format) VALUES('grimmory','grimmory:1','book')"); e != nil {
		t.Fatal(e)
	}
	w := httptest.NewRecorder()
	if e := a.cover(ctx, w, "grimmory:1"); e != nil || w.Header().Get("Content-Type") != "image/png" {
		t.Fatal(e)
	}
	if e := a.exec(ctx, "DELETE FROM library WHERE origin='grimmory'"); e != nil {
		t.Fatal(e)
	}
	if e := a.cover(ctx, w, "grimmory:1"); e == nil {
		t.Fatal("cached cover served after removal")
	}
}
