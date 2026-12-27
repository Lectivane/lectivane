package core

import (
	"slices"
	"testing"
)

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
	verify("Alice", "a:1/book/1", "b:3/book/3", "c:2/audio/2")
	if _, e := a.writer.Exec("DELETE FROM library WHERE origin='calibre'"); e != nil {
		t.Fatal(e)
	}
	verify("Alice", "a:1/book/1", "c:2/audio/2")
}
