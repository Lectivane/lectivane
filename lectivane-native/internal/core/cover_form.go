package core

import "context"

// Render after releasing the cache lock. The preview and its confirmation
// share the exact same high-water mark, including during concurrent inserts.
func (a *App) coverControls(ctx context.Context, u user, b M) (M, error) {
	view := str(b, "view")
	switch view {
	case "":
		return a.coverSettings(ctx, u, b)
	case "result":
		if b["action"] != "clear" {
			return nil, invalid
		}
	case "settings", "confirm":
		if b["action"] != "preview" {
			return nil, invalid
		}
	default:
		return nil, invalid
	}
	data, err := a.coverSettings(ctx, u, b)
	if err != nil {
		return nil, err
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	p.WriteString(`<section class="coverCache">`)
	switch view {
	case "settings":
		p.coverRetention(data)
	case "confirm":
		p.coverConfirmation(data)
	case "result":
		p.coverResult(data)
	}
	p.WriteString("</section>")
	return M{"html": p.String()}, nil
}

func cacheValue(value any, size bool) string {
	attr := "data-cover-count"
	if size {
		attr = "data-file-bytes"
	}
	return "<span " + attr + `="` + text(number(value)) + `"></span>`
}

func (p *panel) cacheStat(label, value string) {
	p.WriteString("<div><dt>" + p.label(label) + "</dt><dd>" + value + "</dd></div>")
}

func (p *panel) cacheScope() {
	p.paragraph("Seules les jaquettes des sources de métadonnées sont concernées. Vos livres, leurs fiches et les bibliothèques connectées restent intacts.")
}

func (p *panel) coverRetention(s M) {
	p.paragraph("Quand un lecteur affiche une jaquette, Lectivane la conserve sur le serveur pour tous les lecteurs.")
	p.WriteString("<dl>")
	p.cacheStat("Jaquettes", cacheValue(s["count"], false))
	p.cacheStat("Images en cache", cacheValue(s["bytes"], true))
	p.cacheStat("Limite", cacheValue(s["limit"], true))
	p.WriteString(`</dl><form data-form="coverRetention">`)
	p.field("days", "Durée maximale de conservation (jours)", "number", str(s, "days"), `min="1" max="365" required aria-describedby="cacheDuration"`)
	p.WriteString(`<small id="cacheDuration">` + p.label("De 1 à 365 jours, 30 par défaut. Réduire la durée retire les images trop anciennes. Quand le cache est plein, les images consultées le moins récemment sont retirées en premier.") + "</small>")
	p.button("", "Enregistrer la durée", "Check", "")
	p.WriteString(`</form><div class="cacheManual"><h3>` + p.label("Nettoyage manuel") + "</h3>")
	p.cacheScope()
	if number(s["count"]) > 0 {
		p.button("coverPreview", "Voir le gain estimé", "HardDrive", "")
	} else {
		p.WriteString(`<small role="status">` + p.label("Aucune jaquette à nettoyer.") + "</small>")
	}
	p.WriteString("</div>")
}

func (p *panel) coverConfirmation(s M) {
	p.WriteString("<dl>")
	p.cacheStat("Jaquettes à retirer", cacheValue(s["count"], false))
	p.cacheStat("Gain estimé", cacheValue(s["bytes"], true))
	p.WriteString("</dl>")
	p.cacheScope()
	p.note("Le gain réel dépend de la taille du fichier de cache. Chaque jaquette sera récupérée à son prochain affichage.")
	p.WriteString(`<form data-form="coverClear"><input type="hidden" name="through" value="` + text(number(s["through"])) + `"><div class="cacheActions">`)
	p.button("coverCache", "Annuler", "", "autofocus")
	if number(s["count"]) > 0 {
		p.button("", "Vider le cache", "Trash2", "")
	}
	p.WriteString("</div></form>")
}

func (p *panel) coverResult(s M) {
	p.WriteString(`<h3 role="status">`)
	p.glyph("Check", 18)
	p.WriteString(p.label("Nettoyage terminé") + "</h3><dl>")
	p.cacheStat("Jaquettes retirées", cacheValue(s["removed"], false))
	p.cacheStat("Espace libéré sur disque", cacheValue(s["freed"], true))
	p.WriteString(`</dl><table><thead><tr><th></th><th scope="col">` + p.label("Avant") + `</th><th scope="col">` + p.label("Après") + "</th></tr></thead><tbody>")
	for _, row := range []formOption{{"count", "Jaquettes"}, {"disk", "Fichier de cache"}} {
		p.WriteString(`<tr><th scope="row">` + p.label(row.label) + "</th>")
		for _, when := range []string{"before", "after"} {
			p.WriteString("<td>" + cacheValue(obj(s[when])[row.value], row.value == "disk") + "</td>")
		}
		p.WriteString("</tr>")
	}
	p.WriteString("</tbody></table>")
	p.note("Le fichier conserve sa structure même lorsque le cache est vide.")
	p.WriteString(`<div class="cacheActions">`)
	p.primary("close", "Fermer", "Check", "autofocus")
	p.WriteString("</div>")
}
