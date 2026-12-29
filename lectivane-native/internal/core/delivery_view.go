package core

import "slices"

// The same destination can occur hundreds of times in a request list.
// Send a single caption for each visible combination, never a service
// configuration or another administrator's custom server name.
func deliveryLabels(requests []M, lang string) M {
	labels := M{}
	for _, r := range requests {
		items, _ := r["imports"].([]M)
		for _, item := range items {
			target, status := str(item, "target"), str(item, "status")
			key := target + ":" + status
			if labels[key] == nil {
				labels[key] = deliveryCaption(target, status, lang)
			}
			if problem := str(item, "problem"); problem != "" {
				if help := deliveryAdvice[problem]; help != "" {
					item["advice"] = interfaceText(lang, help)
				}
			}
		}
	}
	return labels
}

var deliveryAdvice = map[string]string{
	"tooLarge":   "Fichier trop volumineux (HTTP 413). Vérifiez la limite de Grimmory et du relais web ou utilisez une adresse d’import directe.",
	"notFound":   "Adresse de Grimmory introuvable (HTTP 404). Vérifiez la connexion avant de relancer l’import.",
	"retryLocal": "Le fichier est maintenant dans Lectivane. Relancez la livraison.",
}

func deliveryCaption(target, status, lang string) M {
	tr := func(s string) string { return interfaceText(lang, s) }
	mail := target == "email"
	name := str(definitionsByID[target], "name")
	if mail {
		name = "Mail"
	}
	label, tone, hint := first(name, tr("la bibliothèque")), status, ""
	switch status {
	case "offered":
		label = tr("En attente d’accord ·") + " " + label
	case "declined":
		label = tr("Import non retenu ·") + " " + label
	case "mailed":
		label, tone = tr("Mail envoyé"), "done"
		hint = tr("Le serveur de messagerie a accepté le mail et sa pièce jointe.")
	case "linked":
		label, tone = tr("Lien envoyé par mail"), "done"
		hint = tr("Le lien est réservé au compte destinataire pendant 48 h.")
	case "oversize":
		label = tr("Pièce jointe trop grande · Mail non envoyé")
	case "accepted":
		hint = label + " " + tr("a accepté le fichier. La présence au catalogue reste à confirmer.")
		label, tone = tr("Envoyé à")+" "+label, "waiting"
	case "delivered":
		hint = tr("Le fichier est dans le dossier surveillé par") + " " + label + "."
		label, tone = tr("Déposé pour")+" "+label, "waiting"
	case "present":
		label, tone = tr("Déjà présent dans")+" "+label, "done"
	case "confirmed":
		label, tone = tr("Importé dans")+" "+label, "done"
		hint = tr("La synchronisation a confirmé la présence du livre dans le catalogue.")
	case "deferred":
		label, tone = tr("Import après synchronisation ·")+" "+label, "waiting"
	case "running":
		if mail {
			label = tr("Envoi du mail en cours")
		} else {
			label = tr("Import en cours ·") + " " + label
		}
	case "queued":
		if mail {
			label = tr("Mail en attente")
		} else {
			label = tr("Import en attente ·") + " " + label
		}
	case "failed":
		if mail {
			label = tr("Échec de l’envoi du mail")
		} else {
			label = tr("Échec de l’import ·") + " " + label
		}
	}
	result := M{"label": label, "tone": tone}
	if hint != "" {
		result["hint"] = hint
	}
	if status == "accepted" || status == "delivered" {
		result["check"] = tr("Présence à confirmer dans le catalogue") + " " + first(name, tr("de la bibliothèque"))
	}
	return result
}

// The global import endpoint accepts only the built-in destinations. A
// manager's named server has its own inbox. The write endpoints recheck
// the current request, catalogue and file before performing any operation.
func deliveryActions(r M, items []M) {
	for _, d := range items {
		target := str(d, "target")
		if !slices.Contains(defs.Targets, target) {
			continue
		}
		switch d["status"] {
		case "deferred":
			d["action"] = "cancelDeferred"
		case "accepted":
			if target == "grimmory" {
				d["action"] = "scanGrimmory"
			}
		case "failed":
			if yes(d["importHelp"]) {
				d["action"] = "destination"
			} else if r["status"] == "done" && str(r, "filename") != "" {
				d["action"] = "deferImport"
			}
		}
	}
}
