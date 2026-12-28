package core

import (
	"fmt"
	"slices"
)

// Only instance owners get the service search index. This immutable part of
// the directory is translated once per language and versioned with the help.
type serviceDirectory struct {
	Purpose    map[string]string `json:"purpose"`
	Roles      map[string]string `json:"roles"`
	Hints      map[string]string `json:"hints"`
	Keywords   map[string]string `json:"keywords"`
	Categories []serviceCategory `json:"categories"`
	Links      []serviceShortcut `json:"links"`
}

type serviceCategory struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Glyph string `json:"glyph"`
}

type serviceShortcut struct {
	Action string   `json:"action"`
	ID     string   `json:"id,omitempty"`
	Tabs   []string `json:"tabs"`
	Glyph  string   `json:"glyph"`
	Name   string   `json:"name"`
	Info   string   `json:"info"`
	Terms  string   `json:"terms"`
}

func (d *serviceDirectory) translate(lang string) error {
	if d == nil {
		return fmt.Errorf("annuaire des services absent")
	}
	groups := map[string]bool{}
	for i, group := range d.Categories {
		if group.ID == "" || group.Title == "" || group.Glyph == "" || groups[group.ID] || group.ID != "all" && (d.Roles[group.ID] == "" || d.Hints[group.ID] == "") {
			return fmt.Errorf("rubrique de service incomplète ou dupliquée %q", group.ID)
		}
		groups[group.ID] = true
		d.Categories[i].Title = interfaceText(lang, group.Title)
	}
	for _, svc := range defs.Services {
		id := str(svc, "id")
		if d.Purpose[id] == "" {
			return fmt.Errorf("description manquante pour %s", id)
		}
		for _, group := range serviceSections(svc) {
			if !groups[group] {
				return fmt.Errorf("rubrique inconnue pour %s", id)
			}
		}
	}
	for _, dictionary := range []map[string]string{d.Purpose, d.Roles, d.Hints, d.Keywords} {
		for id, source := range dictionary {
			dictionary[id] = interfaceText(lang, source)
		}
	}
	actions := map[string]bool{}
	for i, link := range d.Links {
		if actions[link.Action] || !among(link.Action, "coverCache", "mcp", "simulate", "serviceTab", "importReaders", "smtp", "peerShares") || link.Name == "" || link.Glyph == "" || !slices.Contains(link.Tabs, "all") {
			return fmt.Errorf("raccourci de service invalide %q", link.Action)
		}
		actions[link.Action] = true
		if link.Action == "serviceTab" && !groups[link.ID] {
			return fmt.Errorf("destination inconnue %q", link.ID)
		}
		for _, tab := range link.Tabs {
			if !groups[tab] {
				return fmt.Errorf("rubrique de raccourci inconnue %q", tab)
			}
		}
		d.Links[i].Name = interfaceText(lang, link.Name)
		d.Links[i].Info = interfaceText(lang, link.Info)
		d.Links[i].Terms = interfaceText(lang, link.Terms)
	}
	return nil
}
