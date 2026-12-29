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

func TestFrenchSummaryPreference(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	en := "She finds the crown and must return to the forest with her friends to save the city from a new enemy."
	fr := "Elle retourne dans la forêt avec ses amis pour sauver la ville et retrouver une couronne."
	b := shape(M{"id": "hc:111", "title": "Fury Bound", "author": "Sable Sorensen", "description": en, "provider": "Hardcover", "isbn": "9789047211648"})
	// The original has no edition language. A mislabeled English notice and a
	// different volume must not mask a matching French edition.
	for _, k := range []string{"hardcover", "applebooks"} {
		if err := a.put(ctx, k, M{"enabled": true, "key": "sample"}); err != nil {
			t.Fatal(err)
		}
	}
	api := "books/summary?id=hc:111"
	if err := a.saveBooks(ctx, []M{b, combine(b, M{"id": "apple:200", "language": "fr", "description": en})}); err != nil {
		t.Fatal(err)
	}
	res := call(t, a, "Alice", api, nil, 200)
	if !yes(res["original"]) || res["language"] != "en" || res["description"] != en {
		t.Fatal(res)
	}
	if err := a.saveBooks(ctx, []M{combine(b, M{"id": "apple:201", "language": "fr", "provider": "Apple Books France", "description": fr, "isbn": "9782221127483"})}); err != nil {
		t.Fatal(err)
	}
	res = call(t, a, "Alice", api, nil, 200)
	if res["description"] != fr || res["language"] != "fr" || yes(res["original"]) {
		t.Fatal(res)
	}
	call(t, a, "Alice", "discovery/preferences", M{"summaryLanguage": "edition"}, 403)
	call(t, a, "Admin", "discovery/defaults", M{"summaryLanguage": "bad"}, 400)
	call(t, a, "Admin", "discovery/defaults", M{"summaryLanguage": "edition"}, 200)
	if res = call(t, a, "Alice", api, nil, 200); res["description"] != en || yes(res["original"]) {
		t.Fatal(res)
	}
	if state := call(t, a, "Alice", "state", nil, 200); state["summaryLanguage"] != "edition" {
		t.Fatal("missing summary preference")
	}
}

func TestLibrarySizeAndLabels(t *testing.T) {
	a := testApp(t)
	var head atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/opds/catalog" {
			fmt.Fprint(w, `<feed><entry><id>urn:book:100</id><title>Le lac</title>
   <link rel="http://opds-spec.org/acquisition" href="/100" type="application/vnd.comicbook+zip" length="72000000"/>
   <link rel="http://opds-spec.org/acquisition" href="/100/cbr" type="application/x-cbr"/></entry></feed>`)
			return
		}
		if r.Method != "HEAD" || r.URL.Path != "/100/cbr" {
			t.Errorf("unexpected transfer %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
			return
		}
		head.Add(1)
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", "92000000")
	}))
	defer server.Close()
	call(t, a, "Admin", "services/grimmory", M{"enabled": true, "url": server.URL, "username": "reader", "password": "test", "shareFiles": true}, 200)
	call(t, a, "Admin", "sync/grimmory", M{}, 200)
	library := asList(call(t, a, "Alice", "state", nil, 200)["library"])
	var b M
	for _, item := range library {
		if obj(item)["origin"] == "grimmory" {
			b = obj(obj(item)["book"])
		}
	}
	group := str(b, "archiveGroup")
	if len(group) != 64 || b["archiveFormat"] != "cbz" || strings.Contains(encoded(b), server.URL) {
		t.Fatalf("public archive fields %v", b)
	}
	patch := M{"labels": M{group: "manga"}}
	firstView := call(t, a, "Alice", "state?archiveVersion=", nil, 200)
	cachedPath := "state?libraryVersion=" + str(firstView, "libraryVersion") + "&archiveVersion=" + str(firstView, "archiveVersion")
	if same := call(t, a, "Alice", cachedPath, nil, 200); firstView["archiveRelations"] == nil || same["archiveRelations"] != nil || same["library"] != nil {
		t.Fatal("duplicate archive snapshot")
	}
	if other := call(t, a, "Admin", cachedPath, nil, 200); other["archiveRelations"] == nil || other["archiveVersion"] == firstView["archiveVersion"] {
		t.Fatal("archive revision must be scoped to the reader")
	}
	call(t, a, "Alice", "archive-labels", patch, 403)
	call(t, a, "Admin", "archive-labels", M{"labels": M{group: "audio"}}, 400)
	call(t, a, "Admin", "archive-labels", patch, 200)
	if updated := call(t, a, "Alice", cachedPath, nil, 200); updated["archiveRelations"] == nil || updated["library"] != nil || updated["archiveVersion"] == firstView["archiveVersion"] {
		t.Fatal("label change must refresh hints without retransmitting books")
	}
	checkArchiveEditor(t, a, group, server.URL)
	state := call(t, a, "Alice", "state", nil, 200)
	if obj(state["archiveLabels"])[group] != "manga" || yes(obj(state["classification"])["enabled"]) {
		t.Fatal("visual label changed import rules")
	}
	query := url.Values{"origin": {"grimmory"}, "format": {"book"}, "id": {str(b, "id")}}
	files := asList(call(t, a, "Alice", "library/files?"+query.Encode(), nil, 200)["files"])
	if len(files) != 2 {
		t.Fatal(files)
	}
	for _, item := range files {
		file := obj(item)
		query.Set("ref", str(file, "ref"))
		v := call(t, a, "Alice", "library/file-size?"+query.Encode(), nil, 200)
		want := int64(72000000)
		if file["ext"] == "cbr" {
			want = 92000000
		} else if number(file["bytes"]) != want {
			t.Fatal(file)
		}
		if number(v["bytes"]) != want {
			t.Fatal(v)
		}
	}
	if head.Load() != 1 {
		t.Fatal("HEAD count", head.Load())
	}
	query.Set("ref", "wrong")
	call(t, a, "Alice", "library/file-size?"+query.Encode(), nil, 404)
	call(t, a, "", "library/file-size?"+query.Encode(), nil, 401)
}
