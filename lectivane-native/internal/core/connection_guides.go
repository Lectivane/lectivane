package core

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
)

// The embedded catalogue contains public instructions only. No configuration
// values, addresses from the instance or user input enter this cache.
//
//go:embed connection_guides.json
var connectionGuideSource []byte

type libraryAdvice struct {
	Name        string `json:"name"`
	Docs        string `json:"docs"`
	Summary     string `json:"summary"`
	Catalogue   string `json:"catalogue"`
	Credentials string `json:"credentials"`
	Files       string `json:"files"`
	Receive     string `json:"receive,omitempty"`
	Directory   string `json:"directory,omitempty"`
}

type guidePart struct {
	Text string `json:"text"`
	Tag  string `json:"tag,omitempty"`
	URL  string `json:"url,omitempty"`
}

type serviceAdvice struct {
	Title string        `json:"title"`
	Open  bool          `json:"open,omitempty"`
	Steps [][]guidePart `json:"steps"`
}

type connectionGuides struct {
	Directory *serviceDirectory        `json:"directory,omitempty"`
	Libraries map[string]libraryAdvice `json:"libraries"`
	Services  map[string]serviceAdvice `json:"services"`
	Imports   map[string]serviceAdvice `json:"imports"`
}

func guideLink(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

func (g *serviceAdvice) translate(lang string) error {
	g.Title = interfaceText(lang, g.Title)
	for _, step := range g.Steps {
		for i, part := range step {
			if part.URL != "" && (!guideLink(part.URL) || part.Tag != "") {
				return fmt.Errorf("lien d’aide invalide dans %s", g.Title)
			}
			switch part.Tag {
			case "code":
				continue
			case "", "b":
				// Text on either side of an inline link retains its spacing.
				key := strings.TrimSpace(part.Text)
				if key != "" {
					step[i].Text = strings.Replace(part.Text, key, interfaceText(lang, key), 1)
				}
			default:
				return fmt.Errorf("balise d’aide inconnue dans %s", g.Title)
			}
		}
	}
	return nil
}

func buildConnectionGuides(lang string, manager bool) (json.RawMessage, error) {
	var guides connectionGuides
	if err := json.Unmarshal(connectionGuideSource, &guides); err != nil {
		return nil, err
	}
	for id, g := range guides.Libraries {
		g.Docs = strings.Replace(g.Docs, "{lang}", lang, 1)
		if !guideLink(g.Docs) {
			return nil, fmt.Errorf("documentation invalide pour %s", id)
		}
		g.Summary = interfaceText(lang, g.Summary)
		g.Catalogue = interfaceText(lang, g.Catalogue)
		g.Credentials = interfaceText(lang, g.Credentials)
		g.Files = interfaceText(lang, g.Files)
		g.Receive = interfaceText(lang, g.Receive)
		g.Directory = interfaceText(lang, g.Directory)
		guides.Libraries[id] = g
	}
	if manager {
		guides.Directory = nil
		for id := range guides.Services {
			switch id {
			case "prowlarr", "torrent", "transmission":
			default:
				delete(guides.Services, id)
			}
		}
	}
	if !manager {
		if err := guides.Directory.translate(lang); err != nil {
			return nil, err
		}
	}
	for _, group := range []map[string]serviceAdvice{guides.Services, guides.Imports} {
		for id, g := range group {
			if err := g.translate(lang); err != nil {
				return nil, err
			}
			group[id] = g
		}
	}
	return json.Marshal(guides)
}

type guideKey struct {
	lang    string
	manager bool
}

type guideBundle struct {
	version        string
	data           json.RawMessage
	compactVersion string
	compact        json.RawMessage
	guides         connectionGuides
}

// At most two immutable bundles per supported language. A change of role or
// interface language invalidates the client's version, even across sessions.
var guideBundles sync.Map

func guidesFor(u user, lang string) (guideBundle, error) {
	if !validInterfaceLanguage(lang) {
		lang = "fr"
	}
	key := guideKey{lang: lang, manager: u.Admin != 1}
	stored, ok := guideBundles.Load(key)
	if !ok {
		data, err := buildConnectionGuides(lang, key.manager)
		if err != nil {
			return guideBundle{}, err
		}
		var guides connectionGuides
		if err := json.Unmarshal(data, &guides); err != nil {
			return guideBundle{}, err
		}
		compact, err := json.Marshal(M{"directory": guides.Directory})
		if err != nil {
			return guideBundle{}, err
		}
		stored, _ = guideBundles.LoadOrStore(key, guideBundle{version: digest(string(data)), data: data,
			compactVersion: digest("inline:" + string(data)), compact: compact, guides: guides})
	}
	return stored.(guideBundle), nil
}

func addConnectionGuides(root M, u user, lang, known string, inline bool) error {
	if u.ID == 0 || u.Admin != 1 && u.Role != "manager" {
		return nil
	}
	bundle, err := guidesFor(u, lang)
	if err != nil {
		return err
	}
	if inline {
		bundle.version, bundle.data = bundle.compactVersion, bundle.compact
	}
	root["guideVersion"] = bundle.version
	if bundle.version != known {
		root["connectionGuides"] = bundle.data
	}
	return nil
}
