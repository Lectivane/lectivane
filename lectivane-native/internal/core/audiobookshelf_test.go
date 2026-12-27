package core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAudioInventoryAndRollback(t *testing.T) {
	a := testApp(t)
	var broken atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer mock-key" || r.Method != "GET" {
			t.Error("autorisation")
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/api/libraries":
			fmt.Fprint(w, `{"libraries":[{"id":"fiction","name":"Fiction","mediaType":"book"},{"id":"news","mediaType":"podcast"}]}`)
		case "/api/libraries/fiction/items":
			if r.URL.Query().Get("minified") != "0" {
				t.Error("minified")
			}
			if r.URL.Query().Get("page") == "0" {
				fmt.Fprint(w, `{"total":2,"page":0,"results":[{"id":"abs_1","mediaType":"book","libraryId":"fiction","media":{"coverPath":"local","numAudioFiles":2,"duration":6000,"metadata":{"authorName":"Ada A","title":"Exemple audio","seriesName":"Test audio #3","language":"fr"}}}]}`)
			} else if broken.Load() {
				fmt.Fprint(w, `{"total":2,"page":1,"results":[]}`)
			} else {
				fmt.Fprint(w, `{"total":2,"page":1,"results":[{"id":"abs_2","mediaType":"book","media":{"numAudioFiles":0,"metadata":{"title":"Ebook"}}}]}`)
			}
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	id := "audiobookshelf"
	c, err := a.serviceConfig(id, M{"enabled": true, "url": srv.URL + "/api", "key": "mock-key", "shareFiles": true})
	if err != nil || !yes(c["shareFiles"]) || libraryProvider(id, c) {
		t.Fatal(c, err)
	}
	if err := a.put(t.Context(), id, c); err != nil {
		t.Fatal(err)
	}
	_, report, err := a.inventory(t.Context(), id, c, true)
	if err != nil || len(asList(report["libraries"])) != 1 {
		t.Fatal(report, err)
	}
	if n, err := a.syncInventory(t.Context(), id); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	broken.Store(true)
	if _, err := a.syncInventory(t.Context(), id); err == nil {
		t.Fatal("Un inventaire incomplet a été accepté")
	}
	var f, data string
	if err := a.db.QueryRow("SELECT format,data FROM library l JOIN books b ON b.id=l.book_id WHERE origin=?", id).Scan(&f, &data); err != nil || f != "audio" {
		t.Fatal(err, f)
	}
	b := visible(decode(data))
	if str(b, "seriesNumber") != "3" || str(b, "duration") != "01:40:00" || strings.Contains(encoded(b), srv.URL) || readerPath(id, []byte(`"abs_1"`), "") != "item/abs_1" {
		t.Fatal(b)
	}
	if _, _, err := a.inventory(t.Context(), id, combine(c, M{"libraryId": "news"}), false); err == nil {
		t.Fatal("podcast sélectionné")
	}
}
