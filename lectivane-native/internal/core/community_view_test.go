package core

import (
	"strings"
	"testing"
)

const communityQuery = "state?forms=lazy&communityVersion="

func communityPageHTML(t *testing.T, a *App, who, tab string) string {
	t.Helper()
	root := call(t, a, who, communityQuery, nil, 200)
	page := str(obj(root["communityHTML"]), tab)
	if page == "" {
		t.Fatalf("missing page %s for %s", tab, who)
	}
	return page
}
func TestCommunityViewScopeAndReuse(t *testing.T) {
	a := communityApp(t)
	for _, who := range []string{"Local", "Lecteur"} {
		root := call(t, a, who, communityQuery, nil, 200)
		if root["communityHTML"] != nil || root["communityVersion"] != nil {
			t.Fatal(who)
		}
	}
	old := obj(call(t, a, "Admin", "state?forms=lazy", nil, 200)["community"])
	if len(asList(old["resources"])) != 2 {
		t.Fatal("compatibility")
	}
	brief := call(t, a, "Admin", communityQuery+"brief", nil, 200)
	if brief["communityHTML"] != nil || obj(brief["community"])["resources"] != nil || obj(brief["community"])["sponsors"] != nil {
		t.Fatal("inactive tab")
	}
	root := call(t, a, "Admin", communityQuery, nil, 200)
	version := str(root, "communityVersion")
	page := str(obj(root["communityHTML"]), "resources")
	if version == "" || strings.Count(page, "cm-delegate") != 2 || strings.Contains(page, "cm-resource") {
		t.Fatal(page)
	}
	same := call(t, a, "Admin", communityQuery+version, nil, 200)
	if same["communityHTML"] != nil || str(same, "communityVersion") != version {
		t.Fatal("unchanged")
	}
	manager := call(t, a, "Alice", communityQuery+version, nil, 200)
	page = str(obj(manager["communityHTML"]), "resources")
	if !strings.Contains(page, "Téléchargements centralisés") || strings.Contains(page, "cm-delegate") || strings.Contains(page, "Bob") || strings.Contains(page, "cm-resource") {
		t.Fatal(page)
	}
	call(t, a, "Admin", "community/resources", M{"action": "delegate", "manager": 2, "revision": 0}, 200)
	updated := call(t, a, "Admin", communityQuery+version, nil, 200)
	page = str(obj(updated["communityHTML"]), "resources")
	if !strings.Contains(page, "cm-limits") || strings.Contains(page, "cm-resource") || !strings.Contains(page, "Demandes du groupe") || !strings.Contains(page, "Volume total du groupe") {
		t.Fatal(page)
	}
	page = communityPageHTML(t, a, "Alice", "resources")
	if !strings.Contains(page, "cm-resource") || strings.Contains(page, "cm-limits") {
		t.Fatal(page)
	}
}

func TestCommunityResourceControls(t *testing.T) {
	photo := "photo-" + strings.Repeat("a", 64)
	admin := M{"id": 8, "name": "<groupe>", "avatar": photo}
	r := M{"id": 8, "state": "active", "requests": 5, "daily": 3, "volumeMB": 45, "bytes": 1,
		"torrent":  M{"url": "https://client.test", "client": "transmission", "retrieval": "folder", "password": "private"},
		"prowlarr": M{"url": "https://catalog.test", "key": "private"}}
	c := M{"owner": 1, "admins": []M{admin}, "resources": []M{r}, "sponsors": []M{{"id": 4, "name": "Lou", "manager": 8}}}
	show := func(id int64) string {
		r["commands"] = resourceCommands(id == 1, yes(r["delegated"]), str(r, "state"))
		return newCommunityView(M{"community": c}, user{ID: id}, "fr").resources()
	}
	for _, id := range []int64{1, 8} {
		h := show(id)
		if strings.Contains(h, ".test") || strings.Contains(h, "private") || !strings.Contains(h, "&lt;groupe&gt;") || !strings.Contains(h, "/api/avatars/"+photo) {
			t.Fatal(h)
		}
	}
	r["delegated"] = true
	admin["avatar"] = "holmes"
	owner, manager := show(1), show(8)
	for _, h := range []string{owner, manager} {
		if strings.Contains(h, "private") || !strings.Contains(h, "cmLocals") || !strings.Contains(h, "avatarPortrait") || !strings.Contains(h, `value="3" max="3"`) || !strings.Contains(h, `data-cm-logo="transmission"`) {
			t.Fatal(h)
		}
	}
	if !strings.Contains(owner, "cm-suspend") || strings.Contains(owner, "cm-resource") || !strings.Contains(manager, "cm-accept-reader") || strings.Contains(manager, "cm-suspend") {
		t.Fatal("actions")
	}
}
