package core

import (
	"context"
	"html"
	"regexp"
	"strconv"
	"strings"
)

var artSubtitle = regexp.MustCompile(`\s+[-–—]\s+|:\s+`)

func artKeywords(book M) string {
	title := artSubtitle.Split(str(book, "title"), 2)[0]
	author := str(book, "author")
	if author == "Auteur inconnu" {
		author = ""
	}
	return limit(strings.TrimSpace(title+" "+author), 180)
}

// Never fetch image blobs, feed URLs or provider credentials to open the editor.
func (a *App) artworkForm(ctx context.Context, u user, id string) (M, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	if id == "" || len(id) > 2048 {
		return nil, invalid
	}
	book, err := a.book(ctx, id)
	if err != nil {
		return nil, err
	}
	rows, err := a.query(ctx, `SELECT c.title,c.author,c.description,g.hash,
 COALESCE(g.focus_x,70) AS x,COALESCE(g.focus_y,50) AS y,COALESCE(g.brightness,100) AS light
 FROM books b LEFT JOIN highlight_captions c ON c.book_id=b.id
 LEFT JOIN highlight_art g ON g.book_id=b.id AND g.origin='gallery'
 WHERE b.id=?`, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, missing
	}
	saved := rows[0]
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	p.WriteString(`<form data-form="uploadArt" data-id="` + html.EscapeString(id) + `">`)
	p.artCopy(book, saved)
	p.artRanges(saved)
	p.artSearch(artKeywords(book), str(a.config("highlightSearch"), "key") != "")
	p.WriteString(`<label class="field">` + p.label("Ou importer un fond panoramique") + `<input type="file" name="picture" accept="image/jpeg,image/png,image/webp"></label>`)
	p.note("JPEG, PNG ou WebP · 3 Mio maximum. Idéalement 2 000 × 650 px avec le sujet à droite.")
	p.check("textless", "Enregistrer ce fond. Je peux utiliser cette image sans texte, distincte de la couverture, sur l’accueil.", false)
	p.note("Ce fond sera utilisé quand le livre est à la une. Pour gérer le carrousel, ouvrez Paramètres → Accueil par défaut du serveur → À la une.")
	p.button("", "Enregistrer les modifications", "Check", "")
	if str(saved, "hash") != "" {
		p.button("removeArt", "Retirer le fond personnalisé", "Trash2", `data-id="`+html.EscapeString(id)+`"`)
	}
	p.WriteString("</form>")
	return M{"html": p.String(), "hash": str(saved, "hash")}, nil
}

func (p *panel) artCopy(book, saved M) {
	p.WriteString(`<div class="artPreview"><img alt=""><canvas hidden></canvas><div><small>`)
	p.glyph("Sparkles", 14)
	p.WriteString(" " + p.label("À LA UNE") + "</small><b></b><span></span></div></div>")
	p.check("mobile", "Aperçu sur téléphone", false)
	p.WriteString(`<small data-credit hidden>` + p.label("Fond automatique · ") + `<a target="_blank" rel="noopener noreferrer"></a></small><details class="artCopy"><summary>` + p.label("Texte à afficher à la une") + "</summary>")
	p.note("Laissez les champs vides pour utiliser la fiche d’origine. Ces textes sont visibles par tous sur l’accueil.")
	p.field("artTitle", "Titre", "text", str(saved, "title"), `maxlength="160" placeholder="`+html.EscapeString(str(book, "title"))+`"`)
	p.field("artAuthor", "Auteur", "text", str(saved, "author"), `maxlength="100" placeholder="`+html.EscapeString(str(book, "author"))+`"`)
	hint := limit(book["description"], 120)
	if hint == "" {
		hint = interfaceText(p.lang, "Courte présentation du livre")
	}
	p.WriteString(`<label class="field">` + p.label("Accroche") + `<textarea name="artDescription" rows="3" maxlength="500" placeholder="` + html.EscapeString(hint) + `">` + html.EscapeString(str(saved, "description")) + "</textarea></label></details>")
}

func (p *panel) artRanges(saved M) {
	p.WriteString(`<div class="artRanges">`)
	for _, v := range []struct{ name, label, key, bounds string }{
		{"focusX", "Gauche / droite", "x", `min="0" max="100"`},
		{"focusY", "Haut / bas", "y", `min="0" max="100"`},
		{"brightness", "Luminosité", "light", `min="50" max="120"`},
	} {
		p.field(v.name, v.label, "range", text(saved[v.key]), v.bounds)
	}
	p.WriteString("</div>")
	p.note("Le cadrage s’applique quand une partie de l’image dépasse le cadre.")
	p.choose("panorama", "Illustration", "current", formOption{"current", "Fond actuel"}, formOption{"rives", "Les rives au crépuscule"}, formOption{"brume", "Paris sous la pluie"}, formOption{"cimes", "La citadelle des cimes"})
}

func (p *panel) artSearch(query string, key bool) {
	p.WriteString(`<details class="artWeb" data-google="` + strconv.FormatBool(key) + `"><summary>`)
	p.glyph("Search", 16)
	p.WriteString(" " + p.label("Chercher une image sur le Web") + `</summary><div class="artFields">`)
	p.choose("artProvider", "Source", "openverse", formOption{"openverse", "Openverse · sans clé"}, formOption{"commons", "Wikimedia Commons · sans clé"}, formOption{"google", "Google Images"})
	p.WriteString(`<div class="artKeyHint" hidden><strong>` + p.label("Activer Google Images dans Lectivane") + "</strong><small>" + p.label("SerpApi est un service indépendant qui fournit les résultats de Google Images. Ajoutez votre ") + `<a href="https://serpapi.com/manage-api-key" target="_blank" rel="noopener noreferrer">` + p.label("clé SerpApi") + "</a>" + p.label(" dans Accueil par défaut du serveur → À la une → Source et fonds → Options avancées.") + "</small>")
	p.button("useOpenverse", "Chercher sans clé avec Openverse", "Search", "")
	p.WriteString("</div>")
	p.field("artQuery", "Mots-clés", "search", query, `maxlength="180" autocomplete="off"`)
	p.note("Essayez un lieu ou une scène du livre. Seuls les mots-clés sont transmis à la source. Vérifiez la licence sur le site d’origine avant de publier.")
	p.WriteString(`<div class="actions">`)
	p.primary("findArtwork", "Afficher les images", "Search", "")
	p.WriteString(`<a class="artSearch" target="_blank" rel="noopener noreferrer">` + p.label("Google Images dans un autre onglet") + " ")
	p.glyph("ExternalLink", 14)
	p.WriteString(`</a></div><small class="artStatus" role="status"></small><section class="artViewer" aria-label="` + p.label("Visionneuse de fonds") + `" hidden><div class="artStage"><canvas role="img" aria-label="` + p.label("Image sélectionnée") + `"></canvas>`)
	for _, nav := range []struct{ step, label, glyph string }{{"-1", "Image précédente", "ChevronLeft"}, {"1", "Image suivante", "ChevronRight"}} {
		p.WriteString(`<button type="button" data-action="stepArt" data-step="` + nav.step + `" aria-label="` + p.label(nav.label) + `">`)
		p.glyph(nav.glyph, 18)
		p.WriteString("</button>")
	}
	p.WriteString(`<span class="artIndex" aria-live="polite"></span></div><div class="artCaption"><a target="_blank" rel="noopener noreferrer"></a>`)
	p.primary("frameArt", "Ajuster ce fond", "SlidersHorizontal", "")
	p.WriteString(`</div></section><div class="artResults"></div></div></details>`)
}
