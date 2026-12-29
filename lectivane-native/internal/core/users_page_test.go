package core

import (
	"strings"
	"testing"
)

func TestUsersPageDirectoryScopes(t *testing.T) {
	a := communityApp(t)
	if err := a.exec(t.Context(), `INSERT OR REPLACE INTO recipients(user_id,address,device,automatic) VALUES(2,'private@example.invalid','secret@kindle.com',1),(4,'shared@example.invalid','device@kindle.com',0)`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Alice", "Lecteur"} {
		call(t, a, name, "forms/users", M{}, 403)
	}
	page := func(query M) M { return call(t, a, "Admin", "forms/users", query, 200) }
	first := page(M{})
	assertTaskOutput(t, str(first, "html"), "Importer des utilisateurs", "directorySearch", "directorySource", "manage-account", "!editUser", "!private@example.invalid", "!@kindle.com", "shared@example.invalid", "!userRights")
	if number(page(M{"query": "private@example.invalid"})["count"]) != 0 {
		t.Fatal("unmasked search")
	}
	version := str(first, "version")
	if version == "" || len(page(M{"version": version})) != 1 {
		t.Fatal("unmodified page")
	}
	smaller := page(M{"version": version, "query": "SHARED@example.invalid"})
	if number(smaller["count"]) != 1 || strings.Count(str(smaller, "html"), "data-user-source=") != 1 {
		t.Fatal("bad filter")
	}
	if err := a.exec(t.Context(), `UPDATE recipients SET address='different@example.invalid' WHERE user_id=4`); err != nil {
		t.Fatal(err)
	}
	assertTaskOutput(t, str(page(M{"version": version}), "html"), "different@example.invalid", "!shared@example.invalid")
	for _, body := range []M{{"page": -1}, {"page": 1.5}, {"query": strings.Repeat("x", 1025)}} {
		call(t, a, "Admin", "forms/users", body, 400)
	}
}

func TestDirectoryWindowSearchAndMarkup(t *testing.T) {
	rows := func() []M {
		list := make([]M, 103)
		for i := range list {
			row := M{"id": i + 1, "name": "Compte " + text(i)}
			if i >= 51 {
				row["libraryProvider"] = "kavita"
				row["origin"] = "Collection été"
			}
			list[i] = row
		}
		list[102]["name"] = "Élodie"
		list[0]["oidcManaged"] = int64(0)
		return list
	}
	p := panel{lang: "fr"}
	for _, c := range []struct {
		q, origin                          string
		page, first, size, total, selected int
	}{
		{"", "all", 0, 1, 50, 103, 0}, {"", "all", 1, 51, 50, 103, 1}, {"", "all", 999, 101, 3, 103, 2}, {"ete", "kavita", 1, 102, 2, 52, 1},
		{"elodie", "kavita", 0, 103, 1, 1, 0}, {"elodie", "local", 0, 0, 0, 0, 0}, {"", "oidc", 0, 1, 1, 1, 0}, {"inconnu", "all", 1, 0, 0, 0, 0},
	} {
		got, count, idx, _ := p.directoryWindow(rows(), c.origin, c.q, c.page)
		if len(got) != c.size || idx != c.selected || count != c.total || len(got) > 0 && number(got[0]["id"]) != int64(c.first) {
			t.Fatal(c, len(got), idx, count)
		}
	}
	row := M{"id": 4, "name": "<Alba>", "libraryProvider": "komga", "origin": "BD <famille>", "rules": `{"book":"deny","audio":"auto"}`, "address": "<lecteur>@example.org", "extensions": `["pdf","epub"]`}
	both := rows()[0]
	p.directoryTools(p.directorySources([]M{row, both}), "all", 2, 0, 1)
	p.directoryCard(row, false)
	p.directoryCard(both, true)
	assertTaskOutput(t, p.String(), "BD &lt;famille&gt; · 1", "!<famille>", "Compte importé · Komga", "&lt;lecteur&gt;@example.org", `data-provider-logo="komga"`, `aria-label="Gérer · &lt;Alba&gt;"`, "OpenID Connect · 1", "Livre · Bloqué", "Livre audio · Automatique", "PDF, EPUB", `data-user-source="local oidc"`)
}
