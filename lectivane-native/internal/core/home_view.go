package core

import (
	"sync"
)

// The built-in catalogue is immutable for the life of the binary. The
// discovery selection is personalized and must be versioned separately
// from the inventory. No reader data is retained on the server here.
var publicCatalogue = sync.OnceValue(func() []M {
	books := make([]M, len(defs.Catalogue))
	for i, b := range defs.Catalogue {
		books[i] = visible(b)
	}
	return books
})

var catalogueRevision = sync.OnceValue(func() string { return digest(encoded(publicCatalogue())) })
var feedTitles = map[string]string{"hcTrending": "Tendances", "hcRated": "Notes", "hcNew": "Nouveautés", "hcAudio": "Audio", "trending": "Tendances", "rated": "Notes", "sales": "Ventes", "audio": "Audio", "illustrated": "BD et mangas", "mdTop": "Mangas suivis", "jkTop": "Mangas populaires", "alTop": "Mangas en tendance"}

func addHomeView(root M, u user, lang, known string) {
	d := obj(root["discovery"])
	for _, value := range obj(d["sources"]) {
		row := obj(value)
		delete(row, "preferred")
		delete(row, "choices")
		if str(row, "label") != "" {
			row["label"] = interfaceText(lang, str(row, "label"))
		}
	}
	for key, value := range obj(d["status"]) {
		row := obj(value)
		if !yes(row["active"]) {
			delete(obj(d["status"]), key)
			continue
		}
		row["label"] = feedProviders[str(row, "provider")] + " · " + interfaceText(lang, feedTitles[key])
		delete(row, "provider")
	}
	version := digest(encoded([]any{u.ID, u.Admin, u.Role, lang, catalogueRevision(), d, root["highlights"]}))
	root["homeVersion"] = version
	if version == known {
		delete(root, "catalogue")
		delete(root, "discovery")
		delete(root, "highlights")
	}
}
