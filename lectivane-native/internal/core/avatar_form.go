package core

import (
	"html"
	"strings"
	"unicode"
)

// The order matches the two 3 by 3 sheets used in the directory.
var avatarPortraits = []formOption{
	{"alice", "Alice"},
	{"rabbit", "Le Lapin blanc"},
	{"monte", "Edmond Dantès"},
	{"nemo", "Capitaine Nemo"},
	{"elizabeth", "Elizabeth Bennet"},
	{"holmes", "Sherlock Holmes"},
	{"ahab", "Capitaine Achab"},
	{"esmeralda", "Esmeralda"},
	{"dracula", "Dracula"},
	{"dorian", "Dorian Gray"},
	{"prince", "Le Petit Prince"},
	{"scheherazade", "Shéhérazade"},
	{"dartagnan", "D’Artagnan"},
	{"bagheera", "Bagheera"},
	{"anne", "Anne Shirley"},
	{"mermaid", "La Petite Sirène"},
	{"quixote", "Don Quichotte"},
	{"lupin", "Arsène Lupin"},
}

// Display only the sheets shipped with this build. Restored accounts
// can still reference an ID absent from the distribution.
var visiblePortraits = avatarPortraits[:9]
var avatarColors = []formOption{{"sunset", "Soleil couchant"}, {"ocean", "Océan"}, {"forest", "Forêt"}, {"violet", "Lavande"}, {"berry", "Framboise"}}

func portraitIndex(key string) int {
	for i, art := range avatarPortraits {
		if art.value == key {
			return i
		}
	}
	return -1
}

func validPhotoKey(key string) bool {
	token, ok := strings.CutPrefix(key, "photo-")
	return ok && len(token) == 64 && strings.Trim(token, "0123456789abcdef") == ""
}

func (p *panel) avatar(name, color, key string) {
	if validPhotoKey(key) {
		p.WriteString(`<span class="avatar avatarImage" aria-hidden="true"><img src="/api/avatars/` + key + `" alt="" loading="lazy"></span>`)
		return
	}
	if i := portraitIndex(key); i >= 0 && i < len(visiblePortraits) {
		p.WriteString(`<span class="avatar avatarPortrait" data-sheet="` + text(i/9+1) + `" aria-hidden="true" style="background-position:` + text(i%3*50) + "% " + text(i%9/3*50) + `%"></span>`)
		return
	}
	var initials strings.Builder
	for i, word := range strings.FieldsFunc(name, func(c rune) bool { return unicode.IsSpace(c) || strings.ContainsRune("._-", c) }) {
		if i == 2 {
			break
		}
		for _, r := range word {
			initials.WriteRune(r)
			break
		}
	}
	p.WriteString(`<span class="avatar tone-` + html.EscapeString(first(color, "sunset")) + `">` + html.EscapeString(strings.ToUpper(initials.String())) + "</span>")
}

func (p *panel) avatarRadio(key string, item formOption, selected string) {
	p.WriteString(`<input type="radio" name="` + key + `" value="` + item.value + `" aria-label="` + p.label(item.label) + `"`)
	if item.value == selected {
		p.WriteString(" checked")
	}
	p.WriteString(">")
}

func (p *panel) avatarPicker(prefs profile) {
	mode, saved := "initials", ""
	index := portraitIndex(prefs.Avatar)
	if index >= len(visiblePortraits) {
		index = -1
	}
	if validPhotoKey(prefs.Avatar) {
		mode, saved = "photo", prefs.Avatar
	} else if index >= 0 {
		mode = "classic"
	}
	art := avatarPortraits[max(0, index)]
	p.WriteString(`<fieldset class="avatarPicker" data-saved="` + saved + `"><legend>` + p.label("Avatar") + `</legend><div class="avatarModes">`)
	for _, choice := range []formOption{{"initials", "Initiales"}, {"classic", "Portraits"}, {"photo", "Ma photo"}} {
		p.WriteString("<label>")
		p.avatarRadio("avatarMode", choice, mode)
		p.WriteString("<span>" + p.label(choice.label) + "</span></label>")
	}
	p.WriteString("</div>")
	group := func(class, id, label string) {
		p.WriteString(`<fieldset class="` + class + `" data-mode="` + id + `"`)
		if mode != id {
			p.WriteString(" hidden disabled")
		}
		p.WriteString("><legend>" + p.label(label) + "</legend>")
	}
	group("palette", "initials", "Couleur de l’avatar")
	for _, color := range avatarColors {
		p.WriteString(`<label class="tone-` + color.value + `" title="` + p.label(color.label) + `">`)
		p.avatarRadio("color", color, first(prefs.Color, "sunset"))
		p.WriteString("<span>")
		p.glyph("Check", 18)
		p.WriteString("</span></label>")
	}
	p.WriteString("</fieldset>")
	group("portraitGrid", "classic", "Choisir un personnage")
	for _, option := range visiblePortraits {
		p.WriteString(`<label title="` + p.label(option.label) + `">`)
		p.avatarRadio("portrait", option, art.value)
		p.avatar("", "", option.value)
		p.WriteString("</label>")
	}
	p.WriteString(`<small aria-live="polite">` + p.label(art.label) + "</small></fieldset>")
	group("avatarUpload", "photo", "Photo de profil")
	p.WriteString(`<input type="file" accept="image/jpeg,image/png,image/webp" aria-label="` + p.label("Choisir une photo") + `" aria-describedby="photoHint"`)
	if saved == "" {
		p.WriteString(" required")
	}
	p.WriteString(`><small id="photoHint">` + p.label("JPEG, PNG ou WebP, 8 Mo maximum. Seule la vignette recadrée au centre est enregistrée. Elle est visible par les personnes qui gèrent votre compte.") + `</small><small role="status"></small></fieldset>`)
	if saved != "" {
		p.WriteString(`<small data-remove-photo hidden>` + p.label("Enregistrer ce choix supprimera votre photo de profil.") + "</small>")
	}
	p.WriteString("</fieldset>")
}
