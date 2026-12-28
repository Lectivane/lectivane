package core

import (
	"slices"
	"strings"
)

// Fingerprint the redacted projection only. Never key the client cache by
// secret configuration or share a rendered payload between users.
func addConnectorView(root M, u user, lang, known string) {
	services, ok := root["services"].([]M)
	if !ok || u.ID == 0 || u.Admin != 1 {
		return
	}
	destinations, _ := root["destinations"].([]M)
	rows := make([]M, 0, len(destinations))
	for _, d := range destinations {
		rows = append(rows, destinationSummary(d, lang))
	}
	root["destinations"] = rows
	version := digest(encoded([]any{u.ID, lang, services, rows}))
	root["connectorVersion"] = version
	if version == known {
		delete(root, "services")
		delete(root, "destinations")
	}
}

func destinationKinds(id string) []string {
	switch id {
	case "audiobookshelf":
		return []string{"audio"}
	case "komga", "kavita":
		return []string{"book", "manga", "bd"}
	default:
		return []string{"book", "manga", "bd", "audio"}
	}
}

var destinationHints = map[string]string{
	"jellyfin":       "Copier les livres dans un dossier surveillé par Jellyfin.",
	"audiobookshelf": "Copier les livres audio dans un dossier surveillé par Audiobookshelf.",
	"calibre":        "Ajouter les livres dans Calibre-Web ou dans le dossier de Calibre-Web Automated.",
	"grimmory":       "Envoyer les fichiers à une bibliothèque Grimmory ou dans Bookdrop.",
	"bookorbit":      "Envoyer des livres avec une clé API BookOrbit ou les déposer dans Library Dock.",
	"kavita":         "Déposer vos EPUB, PDF et BD dans un sous-dossier de la bibliothèque Kavita.",
	"komga":          "Déposer vos EPUB, PDF et BD dans un sous-dossier de la bibliothèque Komga.",
}

func destinationMode(id, mode, lang string) string {
	var label string
	switch id {
	case "grimmory":
		label = "API de la bibliothèque Grimmory"
		if mode == "folder" {
			label = "Dossier Bookdrop (validation dans Grimmory)"
		}
	case "calibre":
		label = "Envoi direct à Calibre-Web"
		if mode == "folder" {
			label = "Dossier de Calibre-Web Automated"
		}
	case "bookorbit":
		label = "API de BookOrbit"
		if mode == "folder" {
			label = "Dossier Library Dock"
		}
	default:
		return interfaceText(lang, "Dossier surveillé par ") + libraryName(id, nil)
	}
	return interfaceText(lang, label)
}

// Return only visible labels. Internal path identifiers, unselected routes
// and the full configuration stay in the separately authorized editor.
func destinationSummary(d M, lang string) M {
	id := str(d, "id")
	enabled := yes(d["enabled"])
	formats := stringsOf(d["formats"])
	labels := map[string]string{"book": "Livre", "manga": "Manga", "bd": "Bande dessinée", "audio": "Livre audio"}
	kinds := destinationKinds(id)
	paths := map[string]string{}
	for _, kind := range kinds {
		if slices.Contains(formats, kind) {
			paths[kind] = routeLabel(d, kind, lang)
		}
	}
	detail := interfaceText(lang, destinationHints[id])
	if enabled {
		parts := []string{destinationMode(id, str(d, "mode"), lang)}
		for _, kind := range formats {
			if slices.Contains(kinds, kind) {
				parts = append(parts, interfaceText(lang, labels[kind]))
			}
		}
		detail = strings.Join(parts, " · ")
	}
	return M{"id": id, "enabled": enabled, "kinds": kinds, "paths": paths, "detail": detail}
}

func routeLabel(d M, kind, lang string) string {
	route := obj(obj(d["routes"])[kind])
	switch str(route, "mode") {
	case "folder":
		return first(str(route, "folder"), interfaceText(lang, "Volume à configurer"))
	case "library":
		if path := str(route, "pathLabel"); path != "" {
			return path
		}
		if id := str(route, "libraryId"); id != "" {
			return interfaceText(lang, "Bibliothèque ") + id
		}
		return interfaceText(lang, "Destination à choisir")
	}
	key := "pathLabel"
	if d["mode"] == "folder" {
		key = "folder"
	}
	return first(str(d, key), interfaceText(lang, "Par défaut"))
}
