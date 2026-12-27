package core

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var importSubfolder = regexp.MustCompile(`^[\p{L}\d][\p{L}\p{M}\d _-]{0,79}$`)

// Destinations opt into each category separately, even for the same extension.
func importSettings(id string, b, c M) error {
	formats := mediaFormats(b["formats"])
	for _, k := range []string{"manga", "bd"} {
		if slices.Contains(stringsOf(b["formats"]), k) {
			formats = append(formats, k)
		}
	}
	c["formats"] = formats
	routes := M{}
	c["routes"] = routes
	for _, category := range formats {
		if category == "book" {
			continue
		}
		rule := obj(obj(b["routes"])[category])
		mode := str(rule, "mode")
		if mode == "" && category == "audio" {
			mode = "same"
		}
		switch mode {
		case "same":
			routes[category] = M{"mode": "same"}
		case "library":
			if c["mode"] != "upload" || !among(connector(id), "grimmory", "bookorbit") {
				return invalid
			}
			lib, path := limit(rule["libraryId"], 12), limit(rule["pathId"], 12)
			if yes(c["enabled"]) && (!numeric.MatchString(lib) || (connector(id) == "grimmory" || path != "") && !numeric.MatchString(path)) {
				return bad("Cliquez sur « Charger les bibliothèques » et choisissez une destination pour chaque type coché.")
			}
			routes[category] = M{"mode": mode, "libraryId": lib, "pathId": path, "pathLabel": limit(rule["pathLabel"], 500)}
		case "folder":
			name := strings.TrimSpace(str(rule, "folder"))
			if !importSubfolder.MatchString(name) || !filepath.IsLocal(name) || filepath.Base(name) != name {
				return bad("Indiquez un seul nom de dossier, sans chemin, par exemple Manga.")
			}
			if yes(c["enabled"]) && folder(id) == "" {
				return bad("Montez le dossier d’import de cette bibliothèque avant de choisir un sous-dossier.")
			}
			routes[category] = M{"mode": mode, "folder": name}
		default:
			return bad("Choisissez une destination pour chaque type de livre activé.")
		}
	}
	return nil
}

func importRoute(c M, target, category string) (M, error) {
	if category == "book" {
		return c, nil
	}
	rule := obj(obj(c["routes"])[category])
	switch str(rule, "mode") {
	case "same":
		return c, nil
	case "library":
		if !among(connector(target), "grimmory", "bookorbit") || c["mode"] != "upload" || !numeric.MatchString(str(rule, "libraryId")) || connector(target) == "grimmory" && !numeric.MatchString(str(rule, "pathId")) {
			return nil, invalid
		}
		return combine(c, M{"libraryId": rule["libraryId"], "pathId": rule["pathId"], "pathLabel": rule["pathLabel"]}), nil
	case "folder":
		name := str(rule, "folder")
		if !importSubfolder.MatchString(name) || !filepath.IsLocal(name) {
			return nil, invalid
		}
		if folder(target) == "" {
			return nil, errCopyFolderMissing
		}
		return combine(c, M{"mode": "folder", "subfolder": name}), nil
	case "":
		if category == "audio" {
			return c, nil
		}
	}
	return nil, bad("Aucune destination n’est définie pour ce type de livre.")
}
func importDir(target string, c M) string {
	base := folder(target)
	if base == "" || str(c, "subfolder") == "" {
		return base
	}
	return filepath.Join(base, str(c, "subfolder"))
}
func ensureImportDir(dir string) error {
	if err := os.Mkdir(dir, 0750); err != nil && !os.IsExist(err) {
		return err
	}
	if info, e := os.Lstat(dir); e != nil || !info.IsDir() {
		return bad("Dossier d’import inaccessible ou lien symbolique.")
	}
	return nil
}
