package core

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestVolumeCacheSnapshotBoundaries(t *testing.T) {
	a := testApp(t)
	createTestSeries(t, a)
	exec := func(query string) {
		t.Helper()
		if _, err := a.writer.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO favorites VALUES(2,'a:1')")
	state := func(name string) M { t.Helper(); return call(t, a, name, "state", nil, 200) }
	alice := state("Alice")
	first := a.volumes.current
	if first == nil {
		t.Fatal("duplicate favourite prevented reuse")
	}
	bob := state("Bob")
	if len(asList(bob["libraryVolumes"])) == 0 || a.volumes.current != first || alice["volumeVersion"] == bob["volumeVersion"] {
		t.Fatal("private shelves changed shared state or client validation")
	}
	exec("DELETE FROM library WHERE origin='personal:3'")
	bob = state("Bob")
	if a.volumes.current != first {
		t.Fatal("private-only change evicted common version")
	}
	if len(asList(bob["libraryVolumes"])) != len(asList(alice["libraryVolumes"])) {
		t.Fatal("different group count")
	}
	exec("INSERT INTO reading_languages(user_id,language) VALUES(3,'en') ON CONFLICT(user_id) DO UPDATE SET language=excluded.language")
	state("Bob")
	if a.volumes.current == first {
		t.Fatal("distinct language reused projection")
	}
	exec("INSERT INTO library_editions VALUES('grimmory','a:1','book','1','{}')")
	other := a.volumes.current
	state("Alice")
	if other != a.volumes.current {
		t.Fatal("a corrected favourite entered the shared cache")
	}
	exec("DELETE FROM library_editions")
	state("Alice")
	if a.volumes.current == other {
		t.Fatal("edition revision was ignored")
	}
	exec("DELETE FROM library WHERE book_id='a:1'")
	other = a.volumes.current
	state("Alice")
	if a.volumes.current != other {
		t.Fatal("a private favourite entered the cache")
	}
	state("Bob")
	if a.volumes.current == other {
		t.Fatal("deleted volume remained cached")
	}
}

func TestVolumeCacheColdStart(t *testing.T) {
	var c volumeCache
	var calls atomic.Int32
	p := new(volumeProjection)
	started := make(chan struct{})
	done := make(chan struct{})
	build := func() (*volumeProjection, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-done
		return p, nil
	}
	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			got, err := c.load(t.Context(), "same", build)
			if err != nil || got != p {
				t.Error("concurrent build", err)
			}
		})
	}
	<-started
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := c.load(ctx, "next", build)
	close(done)
	wg.Wait()
	if !errors.Is(err, context.Canceled) || calls.Load() != 1 {
		t.Fatal("wait not cancelled or duplicate builds", err, calls.Load())
	}
	sentinel := errors.New("read error")
	_, err = c.load(t.Context(), "next", func() (*volumeProjection, error) { return nil, sentinel })
	if !errors.Is(err, sentinel) {
		t.Fatal("missing error")
	}
	got, err := c.load(t.Context(), "next", build)
	if got != p || err != nil || calls.Load() != 2 {
		t.Fatal("cache poisoned on failure")
	}
}
