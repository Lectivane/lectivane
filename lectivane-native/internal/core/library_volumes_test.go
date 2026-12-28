package core

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func TestHoldingExamples(t *testing.T) {
	raw, err := os.ReadFile("testdata/holdings.json")
	if err != nil {
		t.Fatal(err)
	}
	var suite struct {
		Book, Probe M
		Cases       []struct {
			Label, Format                        string
			Change, Local, Extra, Alias, Edition M
			Credits                              map[string]*copyCredit
			Manual, Match                        bool
		}
	}
	if err = json.Unmarshal(raw, &suite); err != nil || len(suite.Cases) == 0 {
		t.Fatal("invalid holdings fixtures", err)
	}
	b := suite.Book
	setSeries(b)
	for _, tc := range suite.Cases {
		t.Run(tc.Label, func(t *testing.T) {
			s := &shelfSeries{name: str(b, "seriesName"), id: str(b, "seriesId"), numbered: map[string]*shelfVolume{}}
			slot := s.slot(str(b, "seriesNumber"))
			slot.markCopy("book", combine(b, tc.Local))
			if tc.Extra != nil {
				slot.markCopy("book", combine(b, tc.Extra, M{"id": "other"}))
			}
			if tc.Edition != nil {
				slot.editions = M{"book": tc.Edition}
			}
			if tc.Alias != nil {
				s.aliases = []M{combine(tc.Alias, M{"id": collectionID(str(tc.Alias, "name"))})}
			}
			probe := combine(suite.Probe, tc.Change)
			setSeries(probe)
			req := M{"book": probe, "format": first(tc.Format, "book"), "status": "pending"}
			var links []M
			if tc.Manual {
				links = []M{{"bookId": probe["id"], "id": s.id, "name": s.name, "number": b["seriesNumber"]}}
			}
			shelves := map[string]*shelfSeries{s.id: s}
			manual := linkIndex(links)
			groups := volumeGroups(shelves, manual)
			if got := groups[0].Volumes[0].Credits; encoded(got) != encoded(tc.Credits) {
				t.Errorf("browser credits: got %s want %s", encoded(got), encoded(tc.Credits))
			}
			hits := requestedCopies(shelves, []M{req}, manual)
			if (len(hits) > 0) != tc.Match {
				t.Errorf("want match %v, got %v", tc.Match, hits)
			}
		})
	}
}

func TestSeriesSummaryAndRequestCopy(t *testing.T) {
	volumes := []M{
		{"number": "0", "book": "pending", "cover": "zero"},
		{"number": "1", "book": "owned"},
		{"number": "1.5", "audio": "owned", "book": "owned", "cover": "insert"},
		{"number": "3", "audio": "pending", "book": "owned", "cover": "last"},
	}
	if c := summarizeSeries(volumes, 4, "book"); c != (seriesSummary{All: 6, Owned: 3, Pending: 1, Missing: 2, Jacket: 2}) {
		t.Errorf("print %+v", c)
	}
	if c := summarizeSeries(volumes, 4, "audio"); c != (seriesSummary{All: 6, Owned: 1, Pending: 1, Missing: 4, Jacket: 2}) {
		t.Errorf("audio %+v", c)
	}
	if c := summarizeSeries(nil, 0, "audio"); c.Jacket != -1 || c.Missing != 0 {
		t.Fatal("empty series")
	}

	s := &shelfSeries{numbered: map[string]*shelfVolume{}, aliases: []M{{"id": "alias", "shift": 1}, {"id": "partial", "partial": true}}}
	s.slot("2").markCopy("book", M{"id": "local", "title": "Tome II", "author": "A."})
	shelves := map[string]*shelfSeries{"main": s}
	req := M{"book": M{"id": "catalog", "title": "Tome II", "author": "A.", "seriesId": "alias", "seriesNumber": "01"}, "format": "book", "status": "waiting"}
	match := func(r M) M { return requestedCopies(shelves, []M{r}, nil) }
	if v := obj(match(req)["book:catalog"]); v["id"] != "local" || v["title"] != "Tome II" || len(v) != 2 {
		t.Fatal("unresolved or excessive copy information")
	}
	for _, change := range []M{{"status": "done"}, {"format": "audio"}, {"book": M{"id": "catalog", "seriesId": "partial", "seriesNumber": "2"}}} {
		if len(match(combine(req, change))) != 0 {
			t.Fatal("unrelated volume")
		}
	}
	shelves["other"] = &shelfSeries{aliases: []M{{"id": "alias", "shift": 0}}}
	if len(match(req)) != 0 {
		t.Fatal("ambiguous alias")
	}
}

func TestLibraryVolumeVisibilityAndRefresh(t *testing.T) {
	a := testApp(t)
	id := createTestSeries(t, a)
	verify := func(user string, want ...string) M {
		root := call(t, a, user, "state", nil, 200)
		actual := []string{}
		for _, group := range asList(root["libraryVolumes"]) {
			for _, copy := range asList(obj(group)["volumes"]) {
				v := obj(copy)
				actual = append(actual, str(v, "id")+"/"+str(v, "format")+"/"+str(v, "number"))
			}
		}
		slices.Sort(actual)
		slices.Sort(want)
		if !slices.Equal(actual, want) {
			t.Fatalf("%s: %v, want %v", user, actual, want)
		}
		return root
	}
	if verify("")["libraryVolumes"] != nil {
		t.Fatal("inventory for guest")
	}
	root := verify("Alice", "a:1/book/1", "b:3/book/3", "c:2/audio/2")
	verify("Bob", "a:1/book/1", "b:3/book/3", "c:2/audio/2", "c:2/book/2")
	path := "state?volumeVersion=" + str(root, "volumeVersion") + "&libraryVersion=" + str(root, "libraryVersion")
	cached := call(t, a, "Alice", path, nil, 200)
	if cached["libraryVolumes"] != nil || cached["library"] != nil {
		t.Fatal("unchanged inventory was resent")
	}
	call(t, a, "Alice", "series/request", M{"id": id, "format": "book", "numbers": []string{"2"}}, 200)
	pending := call(t, a, "Alice", path, nil, 200)
	if pending["volumeVersion"] == root["volumeVersion"] || pending["libraryVolumes"] == nil {
		t.Fatal("stale series")
	}
	if len(obj(pending["requestCopies"])) != 0 {
		t.Fatal("private copy from Bob exposed to Alice")
	}
	if _, e := a.writer.Exec("INSERT INTO library VALUES('personal:2','c:2','book')"); e != nil {
		t.Fatal(e)
	}
	visible := call(t, a, "Alice", path, nil, 200)
	if len(obj(visible["requestCopies"])) != 1 {
		t.Fatal("missing copy for visible pending request")
	}
	if _, e := a.writer.Exec("DELETE FROM library WHERE origin='personal:2'"); e != nil {
		t.Fatal(e)
	}
	verify("Alice", "a:1/book/1", "b:3/book/3", "c:2/audio/2")
	if _, e := a.writer.Exec("DELETE FROM library WHERE origin='calibre'"); e != nil {
		t.Fatal(e)
	}
	verify("Alice", "a:1/book/1", "c:2/audio/2")
}
