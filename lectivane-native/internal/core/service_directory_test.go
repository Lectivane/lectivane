package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestConnectionGuideDirectory(t *testing.T) {
	for _, lang := range []string{"fr", "en", "es", "it", "pt"} {
		for _, manager := range []bool{false, true} {
			raw, err := buildConnectionGuides(lang, manager)
			if err != nil {
				t.Fatal(err)
			}
			var guides connectionGuides
			if err = json.Unmarshal(raw, &guides); err != nil {
				t.Fatal(err)
			}
			d := guides.Directory
			if manager {
				if d != nil || strings.Contains(string(raw), "serviceTab") || strings.Contains(string(raw), "peerShares") {
					t.Error("owner shortcuts sent to a manager")
				}
				continue
			}
			if d == nil || len(d.Categories) != 7 || len(d.Links) != 7 || !strings.Contains(string(raw), "peerShares") || len(d.Purpose) < len(defs.Services) {
				t.Fatal(lang, "incomplete service directory")
			}
			if d.Categories[0].ID != "all" || d.Roles["libraries"] != interfaceText(lang, "Bibliothèque") || d.Keywords["imports"] == "" {
				t.Error(lang, "missing localized search terms")
			}
		}
	}
}

func TestConnectionGuideRejectsInvalidIndex(t *testing.T) {
	for _, change := range []func(d *serviceDirectory){
		func(d *serviceDirectory) { d.Links[0].Action = "unknown" },
		func(d *serviceDirectory) { d.Links[0].Tabs = []string{"all", "unknown"} },
		func(d *serviceDirectory) { d.Categories = append(d.Categories, d.Categories[0]) },
		func(d *serviceDirectory) { delete(d.Purpose, "kavita") },
		func(d *serviceDirectory) { d.Links[3].ID = "unknown" },
	} {
		var g connectionGuides
		if err := json.Unmarshal(connectionGuideSource, &g); err != nil {
			t.Fatal(err)
		}
		change(g.Directory)
		if err := g.Directory.translate("fr"); err == nil {
			t.Error("invalid service index accepted")
		}
	}
}
