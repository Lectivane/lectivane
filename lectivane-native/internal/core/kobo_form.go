package core

import (
	"context"
	"html"
	"strconv"
)

// Association and address renewal use the revision of the device shown
// in the dialog, even if a background refresh changes the current shelf.
func (a *App) koboForm(ctx context.Context, u user) (M, error) {
	device, err := a.koboSummary(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	linked, configured := yes(device["linked"]), yes(device["configured"])
	title := "Associer ma Kobo"
	if linked {
		title = "Kobo associée"
	}
	p.WriteString(`<section class="koboSetup"><div class="koboIntro">`)
	p.glyph("BookOpen", 24)
	p.WriteString("<div><strong>" + p.label(title) + "</strong>")
	p.paragraph("Choisissez vos EPUB dans Lectivane et retrouvez-les sur votre liseuse après une synchronisation Wi-Fi.")
	p.WriteString("</div></div>")
	if configured {
		p.paragraph("Une seule liseuse par compte. Cette configuration remplace la connexion à la boutique Kobo ou à une autre bibliothèque. Les achats Kobo ne sont pas synchronisés.")
		p.koboProgress(device)
		p.note("Jusqu’à 50 EPUB non protégés, 128 Mio maximum par fichier selon la limite du serveur.")
		p.WriteString("<details><summary>" + p.label("Comment configurer la liseuse ?") + "</summary>")
		p.koboInstructions()
		p.WriteString("</details>")
		if linked {
			p.primary("kobo-open", "Ma Kobo", "BookOpen", "")
		} else {
			p.primary("kobo-create", "Créer mon adresse privée", "Link2", "")
		}
	} else {
		p.koboUnavailable(a.canManageInstance(u))
	}
	if linked {
		p.WriteString(`<div class="actions">`)
		if configured {
			p.koboConfirmation("kobo-renew", "kobo-create", "Remplacer l’adresse", "RefreshCw", "L’ancienne adresse cessera de fonctionner. Votre sélection sera conservée. Mettez à jour le fichier de la liseuse.", number(device["paired"]))
		}
		p.koboConfirmation("kobo-unlink", "kobo-revoke", "Dissocier ma Kobo", "X", "L’adresse sera désactivée et votre sélection Kobo sera vidée. Les livres déjà téléchargés resteront sur la liseuse.", number(device["paired"]))
		p.WriteString("</div>")
	}
	p.WriteString("</section>")
	return M{"html": p.String()}, nil
}

func (p *panel) koboConfirmation(action, submit, label, glyph, warning string, paired int64) {
	p.button(action, label, glyph, "")
	p.WriteString(`<template data-confirm="` + action + `"><div class="koboSetup">`)
	p.paragraph(warning)
	p.WriteString(`<div class="actions">`)
	p.button("kobo-settings", "Annuler", "", "")
	p.primary(submit, label, "Check", `data-paired="`+text(paired)+`"`)
	p.WriteString("</div></div></template>")
}

func (p *panel) koboUnavailable(owner bool) {
	p.WriteString(`<div class="koboUnavailable"><strong>`)
	p.glyph("Clock", 17)
	p.WriteString(p.label("Synchronisation indisponible") + "</strong>")
	if owner {
		p.paragraph("Votre liseuse doit pouvoir joindre Lectivane en Wi-Fi à une adresse HTTPS.")
		p.WriteString("<details><summary>" + p.label("Activer la synchronisation pour tous") + "</summary>")
		p.paragraph("Dans la configuration du serveur, définissez la variable suivante avec votre adresse HTTPS, puis redémarrez Lectivane.")
		p.WriteString("<code>LECTIVANE_PUBLIC_URL=https://livres.example.org</code>")
		p.note("Remplacez l’adresse d’exemple par celle de votre instance.")
		p.WriteString("</details>")
	} else {
		p.paragraph("Le propriétaire de Lectivane doit d’abord activer la synchronisation Kobo. Vous pouvez lui en faire la demande.")
		p.note("Vous n’avez rien à modifier sur votre liseuse pour le moment. Une fois le service activé, revenez ici pour créer votre adresse privée.")
	}
	p.WriteString("</div>")
}

func (p *panel) koboProgress(device M) {
	if !yes(device["canProgress"]) {
		p.note("Le suivi de lecture nécessite l’étagère personnelle. Vous pouvez toujours envoyer vos EPUB.")
		return
	}
	p.WriteString(`<div class="koboProgress">`)
	if yes(device["linked"]) {
		active := yes(device["progress"])
		state, action := "Synchronisation de la progression désactivée", "Activer"
		if active {
			state, action = "Synchronisation de la progression activée", "Désactiver"
		}
		p.WriteString("<div><strong>" + p.label(state) + "</strong>")
		p.button("kobo-progress", action, "RefreshCw", `data-paired="`+text(number(device["paired"]))+`" aria-pressed="`+strconv.FormatBool(active)+`"`)
		p.WriteString("</div>")
	} else {
		p.WriteString(`<label><input type="checkbox" data-progress-kobo checked> ` + p.label("Synchroniser ma progression de lecture") + "</label>")
	}
	p.paragraph("Fermez le livre, puis synchronisez votre Kobo en Wi-Fi. Le dernier emplacement enregistré est repris dans les deux sens, même si vous revenez en arrière.")
	p.note("Seuls les EPUB de Ma Kobo sont concernés. La reprise peut être approximative. Vos notes et signets restent dans Lectivane.")
	p.WriteString("</div>")
}

func (p *panel) koboInstructions() {
	p.WriteString(`<ol class="koboSteps"><li>` + p.label("Branchez la liseuse en USB et sauvegardez ce fichier avant de le modifier.") + "<code>.kobo/Kobo/Kobo eReader.conf</code></li>")
	p.WriteString("<li>" + p.label("Dans [OneStoreServices], remplacez la ligne api_endpoint par la ligne copiée. Gardez une seule ligne et enregistrez.") + "</li>")
	p.WriteString("<li>" + p.label("Éjectez la liseuse et lancez la synchronisation en Wi-Fi. Pour revenir au service précédent, restaurez la ligne sauvegardée.") + "</li></ol>")
}

// Only the response that creates the address can display this panel.
func (p *panel) koboCredentials(url string) M {
	p.WriteString(`<section class="koboSetup">`)
	p.paragraph("Copiez cette ligne maintenant et gardez-la secrète. Elle donne accès à vos EPUB sélectionnés et, si vous l’activez, à la lecture et à la modification de votre progression.")
	p.WriteString(`<div class="koboSecret"><input type="password" aria-label="api_endpoint" readonly autocomplete="off" data-kobo-key value="api_endpoint=` + html.EscapeString(url) + `">`)
	p.button("kobo-reveal", "Afficher", "Eye", "")
	p.WriteString("</div>")
	p.primary("kobo-copy", "Copier la ligne", "Link2", "")
	p.WriteString(`<small role="status"></small>`)
	p.koboInstructions()
	p.button("kobo-open", "Ma Kobo", "BookOpen", "")
	p.WriteString("</section>")
	return M{"html": p.String()}
}
