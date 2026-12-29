package core

import (
	"strings"
	"testing"
)

func TestCommunityServerSummary(t *testing.T) {
	p := panel{lang: "fr"}
	s := M{"receive": true, "config": M{"enabled": true}, "destination": M{"decisions": M{"book": "ask", "bd": "auto", "manga": "off"}}}
	for mode, want := range map[string]string{
		"inherit": "Livres numériques · Me demander / Bandes dessinées · Automatique", "ask": "demande votre accord pour toutes les catégories activées", "auto": "active la copie automatique pour toutes les catégories activées", "off": "suspendus dans « Imports et accès »"} {
		hint := p.copySummary(s, mode)
		if !strings.Contains(hint, want) || strings.Contains(hint, "Mangas") || mode != "inherit" && strings.Contains(hint, "Bandes dessinées · Automatique") {
			t.Errorf("%s %s", mode, hint)
		}
	}
	delete(s, "destination")
	if !strings.Contains(p.copySummary(s, "off"), "Aucun import actif") {
		t.Fatal("empty rules")
	}
	delete(s, "config")
	if !strings.Contains(p.copySummary(s, "auto"), "Activez le partage") {
		t.Fatal("catalogue off")
	}
	s["receive"] = false
	if !strings.Contains(p.copySummary(s, "auto"), "Le propriétaire doit autoriser") {
		t.Fatal("disabled")
	}
}

func TestCommunityServerCards(t *testing.T) {
	s := M{"id": "kavita-0123456789ab", "label": "<Biblio>", "provider": "kavita", "manager": 2, "inventory": 1, "readers": 3, "approved": 1, "receive": true, "url": "https://example.test", "directoryServer": "https://private", "config": M{"enabled": true, "shareFiles": true}, "sync": M{"nextSync": 435}, "last": 321}
	c := M{"owner": 1, "admins": []M{{"id": 1}, {"id": 2, "name": "A&B", "used": 1, "quota": 2}},
		"servers": []M{s}, "applications": []M{{"id": "kavita", "name": "Kavita", "imports": true}}, "links": []M{{"server": s["id"]}}, "hasSuccessors": true, "handoffs": []M{{"recipient": 2, "label": "<Nom>", "server": s["id"]}}}
	root := M{"community": c, "services": []M{{"id": "grimmory", "group": "Bibliothèques", "name": "Principal", "config": M{"enabled": true}}}}
	show := func(id int64) string { return newCommunityView(root, user{ID: id}, "fr").libraries() }
	owner := show(1)
	for _, want := range []string{"Ressources communes", "cm-local", "Accès de mes lecteurs", "peerShares", "Partager mon catalogue avec un autre serveur Lectivane", "Principal", "cm-access", "Seul A&amp;B", "1</b> titre<", "3</b> lecteurs importés", "cm-sync"} {
		if !strings.Contains(owner, want) {
			t.Errorf("owner missing %q", want)
		}
	}
	for _, no := range []string{"cm-receive", "cm-config", "loadReaders", "cm-take", "<Biblio>", "cmMaintenance"} {
		if strings.Contains(owner, no) {
			t.Error(no)
		}
	}
	manager := show(2)
	for _, want := range []string{"cm-take", "cm-undo-transfer", "cmMaintenance", "cm-handoff", "cm-receive", "cm-config", "loadReaders", "Compte personnel lié", "Télécharger directement", `data-cm-date="435"`, `data-cm-date="321"`} {
		if !strings.Contains(manager, want) {
			t.Errorf("manager missing %q", want)
		}
	}
	if strings.Contains(manager, "cm-local") || strings.Contains(manager, "peerShares") || strings.Contains(manager, "Principal") || strings.Contains(manager, "https://private") || strings.Contains(show(3), "&lt;Biblio&gt;") {
		t.Fatal(manager)
	}
	s["sync"] = M{"syncing": true}
	if h := show(2); !strings.Contains(h, " disabled") || !strings.Contains(h, "Synchronisation…") {
		t.Fatal(h)
	}
	s["approved"] = 0
	if h := show(2); strings.Contains(h, "cm-config") || strings.Contains(h, "cm-sync") || !strings.Contains(h, "En attente de l’accord") {
		t.Fatal(h)
	}
	if !strings.Contains(show(1), "Vérifier la proposition") {
		t.Fatal("pending approval")
	}
}

func TestCommunityServerVisibilityHTTP(t *testing.T) {
	a := communityApp(t)
	registerMock(t, a, "Alice", mockReadingServer(t, "a").URL, "a", 2, true)
	if h := communityPageHTML(t, a, "Alice", "all"); strings.Contains(h, "cm-personal") || strings.Contains(h, "loadReaders") {
		t.Fatal("offline directory exposed")
	}
	a.cfg.Offline = false
	for _, who := range []string{"Admin", "Alice", "Bob"} {
		h := communityPageHTML(t, a, who, "all")
		for _, action := range []string{"cm-personal", "Lier mon compte personnel", "loadReaders"} {
			if strings.Contains(h, action) != (who == "Alice") {
				t.Errorf("directory action %q for %s", action, who)
			}
		}
		if strings.Contains(h, "cm-local") != (who == "Admin") || strings.Contains(h, "cm-config") != (who == "Alice") || strings.Contains(h, "cmMaintenance") != (who == "Alice") {
			t.Error(who)
		}
	}
}
