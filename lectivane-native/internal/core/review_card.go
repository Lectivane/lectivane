package core

import (
	"slices"
	"strings"
)

// A comparison is plain text. The client escapes each fragment before
// highlighting it, both on the review card and in the confirmation dialog.
type reviewChange struct {
	Label  string `json:"label"`
	Prefix string `json:"prefix,omitempty"`
	Before string `json:"before"`
	After  string `json:"after"`
	Suffix string `json:"suffix,omitempty"`
	Cover  string `json:"cover,omitempty"`
}

func compareReviewText(label, before, after string) reviewChange {
	left, right := []rune(before), []rune(after)
	shared := min(len(left), len(right))
	start, end := 0, 0
	for start < shared && left[start] == right[start] {
		start++
	}
	for end < shared-start && left[len(left)-1-end] == right[len(right)-1-end] {
		end++
	}
	return reviewChange{
		Label: label, Prefix: string(left[:start]), Suffix: string(left[len(left)-end:]),
		Before: string(left[start : len(left)-end]), After: string(right[start : len(right)-end]),
	}
}

func reviewChanges(lang string, current, edits M) []reviewChange {
	tr := func(s string) string { return interfaceText(lang, s) }
	var changes []reviewChange
	for _, field := range []struct{ key, name string }{
		{"title", "Titre"}, {"author", "Auteur"}, {"isbn", "ISBN"}, {"year", "Parution"},
		{"publisher", "Éditeur"}, {"language", "Langue"}, {"pages", "Pages"}, {"description", "Résumé"},
		{"category", "Classement"}, {"genre", "Genre"}, {"collection", "Collection Lectivane"},
	} {
		after := str(edits, field.key)
		if after == "" {
			continue
		}
		before := str(current, field.key)
		if field.key == "category" {
			names := map[string]string{"book": "Livre numérique", "manga": "Manga", "bd": "Bande dessinée"}
			before = tr(names[first(before, str(current, "archiveShelf"))])
			after = tr(names[after])
		}
		if before == "" {
			before = tr("Non renseigné")
		}
		changes = append(changes, compareReviewText(tr(field.name), before, after))
	}
	if cover := mcpPublicCover(edits); cover != "" {
		label := tr("Sans jaquette")
		if yes(current["hasCover"]) {
			label = tr("Jaquette actuelle")
		}
		changes = append(changes, reviewChange{Label: tr("Jaquette"), Before: label, After: tr("Voir la jaquette proposée"), Cover: cover})
	}
	return changes
}

func reviewContext(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(v string) bool { return v == "" }), " · ")
}

func reviewExplanation(lang string, row M) string {
	tr := func(s string) string { return interfaceText(lang, s) }
	if yes(row["placeholder"]) {
		return tr("Ce genre a été déduit d’un nom d’auteur inconnu. Refusez cette proposition.")
	}
	evidence := obj(row["evidence"])
	signal := str(evidence, "signal")
	switch signal {
	case "isbn":
		return reviewContext(tr("Même ISBN et même titre"), str(evidence, "source"))
	case "work":
		return reviewContext(tr("Même titre et même auteur"), str(evidence, "source"))
	case "series", "author":
		label := tr("Autres titres du même auteur")
		if signal == "series" {
			label = tr("Même série et même auteur")
		}
		return reviewContext(label, str(evidence, "support")+" / "+str(evidence, "neighbours")+" "+tr("avec ce genre"))
	}
	return str(obj(row["changes"]), "reason")
}

// Only project the visible fields of a prepared proposal. mcpReview checks
// the database again before applying any individual or batch decision.
func reviewCard(row M, lang string) M {
	current, edits, evidence := obj(row["current"]), obj(row["changes"]), obj(row["evidence"])
	header := M{}
	for _, key := range []string{"title", "author", "isbn"} {
		if s := str(current, key); s != "" {
			header[key] = s
		}
	}
	approved := yes(row["approved"])
	valid := yes(row["valid"])
	illustration := str(evidence, "signal") == "illustration"
	card := M{
		"id": row["id"], "origin": row["origin"], "engine": row["engine"], "confidence": row["confidence"],
		"current": header, "fields": reviewChanges(lang, current, edits),
		"explanation": reviewExplanation(lang, row), "approved": approved, "valid": valid,
		"selectable": approved || valid && !illustration,
	}
	if !valid && !yes(row["placeholder"]) {
		card["stale"] = true
	}
	if !approved && yes(row["replaces"]) {
		card["replaces"] = true
	}
	if illustration {
		card["edition"] = reviewContext(str(evidence, "source"), str(evidence, "publisher"), str(evidence, "year"), str(evidence, "isbn"))
	}
	return card
}
