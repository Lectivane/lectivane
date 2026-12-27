package core

import (
	"slices"
	"testing"
)

func TestRecentDiscoveryPreferences(t *testing.T) {
	a := communityApp(t)
	ctx := t.Context()
	const second = "grimmory-123456abcdef"
	for _, k := range []string{"grimmory", "kavita", second} {
		if err := a.put(ctx, k, M{"enabled": true, "url": "https://example.invalid"}); err != nil {
			t.Fatal(err)
		}
	}
	get := func(who string) M { return obj(call(t, a, who, "state", nil, 200)["discovery"]) }
	legacy := slices.Clone(defs.Layout[1:])
	legacy[0], legacy[1] = legacy[1], legacy[0]
	if e := a.exec(ctx, "INSERT OR REPLACE INTO discovery_layouts VALUES(0,?)", encoded(legacy)); e != nil {
		t.Fatal(e)
	}
	d := get("Lecteur")
	layout := asList(d["layout"])
	if len(layout) != len(defs.Layout) || obj(layout[0])["id"] != "new" || obj(layout[1])["id"] != "recent" || obj(layout[2])["id"] != "trending" {
		t.Fatal(layout)
	}
	if !slices.Contains(stringsOf(d["recentOrigins"]), second) {
		t.Fatal(d["recentOrigins"])
	}
	row := obj(layout[1])
	row["libraries"] = []string{second, "kavita"}
	call(t, a, "Admin", "discovery/defaults", M{"layout": layout}, 200)
	d = get("Lecteur")
	if got := obj(asList(d["defaults"])[1]); !slices.Equal(stringsOf(got["libraries"]), []string{second, "kavita"}) {
		t.Fatal(got)
	}
	if obj(asList(d["layout"])[1])["libraries"] != nil {
		t.Fatal("the default must remain inherited")
	}
	row["libraries"] = []string{}
	call(t, a, "Lecteur", "discovery/preferences", M{"layout": layout}, 200)
	if got := obj(asList(get("Lecteur")["layout"])[1]); got["libraries"] == nil || len(asList(got["libraries"])) != 0 {
		t.Fatal("separate all-libraries preference", got)
	}
	for _, bad := range []any{[]string{"personal:1"}, []string{"email"}, []string{"grimmory", "grimmory"}, "kavita", []any{42}} {
		row["libraries"] = bad
		call(t, a, "Lecteur", "discovery/preferences", M{"layout": layout}, 400)
	}
	if guest := get(""); len(asList(guest["recentOrigins"])) > 0 || len(asList(guest["defaults"])) != len(legacy) || len(asList(guest["layout"])) != len(legacy) {
		t.Fatal("private layout exposed")
	}
	call(t, a, "Lecteur", "discovery/preferences", M{"layout": legacy}, 200)
	if len(asList(get("Lecteur")["layout"])) != len(defs.Layout) {
		t.Fatal("legacy reader preferences")
	}
}
