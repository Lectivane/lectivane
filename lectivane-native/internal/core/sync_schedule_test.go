package core

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func libraryRow(t *testing.T, s *Store, id string) M {
	t.Helper()
	r, e := s.one(t.Context(), "SELECT synced,sync_minutes,sync_failed,problem FROM services WHERE id=?", id)
	if e != nil {
		t.Fatal(e)
	}
	return r
}

func TestLibraryIntervals(t *testing.T) {
	a := testApp(t)
	defsByName := map[string]M{}
	for _, v := range asList(call(t, a, "Admin", "state", nil, 200)["services"]) {
		d := obj(v)
		if libraryID(str(d, "id")) {
			defsByName[str(d, "id")] = obj(d["config"])
		}
	}
	for _, id := range defs.Libraries {
		if number(defsByName[id]["syncMinutes"]) != 60 {
			t.Fatal(id, "default")
		}
		call(t, a, "Admin", "services/"+id, M{"enabled": false, "syncMinutes": 137}, 200)
		if number(libraryRow(t, a.Store, id)["sync_minutes"]) != 137 {
			t.Fatal(id)
		}
	}
	for _, bad := range []any{-1, 1, 4, 10081, 5.5, "", "3.5", "bad", false, nil} {
		call(t, a, "Admin", "services/grimmory", M{"syncMinutes": bad}, 400)
	}
	for _, good := range []any{"0", 5, "60", 10080} {
		call(t, a, "Admin", "services/grimmory", M{"syncMinutes": good}, 200)
	}
	call(t, a, "Alice", "services/grimmory", M{"syncMinutes": 45}, 403)
	call(t, a, "Admin", "services/grimmory", M{"enabled": false}, 200)
	if number(libraryRow(t, a.Store, "grimmory")["sync_minutes"]) != 10080 {
		t.Fatal("old client lost interval")
	}
	if number(libraryRow(t, a.Store, "komga")["sync_minutes"]) != 137 {
		t.Fatal("another library changed")
	}
}

// Use an isolated worker with no other jobs (in particular no discovery feeds).
func TestScheduledLibraryReads(t *testing.T) {
	s := startDB(t)
	var requests atomic.Int32
	var denied atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if denied.Load() {
			w.WriteHeader(403)
			return
		}
		fmt.Fprint(w, `<feed><entry><id>urn:booklore:book:100</id><title>Le Jardin</title><author><name>Test</name></author></entry></feed>`)
	}))
	defer srv.Close()
	a := &App{Store: s, runtimeState: newRuntime()}
	a.ctx, a.cancel = context.WithCancel(t.Context())
	defer a.Close()
	ctx := a.ctx
	settings := M{"enabled": true, "url": srv.URL, "syncMinutes": "15"}
	if e := a.service(ctx, "grimmory", settings); e != nil {
		t.Fatal(e)
	}
	if e := a.service(ctx, "calibre", M{"enabled": true, "url": srv.URL, "syncMinutes": 0}); e != nil {
		t.Fatal(e)
	}
	if e := a.service(ctx, "bookorbit", M{"enabled": false, "url": srv.URL}); e != nil {
		t.Fatal(e)
	}
	if e := a.exec(ctx, "UPDATE services SET synced=? WHERE id='grimmory'", now()-15*60000+350); e != nil {
		t.Fatal(e)
	}
	cfg := a.config("grimmory")
	row := libraryRow(t, s, "grimmory")
	if a.syncStatus("grimmory", row, cfg)["nextSync"] != number(row["synced"])+900000 {
		t.Fatal("wrong deadline")
	}
	if a.syncStatus("calibre", libraryRow(t, s, "calibre"), a.config("calibre"))["nextSync"] != nil {
		t.Fatal("manual deadline")
	}
	if a.syncStatus("bookorbit", libraryRow(t, s, "bookorbit"), a.config("bookorbit"))["nextSync"] != nil {
		t.Fatal("disabled deadline")
	}
	a.wg.Go(a.watchLibraries)
	waitFor(t, func() bool { return requests.Load() > 0 && !a.busy("sync:grimmory") })
	if requests.Load() != 1 {
		t.Fatal("simultaneous jobs", requests.Load())
	}
	good := number(libraryRow(t, s, "grimmory")["synced"])
	settings["syncMinutes"] = 75
	settings["syncNow"] = true
	if e := a.service(ctx, "grimmory", settings); e != nil {
		t.Fatal(e)
	}
	if a.busy("sync:grimmory") || syncDeadline(libraryRow(t, s, "grimmory")) != good+75*60000 {
		t.Fatal("cadence edit forced a scan or lost the timestamp")
	}
	denied.Store(true)
	if _, e := a.syncInventory(ctx, "grimmory"); e == nil {
		t.Fatal("403")
	}
	row = libraryRow(t, s, "grimmory")
	var count int
	if e := s.db.QueryRow("SELECT count(*) FROM library WHERE origin='grimmory'").Scan(&count); e != nil || count != 1 {
		t.Fatal(e, count)
	}
	if number(row["synced"]) != good || number(row["sync_failed"]) == 0 || syncDeadline(row) != number(row["sync_failed"])+75*60000 {
		t.Fatal("retry", row)
	}
	denied.Store(false)
	if _, e := a.syncInventory(ctx, "grimmory"); e != nil {
		t.Fatal(e)
	}
	row = libraryRow(t, s, "grimmory")
	if row["sync_failed"] != nil || row["problem"] != nil || syncDeadline(row) != number(row["synced"])+75*60000 {
		t.Fatal("manual refresh", row)
	}
	if _, e := a.readInventory(ctx, "grimmory", true); e != nil || requests.Load() != 3 {
		t.Fatal("stale timer", e)
	}
	if _, e := a.syncInventory(ctx, "calibre"); e != nil || requests.Load() != 4 {
		t.Fatal("manual mode", e)
	}
	if e := a.exec(ctx, "UPDATE services SET synced=? WHERE id='grimmory'", now()-30*60000); e != nil {
		t.Fatal(e)
	}
	settings["syncMinutes"] = 15
	if e := a.service(ctx, "grimmory", settings); e != nil {
		t.Fatal(e)
	}
	waitFor(t, func() bool { return requests.Load() == 5 && !a.busy("sync:grimmory") })
	// One refresh on migration, including when the regular interval is not due.
	if e := a.exec(ctx, "UPDATE services SET refresh_series=1 WHERE id IN ('calibre','grimmory')"); e != nil {
		t.Fatal(e)
	}
	a.replanSync()
	waitFor(t, func() bool { return requests.Load() == 6 && !a.busy("sync:grimmory") })
	if _, e := a.readInventory(ctx, "grimmory", true); e != nil || requests.Load() != 6 {
		t.Fatal("upgrade refresh repeated", e)
	}
	if _, e := a.readInventory(ctx, "calibre", true); e != nil || requests.Load() != 6 {
		t.Fatal("manual schedule ignored", e)
	}
}
