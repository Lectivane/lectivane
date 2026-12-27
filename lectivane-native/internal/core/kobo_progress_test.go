package core

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func putKoboReading(t *testing.T, a *App, endpoint string, state M, want int) M {
	t.Helper()
	r := httptest.NewRequest("PUT", endpoint, strings.NewReader(encoded(M{"ReadingStates": []M{state}})))
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("PUT state => %d, want %d", w.Code, want)
	}
	return decode(w.Body.String())
}

func koboToggle(t *testing.T, a *App, name string, enabled bool) {
	t.Helper()
	device := obj(call(t, a, name, "state", nil, 200)["kobo"])
	call(t, a, name, "kobo/progress", M{"paired": device["paired"], "enabled": enabled}, 200)
}

func TestKoboReadingRoundTrip(t *testing.T) {
	a := communityAppAt(t, "https://books.example.org")
	params := koboLocal(t, a, fixtureArchive(t, true))
	params["account"] = 4
	base := koboPair(t, a, "Local")
	call(t, a, "Local", "kobo/add", params, 200)
	id := str(obj(asList(call(t, a, "Local", "kobo", nil, 200)["items"])[0]), "id")
	state := "/v1/library/" + id + "/state"
	path := base + state
	koboCall(t, a, "GET", path, nil, 404)
	putKoboReading(t, a, path, M{}, 404)
	koboToggle(t, a, "Local", true)
	init := koboCall(t, a, "GET", base+"/v1/initialization", nil, 200)
	if str(obj(decode(init.Body.String())["Resources"]), "reading_state") != base+"/v1/library/{Ids}/state" {
		t.Fatal("state not advertised")
	}
	other := koboPair(t, a, "Alice")
	koboToggle(t, a, "Alice", true)
	koboCall(t, a, "GET", other+state, nil, 404)
	putKoboReading(t, a, other+state, M{}, 404)
	koboCall(t, a, "GET", base+"/v1/library/"+id+","+id+"/state", nil, 404)
	stamp := now() - 20000
	update := func(p float64, ms int64) M {
		return M{"EntitlementId": id, "LastModified": koboClock(now()), "CurrentBookmark": M{"ProgressPercent": p, "LastModified": koboClock(ms)}, "StatusInfo": M{"Status": "Reading"}}
	}
	putKoboReading(t, a, path, update(101, stamp), 400)
	putKoboReading(t, a, path, update(-1, stamp), 400)
	putKoboReading(t, a, path, update(50, now()+day), 400)
	putKoboReading(t, a, path, combine(update(50, stamp), M{"EntitlementId": "other"}), 400)
	putKoboReading(t, a, path, M{"EntitlementId": id, "Statistics": M{"SpentReadingMinutes": 400}}, 400)
	if number(call(t, a, "Local", "reading/open", params, 200)["revision"]) != 0 {
		t.Fatal("malformed position stored")
	}
	result := putKoboReading(t, a, path, update(50.4, stamp), 200)
	if str(result, "RequestResult") != "Success" {
		t.Fatal("not acknowledged")
	}
	p := call(t, a, "Local", "reading/open", params, 200)
	if number(p["progress"]) != 50 || obj(p["resume"])["percent"] != 50.4 {
		t.Fatal("wrong web location", p)
	}
	get := func() M {
		t.Helper()
		var states []M
		res := koboCall(t, a, "GET", path, nil, 200)
		if json.Unmarshal(res.Body.Bytes(), &states) != nil || len(states) != 1 || strings.Contains(res.Body.String(), "private") || strings.Contains(res.Body.String(), "quotes") {
			t.Fatal("unsafe GET")
		}
		return states[0]
	}
	read := get()
	if obj(read["CurrentBookmark"])["ProgressPercent"] != 50.4 {
		t.Fatal(read)
	}
	putKoboReading(t, a, path, update(70, stamp-1), 200)
	putKoboReading(t, a, path, update(50.4, stamp+1000), 200)
	if call(t, a, "Local", "reading/open", params, 200)["revision"] != p["revision"] {
		t.Fatal("old data or echo replaced reading")
	}
	putKoboReading(t, a, path, update(12, stamp+2000), 200)
	save := combine(params, M{"revision": p["revision"], "progress": 24, "position": M{"loc": 24, "marks": []int{12}, "quotes": []M{{"a": 10, "z": 15, "note": "private"}}},
		"locator": M{"percent": 24, "source": "text/c.xhtml", "span": "kobo.14.2", "chapter": 60}})
	call(t, a, "Local", "reading/save", save, 409)
	p = call(t, a, "Local", "reading/open", params, 200)
	if number(p["progress"]) != 12 {
		t.Fatal("intentional backward move ignored")
	}
	sync := koboCall(t, a, "GET", base+"/v1/library/sync", nil, 200)
	if !strings.Contains(sync.Body.String(), `"ReadingState"`) {
		t.Fatal("missing initial position")
	}
	save["revision"] = p["revision"]
	latest := call(t, a, "Local", "reading/save", save, 200)
	mark := obj(get()["CurrentBookmark"])
	if number(mark["ProgressPercent"]) != 24 || str(obj(mark["Location"]), "Value") != "kobo.14.2" {
		t.Fatal("wrong Kobo position", mark)
	}
	headers := map[string]string{koboSyncHeader: sync.Header().Get(koboSyncHeader)}
	changes := koboCall(t, a, "GET", base+"/v1/library/sync", headers, 200)
	if strings.Contains(changes.Body.String(), "private") || !strings.Contains(changes.Body.String(), `"ChangedReadingState"`) || strings.Contains(changes.Body.String(), "BookMetadata") {
		t.Fatal("unsafe or missing delta")
	}
	headers[koboSyncHeader] = changes.Header().Get(koboSyncHeader)
	// A note or setting edit is not a page turn.
	save["stationary"], save["revision"] = true, latest["revision"]
	save["progress"] = 66
	call(t, a, "Local", "reading/save", save, 200)
	if strings.TrimSpace(koboCall(t, a, "GET", base+"/v1/library/sync", headers, 200).Body.String()) != "[]" {
		t.Fatal("duplicate reminder")
	}
	time.Sleep(3 * time.Millisecond)
	finish := M{"EntitlementId": id, "StatusInfo": M{"Status": "Finished", "LastModified": koboClock(now())}}
	putKoboReading(t, a, path, finish, 200)
	p = call(t, a, "Local", "reading/open", params, 200)
	if number(p["progress"]) != 100 || !strings.Contains(encoded(p), "private") || len(asList(obj(p["position"])["marks"])) != 1 {
		t.Fatal("notes or marks lost", p)
	}
	if str(obj(get()["StatusInfo"]), "Status") != "Finished" {
		t.Fatal("wrong status")
	}
	call(t, a, "Local", "reading/remove", combine(params, M{"revision": p["revision"]}), 200)
	putKoboReading(t, a, path, finish, 200)
	if number(call(t, a, "Local", "reading/open", params, 200)["revision"]) != 0 || str(obj(get()["StatusInfo"]), "Status") != "ReadyToRead" {
		t.Fatal("deleted reading reappeared")
	}
	koboToggle(t, a, "Local", false)
	koboCall(t, a, "GET", path, nil, 404)
	putKoboReading(t, a, path, finish, 404)
	koboToggle(t, a, "Local", true)
	if e := a.exec(t.Context(), `INSERT OR REPLACE INTO policies(user_id,rules,daily) VALUES(4,'{"book":"manual","shelf":false}',3)`); e != nil {
		t.Fatal(e)
	}
	koboCall(t, a, "GET", path, nil, 404)
	putKoboReading(t, a, path, finish, 404)
	if strings.Contains(koboCall(t, a, "GET", base+"/v1/library/sync", nil, 200).Body.String(), "ReadingState") {
		t.Fatal("disabled shelf leaked state")
	}
	if e := a.exec(t.Context(), "DELETE FROM policies WHERE user_id=4"); e != nil {
		t.Fatal(e)
	}
	koboCall(t, a, "GET", path, nil, 200)
	call(t, a, "Local", "kobo/remove", M{"id": id}, 200)
	koboCall(t, a, "GET", path, nil, 404)
	putKoboReading(t, a, path, finish, 404)
}
