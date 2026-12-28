package core

import (
	"regexp"
	"strings"
	"testing"
)

func TestTorrentSetupLanguages(t *testing.T) {
	keys := regexp.MustCompile(`tr \.Lang "([^"]+)"`).FindAllStringSubmatch(torrentSetupHTML, -1)
	for lang, messages := range translations {
		for _, match := range keys {
			if messages[match[1]] == "" {
				t.Errorf("%s missing %s", lang, match[1])
			}
		}
		for _, client := range []string{"transmission", "qbittorrent"} {
			fields, err := torrentFields(lang, client, M{"username": "<test>", "prefix": "<folder>"}, true)
			if err != nil || !strings.Contains(fields, `value="password" selected`) || !strings.Contains(fields, "&lt;folder&gt;") || strings.Contains(fields, "<test>") {
				t.Errorf("unsafe fields %s %s: %v", lang, client, err)
			}
		}
	}
}

func TestTorrentSetup(t *testing.T) {
	a := communityApp(t)
	const op = "torrent/setup"
	call(t, a, "", op, nil, 401)
	for _, who := range []string{"Alice", "Bob", "Lecteur"} {
		call(t, a, who, op, nil, 403)
	}
	defaults := call(t, a, "Admin", op, nil, 200)
	if defaults["client"] != "qbittorrent" || !strings.Contains(str(defaults, "qbittorrent"), `name="tag" type="text" value="lectivane"`) || !strings.Contains(str(defaults, "qbittorrent"), `value="token" selected`) {
		t.Fatal("wrong default profile")
	}
	qb := M{"enabled": true, "url": "https://qb.invalid", "category": "BD <club>", "auth": "token", "token": random(), "retrieval": "api"}
	tx := M{"tag": "BD Club", "enabled": true, "client": "transmission", "url": "https://tx.invalid", "auth": "password", "password": random(), "username": "A & B", "retrieval": "folder"}
	for _, active := range []string{"qbittorrent", "transmission"} {
		first, second := qb, tx
		if active == "transmission" {
			first, second = second, first
		}
		if err := a.put(t.Context(), "torrent", first); err != nil {
			t.Fatal(err)
		}
		if err := a.put(t.Context(), "torrent_alt", second); err != nil {
			t.Fatal(err)
		}
		setup := call(t, a, "Admin", op, nil, 200)
		if setup["client"] != active || !yes(setup["enabled"]) || strings.Contains(encoded(setup), str(qb, "token")) || strings.Contains(encoded(setup), str(tx, "password")) {
			t.Fatal("secret or wrong active profile")
		}
		q, torrent := str(setup, "qbittorrent"), str(setup, "transmission")
		for _, key := range []string{`name="token"`, `name="category"`, `name="retrieval"`, "qb.invalid", "BD &lt;club&gt;"} {
			if !strings.Contains(q, key) || strings.Contains(torrent, key) {
				t.Fatal("misplaced qBittorrent field", key)
			}
		}
		for _, key := range []string{"tx.invalid", "A &amp; B", `name="tag" type="text" value="BD Club"`, "Dossier des téléchargements terminés dans Transmission"} {
			if !strings.Contains(torrent, key) || strings.Contains(q, key) {
				t.Fatal("misplaced Transmission field", key)
			}
		}
	}
}
