package core

import (
	"fmt"
	"testing"
)

func TestAliasesAndTranslatedVolumes(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	if e := a.put(ctx, "hardcover", M{"enabled": true, "key": "sample"}); e != nil {
		t.Fatal(e)
	}
	name := "Le Fou et l'Assassin"
	alias := "3e époque - Cycle du Fou et de l'Assassin"
	titles := []string{name, "La fille de l'assassin", "En quête de vengeance", "Le retour de l'assassin", "Sur les rives de l'art", "Le destin de l'assassin"}
	raw := []string{name, "La Fille de l’Assassin", "L'assassin royal - Le Fou et l'Assassin [016] – En quête de vengeance", "Le Retour de l'Assassin", "Le Fou et l'Assassin (Tome 5) - Sur les Rives de l'Art (French Edition)", "Le Fou et l'Assassin (Tome 6 ) - Le Destin de l'Assassin"}
	groups := []string{"", "", "L'assassin royal - Le Fou et l'Assassin", alias, name, name}
	positions := []string{"", "", "16", "4", "5", "6"}
	volumes := M{}
	for i, title := range titles {
		p := text(i + 1)
		id := "g:" + p
		b := shape(M{"id": id, "title": raw[i], "author": "Robin Hobb", "seriesName": groups[i], "seriesNumber": positions[i], "formats": []string{"book"}})
		if e := a.saveBooks(ctx, []M{b}); e != nil {
			t.Fatal(e)
		}
		if e := a.exec(ctx, "INSERT INTO library VALUES('grimmory',?,'book')", id); e != nil {
			t.Fatal(e)
		}
		volumes[p] = M{"book": shape(M{"id": "hc:" + p, "title": title, "author": "Hobb, Robin", "seriesName": name, "seriesNumber": p, "formats": []string{"book"}})}
	}
	id := collectionID(name)
	shelves, e := a.seriesSnapshot(ctx, 2, id)
	if e != nil {
		t.Fatal(e)
	}
	s := shelves[id]
	if s == nil || s.numbered["4"] == nil {
		t.Fatal("cycle")
	}
	entry := func(p int, series int) M {
		return M{"position": p, "series": M{"id": series, "author": M{"name": "Robin Hobb"}}}
	}
	found := M{"localized": []M{{"title": titles[3], "book": M{"book_series": []M{entry(17, 10), entry(4, 11)}}}, {"title": titles[4], "book": M{"book_series": []M{entry(18, 10), entry(5, 11)}}}}}
	if match, _ := identifySeries(s, s.seed(), found); match != "11" {
		t.Fatal(match)
	}
	if e = a.exec(ctx, "INSERT INTO series_metadata VALUES(?,?,?,?,?,?,?)", id, "fr", s.identity(), encoded(M{"through": 6, "complete": true, "volumes": volumes}), now(), now()+day, "matched"); e != nil {
		t.Fatal(e)
	}
	shelves, e = a.seriesSnapshot(ctx, 2, "")
	if e != nil || len(shelves) != 1 {
		t.Fatal(e, len(shelves))
	}
	for n := 1; n <= 6; n++ {
		v := shelves[id].slot(text(n))
		if !v.owned["book"] || v.owned["audio"] || obj(v.copies["book"])["id"] != "g:"+text(n) {
			t.Error(n, v)
		}
	}
	rs := call(t, a, "Alice", "series/request", M{"id": id, "format": "book", "numbers": []int{1, 2, 3, 4, 5, 6}}, 200)
	if number(rs["skipped"]) != 6 {
		t.Error(rs)
	}
	provisional := shape(M{"id": "old:1", "title": alias + " — Tome 1", "author": "Robin Hobb", "seriesName": alias, "seriesNumber": "1", "provisional": true})
	if e = a.saveBooks(ctx, []M{provisional}); e != nil {
		t.Fatal(e)
	}
	call(t, a, "Alice", "requests", M{"id": "old:1", "format": "book"}, 409)
}
func TestAliasResolutionGuards(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	for i, rec := range [][4]string{{"Paolini, Christopher", "L’Héritage", "1", "Eragon"}, {"Christopher Paolini", "Héritage", "4", "L'Héritage"}, {"Christopher Paolini", "Eragon", "5", "Eragon T5 : Murtagh"}, {"Autre Auteur", "Le cycle de l'Héritage", "1", "Autre récit"}, {"Christopher Paolini", "Cycle de la Mer", "1", "Un"}, {"Christopher Paolini", "La Mer", "1", "Deux"}} {
		id := fmt.Sprintf("g:%d", i)
		if e := a.saveBooks(ctx, []M{shape(M{"id": id, "author": rec[0], "seriesName": rec[1], "seriesNumber": rec[2], "title": rec[3]})}); e != nil {
			t.Fatal(e)
		}
		if e := a.exec(ctx, "INSERT INTO library VALUES('grimmory',?,'book')", id); e != nil {
			t.Fatal(e)
		}
	}
	list, e := a.seriesSnapshot(ctx, 2, "")
	if e != nil || len(list) != 4 || len(list[collectionID("L'Héritage")].numbered) != 3 {
		t.Fatal(e, len(list))
	}
	call(t, a, "Admin", "series/merge", M{"source": collectionID("Eragon"), "target": collectionID("L'Héritage"), "remove": true}, 200)
	if split, e := a.seriesSnapshot(ctx, 2, ""); e != nil || len(split) != 5 || !split[collectionID("Eragon")].separate {
		t.Fatal("split", e)
	}
	call(t, a, "Admin", "series/merge", M{"source": collectionID("Eragon"), "resume": true}, 200)
	if again, e := a.seriesSnapshot(ctx, 2, ""); e != nil || len(again) != 4 {
		t.Fatal("resume", e)
	}
}
func TestManualSeriesMergeAndUndo(t *testing.T) {
	a := testApp(t)
	id := createTestSeries(t, a)
	call(t, a, "Admin", "series", M{"name": "Le large", "author": "A. Test", "title": "Le voyage", "number": "17"}, 200)
	src := collectionID("Le large")
	b := M{"target": id, "source": src, "shift": -13}
	call(t, a, "Alice", "series/merge", b, 403)
	call(t, a, "Admin", "series/merge", combine(b, M{"shift": -14}), 409)
	call(t, a, "Admin", "series/merge", b, 200)
	list, e := a.seriesSnapshot(t.Context(), 2, "")
	if e != nil || len(list) != 1 || list[id].slot("4").book["title"] != "Le voyage" {
		t.Fatal(e)
	}
	call(t, a, "Admin", "series/merge", combine(b, M{"remove": true}), 200)
	list, e = a.seriesSnapshot(t.Context(), 2, "")
	if e != nil || len(list) != 2 || list[src].slot("17").book["title"] != "Le voyage" {
		t.Fatal(e)
	}
}
