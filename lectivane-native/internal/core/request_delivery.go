package core

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"html"
	"os"
	"strings"
)

func (a *App) requestImport(p *panel, r M) {
	format := p.requestFormat(r)
	for _, kind := range printCategories {
		if kind.value == r["category"] {
			format = p.label(kind.label)
			break
		}
	}
	p.WriteString("<p>" + html.EscapeString(str(obj(r["book"]), "title")) + " · " + format + "</p>")
	p.requestStart("sendFile", r)
	var options []formOption
	for _, id := range stringsOf(r["sendTargets"]) {
		options = append(options, formOption{id, first(str(definitionsByID[id], "name"), id)})
	}
	p.choose("target", "Destination", "", options...)
	a.externalFileField(p, r)
	p.note("Avant une nouvelle tentative, vérifiez que le livre est absent du catalogue distant. Le téléchargement sera conservé.")
	p.button("", "Envoyer le fichier", "ArrowUpRight", "")
	p.WriteString("</form>")
}

// An existing job keeps its original client, even if the primary profile
// has since changed. No URL, token or server path is sent to the browser.
func (a *App) externalFileField(p *panel, r M) {
	if !yes(r["external"]) || str(r, "filename") != "" {
		return
	}
	manual := func() {
		p.field("file", "Fichier relatif à /incoming (facultatif)", "text", "", `placeholder="Auteur/Titre.epub"`)
	}
	if r["source"] != "torrent" || r["torrentClient"] == "transmission" {
		manual()
		return
	}
	switch str(a.torrentProfile("qbittorrent"), "retrieval") {
	case "folder":
		manual()
	case "api":
		p.note("Lecture directe depuis qBittorrent.")
	default:
		p.note("Lectivane récupère automatiquement le livre terminé dans qBittorrent.")
		if os.Getenv("INCOMING_DIR") != "" {
			p.WriteString("<details><summary>" + p.label("Choisir un fichier du dossier partagé") + "</summary>")
			manual()
			p.WriteString("</details>")
		}
	}
}

func (a *App) requestEmail(ctx context.Context, u user, p *panel, r M) error {
	recipient, err := a.one(ctx, directoryUsers+" AND u.id=?", u.ID, number(r["user_id"]))
	if err != nil {
		return err
	}
	mail := a.cfg.Defaults.mailForm(a.config("smtp"))
	limit := number(mail["maxMB"])
	link := str(r, "filename") != "" && limit > 0 && number(r["bytes"]) > limit<<20 && allowMailLink(combine(recipient, M{"linkBase": mail["linkBase"]}))
	options := p.deliveryOptions(r, recipient, link, u.ID == a.ownerID.Load() && yes(recipient["privateMail"]))
	sent := false
	for _, delivery := range asList(r["imports"]) {
		item := obj(delivery)
		if item["target"] == "email" && among(str(item, "status"), "linked", "mailed") {
			sent = true
			break
		}
	}
	book := obj(r["book"])
	p.WriteString("<h3>" + html.EscapeString(str(book, "title")) + "</h3><p>" + html.EscapeString(str(book, "author")) + " · " + p.requestFormat(r) + "</p>")
	p.requestStart("emailBook", r)
	switch len(options) {
	case 0:
		p.note("Ce fichier ne peut pas être envoyé à votre liseuse. Ajoutez une adresse personnelle pour le recevoir par mail.")
		p.WriteString("</form>")
		return nil
	case 1:
		p.WriteString(`<input type="hidden" name="recipientType" value="` + options[0].value + `"><small>` + html.EscapeString(options[0].label) + "</small>")
	default:
		p.choose("recipientType", "Destination", options[0].value, options...)
	}
	if u.Admin == 1 {
		a.externalFileField(p, r)
	}
	label := "Envoyer le livre"
	if link {
		p.WriteString("<small>" + p.label("Ce fichier dépasse la limite de") + " " + text(limit) + " " + p.label("Mio. Le lien sera réservé au compte destinataire pendant 48 h.") + "</small>")
		label = "Envoyer le lien"
	} else {
		p.WriteString("<small>" + p.label("Un seul fichier sera joint, dans la limite de") + " " + text(limit) + " Mio.</small>")
		if sent {
			label = "Renvoyer le livre"
		}
	}
	if sent {
		p.paragraph("Vérifiez la boîte de réception avant un nouvel envoi pour éviter un doublon.")
		p.WriteString(`<input type="hidden" name="resend" value="yes">`)
	}
	p.button("", label, "Mail", "")
	p.WriteString("</form>")
	return nil
}

// Opaque per-process references preserve the stale-address check without
// exposing private recipients. Restarting invalidates open mail dialogs.
var recipientKey = []byte(random())

func recipientRef(id int64, kind, address string) string {
	mac := hmac.New(sha256.New, recipientKey)
	mac.Write([]byte(text(id) + ":" + kind + ":" + address))
	return kind + ":" + hex.EncodeToString(mac.Sum(nil))
}

func (p *panel) deliveryOptions(r, recipient M, link, private bool) []formOption {
	address, device := str(recipient, "address"), str(recipient, "device")
	var options []formOption
	add := func(kind, label, value string) {
		ref := recipientRef(number(r["id"]), kind, value)
		if private {
			value = maskedAddress(value)
		}
		options = append(options, formOption{ref, interfaceText(p.lang, label) + " " + value})
	}
	if address != "" {
		add("personal", "Boîte mail ·", address)
	}
	if link || device == "" || strings.EqualFold(device, address) || r["format"] != "book" {
		return options
	}
	// External jobs can lack a filename until retrieval. Actual delivery
	// validates the final file and size again, including device restrictions.
	ext := extension(str(r, "filename"))
	if kindleAddress(device) && (number(r["bytes"]) > kindleLimit || ext != "" && ext != "original" && !among(ext, kindleFormats...)) {
		return options
	}
	add("device", "Liseuse ·", device)
	return options
}
