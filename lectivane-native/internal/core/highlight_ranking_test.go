package core

import (
	"database/sql"
	"testing"
)

func TestProfileFormatPermissions(t *testing.T) {
	a := testApp(t)
	set := func(kind string, status int) {
		call(t, a, "Alice", "profile", M{"theme": "dark", "color": "ocean", "language": "fr", "format": kind}, status)
	}
	rules := M{"book": "deny", "manga": "auto", "bd": "request", "audio": "deny"}
	call(t, a, "Admin", "policies/2", rules, 200)
	set("manga", 200)
	set("audio", 403)
	set("book", 403)
	if obj(call(t, a, "Alice", "state", nil, 200)["profile"])["format"] != "manga" {
		t.Fatal("préférence perdue")
	}
	set("bd", 200)
	rules["bd"] = "deny"
	call(t, a, "Admin", "policies/2", rules, 200)
	if obj(call(t, a, "Alice", "state", nil, 200)["profile"])["format"] != "all" {
		t.Fatal("format bloqué maintenu")
	}
	set("review", 400)
	set("all", 200)
}

func TestFeaturedPreferences(t *testing.T) {
	a := testApp(t)
	save := func(h M, code int) { call(t, a, "Admin", "discovery/defaults", M{"highlights": h}, code) }
	settings := func(name string) M { return obj(call(t, a, name, "state", nil, 200)["highlights"]) }
	if number(settings("Alice")["count"]) != 5 {
		t.Fatal("default limit")
	}
	for _, h := range []M{
		{"source": "local", "count": 0}, {"source": "local", "count": 25}, {"source": "local", "count": 1, "localIds": []string{"dune", "moby"}},
		{"source": "local", "localIds": []string{}}, {"source": "local", "localIds": []string{"dune", "dune"}}, {"source": "local", "localIds": []string{"unknown"}},
		{"source": "sales", "provider": "hardcover"}, {"source": "local", "mode": "manual"},
	} {
		save(h, 400)
	}
	save(M{"enabled": true, "source": "local", "count": 2, "localIds": []string{"dune", "moby"}}, 200)
	save(M{"enabled": false}, 200)
	if cfg := settings("Alice"); len(cfg) != 1 || cfg["enabled"] != false {
		t.Fatal(cfg)
	}
	if cfg := settings("Admin"); cfg["source"] != "local" || len(asList(cfg["localIds"])) != 2 {
		t.Fatal(cfg)
	}
	save(M{"enabled": true}, 200)
	if cfg := settings("Alice"); len(asList(cfg["localIds"])) != 2 || number(cfg["count"]) != 2 {
		t.Fatal(cfg)
	}
}

func TestLocalHighlightOrder(t *testing.T) {
	a := testApp(t)
	save := func(h M, status int) { call(t, a, "Admin", "discovery/defaults", M{"highlights": h}, status) }
	ids := []string{"moby", "austen", "dune", "nuits", "1984", "prince"}
	for _, shuffle := range []bool{false, true, false} {
		save(M{"source": "local", "localIds": ids, "shuffleLocal": shuffle}, 200)
		save(M{"source": "auto", "shuffleLocal": true}, 400)
		save(M{"source": "local", "shuffleLocal": "oui"}, 400)
		for _, who := range []string{"Admin", "Alice"} {
			cfg := obj(call(t, a, who, "state", nil, 200)["highlights"])
			if encoded(cfg["localIds"]) != encoded(ids) || number(cfg["count"]) != int64(len(ids)) || cfg["shuffleLocal"] != shuffle {
				t.Fatal("ordre ou nombre de titres perdu", who, cfg)
			}
		}
		save(M{"source": "auto", "count": 1}, 200)
		prefs := a.highlights(t.Context(), user{})
		if _, ok := prefs["shuffleLocal"]; ok || number(prefs["count"]) != 1 {
			t.Fatal(prefs)
		}
	}
}

func TestFeaturedRanking(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	if err := a.put(ctx, "applebooks", M{"enabled": true}); err != nil {
		t.Fatal(err)
	}
	chart := func(ids ...string) {
		items := []M{}
		for _, id := range ids {
			items = append(items, shape(M{"id": id, "title": "Titre " + id, "language": "fr", "formats": []string{"book"}}))
		}
		if err := a.write(ctx, func(tx *sql.Tx) error { return storeChart(tx, "sales", items) }); err != nil {
			t.Fatal(err)
		}
	}
	chart("apple:1", "apple:2")
	h := M{"source": "sales", "provider": "applebooks", "count": 1, "mode": "manual"}
	save := func() { call(t, a, "Admin", "discovery/defaults", M{"highlights": h}, 200) }
	check := func(id string) {
		list := asList(obj(call(t, a, "Alice", "state", nil, 200)["highlights"])["ranked"])
		if len(list) == 0 || str(obj(list[0]), "id") != id {
			t.Fatalf("classement %v attendu %s", list, id)
		}
	}
	call(t, a, "Alice", "highlights/ranking", h, 403)
	call(t, a, "Admin", "highlights/ranking", h, 200)
	save()
	check("apple:1")
	post := M{"id": "apple:1", "textOnly": true, "caption": M{"title": "Titre à la une", "author": "Autrice"}}
	call(t, a, "Admin", "highlights", post, 200)
	call(t, a, "Admin", "highlights", combine(post, M{"picture": []byte{1, 2}}), 400)
	chart("apple:2", "apple:3")
	save()
	check("apple:1")
	h["renew"] = true
	save()
	check("apple:2")
	h["mode"] = "daily"
	save()
	chart("apple:1", "apple:2")
	check("apple:1")
	b, e := a.book(ctx, "apple:1")
	if e != nil || b["title"] != "Titre apple:1" {
		t.Fatal("la notice a été écrasée")
	}
	current := obj(call(t, a, "Alice", "state", nil, 200)["highlights"])
	if !containsCaption(current, "Titre à la une") || len(asList(current["items"])) != 0 {
		t.Fatal(current)
	}
	if err := a.put(ctx, "applebooks", M{"enabled": false}); err != nil {
		t.Fatal(err)
	}
	current = obj(call(t, a, "Alice", "state", nil, 200)["highlights"])
	if len(asList(current["ranked"])) != 0 || current["rankProblem"] == nil {
		t.Fatal(current)
	}
}
func containsCaption(h M, title string) bool {
	for _, v := range asList(h["captions"]) {
		if str(obj(v), "title") == title {
			return true
		}
	}
	return false
}
