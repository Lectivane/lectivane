package core

import "strings"

// Build choices from the effective permissions of the current reader. A manga
// travels as a book, even when ordinary novels are forbidden. The file browser
// and the manual request therefore have different lists of formats.
func requestPolicyView(rules M, manual bool, lang string) M {
	tr := func(label string) string { return interfaceText(lang, label) }
	modes := M{"review": permission(rules, "review")}
	formats := []string{}
	scopes := [][2]string{}
	var summary []string
	for _, item := range [][2]string{{"book", "Livre"}, {"audio", "Livre audio"}, {"manga", "Manga"}, {"bd", "BD"}} {
		kind := item[0]
		mode := displayPermission(rules, kind, manual)
		modes[kind] = mode
		label := "Approbation manuelle"
		switch mode {
		case "auto":
			label = "Approbation automatique"
		case "deny":
			label = "Demandes bloquées"
		}
		summary = append(summary, tr(item[1])+" · "+strings.ToLower(tr(label)))
	}
	if anyPrintAllowed(rules) {
		formats = append(formats, "book")
	}
	if modes["audio"] != "deny" {
		formats = append(formats, "audio")
	}
	if !manual {
		if modes["book"] != "deny" {
			scopes = append(scopes, [2]string{"books", tr("Livres")})
		}
		if modes["audio"] != "deny" {
			scopes = append(scopes, [2]string{"audio", tr("Livres audio")})
		}
		manga, bd := modes["manga"] != "deny", modes["bd"] != "deny"
		switch {
		case manga && bd:
			scopes = append(scopes, [2]string{"comics", tr("Mangas et BD")})
		case manga:
			scopes = append(scopes, [2]string{"comics", tr("Mangas")})
		case bd:
			scopes = append(scopes, [2]string{"comics", tr("BD")})
		}
	}
	// Invalidate outstanding source results on a change to any source rule,
	// without exposing the underlying configuration in the browser.
	return M{"rules": modes, "formats": formats, "scopes": scopes, "summary": strings.Join(summary, " / "),
		"version": digest(encoded([]any{rules, manual}))}
}
