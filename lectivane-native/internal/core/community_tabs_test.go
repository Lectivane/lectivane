package core

import (
	"strings"
	"testing"
)

func TestCommunityIdentities(t *testing.T) {
	c := M{"owner": 1, "admins": []M{{"id": 1, "name": "A&B"}},
		"identities":   []M{{"id": "plex-x", "label": "<Plex>", "manager": 1}},
		"plexRequests": []M{{"source": "plex-x", "login": "<Nom>", "id": "a12b"}, {"source": "plex-y", "login": "private"}},
		"servers": []M{{"id": "kavita-1", "label": "Mon serveur", "manager": 1, "provider": "kavita", "approved": true, "directoryServer": "https://private"},
			{"provider": "calibreserver", "label": "private", "approved": true, "manager": 1},
			{"provider": "komga", "label": "private", "approved": true, "manager": 2}},
	}
	root := M{"community": c, "services": []M{{"group": "Bibliothèques", "id": "grimmory", "name": "Commun", "config": M{"url": "https://private"}}}}
	owner := newCommunityView(root, user{ID: 1}, "fr").identities()
	for _, want := range []string{"Votre accord est requis", "Autoriser ce serveur", "cm-plex-approve", "cm-plex-reject", "cm-plex-accept", `data-ticket="a12b"`, "loadReaders", "oidc", "Mon serveur", "Commun", "&lt;Nom&gt;", "A&amp;B"} {
		if !strings.Contains(owner, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(owner, "private") || strings.Contains(owner, "<Plex>") {
		t.Fatal(owner)
	}
	h := newCommunityView(root, user{ID: 2}, "fr").identities()
	if !strings.Contains(h, "En attente du propriétaire") || !strings.Contains(h, "Communauté → Connexions des lecteurs → Plex") || strings.Contains(h, "cm-plex-approve") || strings.Contains(h, "oidc") || strings.Contains(h, "Mon serveur") {
		t.Fatal(h)
	}
	c["identities"] = []M{{"id": "plex-x", "label": "Test", "manager": 2, "approved": true}}
	for _, lang := range []string{"fr", "en", "es", "it", "pt"} {
		html := newCommunityView(root, user{ID: 2}, lang).identities()
		if !strings.Contains(html, interfaceText(lang, "Choisir les lecteurs")) || !strings.Contains(html, "cm-plex-readers") || strings.Contains(html, "cm-plex-approve") || strings.Contains(newCommunityView(root, user{ID: 1}, lang).identities(), "cm-plex-readers") {
			t.Fatal("missing Plex onboarding", lang)
		}
	}
}

func TestCommunityDeliveriesAndEvents(t *testing.T) {
	c := M{"owner": 1, "events": []M{{"action": "<nom>", "name": "A&B", "happened": 12000, "internal": "private"}},
		"fileReviews": []M{{"origin": "kavita", "title": "<texte>", "author": "<auteur>", "state": "allowed", "expires": 456, "id": 2}, {"origin": "komga", "title": "Autre", "state": "pending", "id": 9}}}
	v := newCommunityView(M{"community": c}, user{ID: 1}, "fr")
	if !strings.Contains(v.deliveries(), "Aucune destination active") {
		t.Fatal("missing destination")
	}
	c["reception"] = []M{{"mode": "ask", "label": "<ma bibliothèque>", "id": "kavita-0123456789ab", "notify": true, "ownOnly": true}}
	h := v.deliveries()
	for _, want := range []string{"cm-reception", "Me demander", "Notifications activées", "Uniquement mes demandes", `data-cm-logo="kavita"`, `data-ticket="2"`, `data-ticket="9"`, "Retirer l’accès", "Accès demandé", `data-cm-date="456"`} {
		if !strings.Contains(h, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(h, "<texte>") || strings.Contains(h, "<auteur>") || strings.Contains(h, "<ma bibliothèque>") {
		t.Fatal(h)
	}
	log := v.journal()
	if strings.Contains(log, "private") || !strings.Contains(log, "A&amp;B") || !strings.Contains(log, "&lt;nom&gt;") || !strings.Contains(log, `data-cm-date="12000"`) {
		t.Fatal(log)
	}
}
