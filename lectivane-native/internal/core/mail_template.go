package core

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"mime/multipart"
	"mime/quotedprintable"
	"net/textproto"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Keep the editable text separate from the SMTP credentials. Only the built-in
// layout is interpreted as HTML. Reader and administrator data are plain text.
var defaultMailText = M{
	"subject":   "Lectivane · {titre}",
	"body":      "Bonjour {lecteur},\n\nVotre {format} est en pièce jointe. Vous pouvez l’ouvrir dans votre application préférée.",
	"signature": "L’équipe Lectivane",
}

func mailText(input M) (M, error) {
	out := M{}
	for k, maxLen := range map[string]int{"subject": 160, "body": 900, "signature": 160} {
		v := strings.TrimSpace(strings.ReplaceAll(str(input, k), "\r\n", "\n"))
		if utf8.RuneCountInString(v) > maxLen || strings.ContainsAny(v, "\x00\r") {
			return nil, bad("Vérifiez la longueur et le contenu du modèle de mail.")
		}
		out[k] = v
	}
	if str(out, "subject") == "" || strings.Contains(str(out, "subject"), "\n") {
		return nil, bad("Saisissez un objet de mail sur une seule ligne.")
	}
	return out, nil
}

type mailBook struct {
	Reader, Title, Author, Ext string
	Audio                      bool
	Size                       int64
}
type mailContent struct {
	Subject string `json:"subject"`
	HTML    string `json:"html"`
	Plain   string `json:"plain"`
}

func previewMail(b M) (mailContent, error) {
	fields, err := mailText(b)
	if err != nil {
		return mailContent{}, err
	}
	book := mailBook{Reader: "Camille", Title: "Moby Dick", Author: "Herman Melville", Ext: "epub", Size: 1468006}
	if b["media"] == "audio" {
		book.Audio = true
		book.Ext = "m4b"
		book.Size = 18454938
	}
	return renderMail(fields, book)
}

func testMail() (mailContent, error) {
	const heading = "Votre mail de test"
	const body = "Si vous lisez ce message, Lectivane a bien envoyé ce mail avec les réglages choisis. Aucun livre n’a été joint."
	var html bytes.Buffer
	err := mailLayout.Execute(&html, M{"Heading": heading, "Body": []string{body}, "Closing": "Bonne lecture !", "Signature": []string{"Lectivane"}})
	return mailContent{Subject: "Lectivane · Test d’envoi", Plain: heading + "\n\n" + body + "\n\nBonne lecture !\nLectivane", HTML: html.String()}, err
}

func mailLine(value string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)), " ")
}

func renderMail(settings M, book mailBook) (mailContent, error) {
	return renderBookMail(settings, book, "")
}

func renderBookMail(settings M, book mailBook, link string) (mailContent, error) {
	fields := combine(defaultMailText, settings)
	media, closing := "livre", "Bonne lecture !"
	if book.Audio {
		media, closing = "livre audio", "Bonne écoute !"
	}
	title := first(mailLine(book.Title), "Sans titre")
	author := mailLine(book.Author)
	fill := strings.NewReplacer("{lecteur}", mailLine(book.Reader), "{titre}", title, "{auteur}", author, "{format}", media).Replace
	subject := first(limit(mailLine(fill(str(fields, "subject"))), 180), "Lectivane")
	heading := "Votre " + media + " est prêt"
	body := fill(str(fields, "body"))
	signature := fill(str(fields, "signature"))
	size := fmt.Sprintf("%d Ko", max(1, (book.Size+1023)/1024))
	if book.Size >= 1<<20 {
		size = strings.Replace(fmt.Sprintf("%.1f Mio", float64(book.Size)/(1<<20)), ".", ",", 1)
	}
	file := strings.ToUpper(book.Ext) + " · " + size
	details := title
	if author != "" {
		details += "\n" + author
	}
	plain := strings.TrimSpace(strings.Join([]string{heading, body, details + "\nPièce jointe · " + file, closing + "\n" + signature}, "\n\n"))
	if link != "" {
		body = fill("Bonjour {lecteur},\n\nVotre {format} dépasse la taille autorisée pour une pièce jointe. Connectez-vous à votre compte Lectivane pour le télécharger. Ce lien vous est réservé pendant 48 h.")
		if book.Ext == "original" {
			file = "Fichier d’origine · " + size
		}
		if book.Size <= 0 {
			file = strings.Split(file, " · ")[0]
		}
		plain = strings.TrimSpace(strings.Join([]string{heading, body, details + "\n" + file, "Télécharger dans Lectivane\n" + link, closing + "\n" + signature}, "\n\n"))
	}
	var html bytes.Buffer
	err := mailLayout.Execute(&html, M{
		"Link":    link,
		"Heading": heading, "Title": title, "Author": author, "File": file,
		"Body": strings.Split(body, "\n"), "Closing": closing, "Signature": strings.Split(signature, "\n"),
	})
	return mailContent{Subject: subject, HTML: html.String(), Plain: plain}, err
}

// PNG export of mark.svg for mail clients without SVG support.
//
//go:embed mailassets/mark.png
var mailLogo []byte

func textPart(parent *multipart.Writer, kind, content string) error {
	w, err := parent.CreatePart(textproto.MIMEHeader{"Content-Type": {"text/" + kind + "; charset=utf-8"}, "Content-Transfer-Encoding": {"quoted-printable"}})
	if err != nil {
		return err
	}
	qp := quotedprintable.NewWriter(w)
	if _, err = io.WriteString(qp, content); err != nil {
		return err
	}
	return qp.Close()
}

// mixed → alternative (plain, related (HTML, inline logo)), book.
// No remote tracking images. The book is the only ordinary attachment.
func (msg mailContent) writeBody(mixed *multipart.Writer) error {
	if msg.HTML == "" {
		return textPart(mixed, "plain", msg.Plain)
	}
	var body bytes.Buffer
	alternatives := multipart.NewWriter(&body)
	if err := textPart(alternatives, "plain", msg.Plain); err != nil {
		return err
	}
	var html bytes.Buffer
	related := multipart.NewWriter(&html)
	if err := textPart(related, "html", msg.HTML); err != nil {
		return err
	}
	logo, err := related.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {"image/png"},
		"Content-ID":                {"<mark@lectivane>"},
		"Content-Disposition":       {"inline"},
		"Content-Transfer-Encoding": {"base64"},
	})
	if err != nil {
		return err
	}
	if err = writeBase64(logo, bytes.NewReader(mailLogo)); err != nil {
		return err
	}
	if err = related.Close(); err != nil {
		return err
	}
	dst, err := alternatives.CreatePart(textproto.MIMEHeader{"Content-Type": {fmt.Sprintf("multipart/related; type=\"text/html\"; boundary=%q", related.Boundary())}})
	if err != nil {
		return err
	}
	if _, err = html.WriteTo(dst); err != nil {
		return err
	}
	if err = alternatives.Close(); err != nil {
		return err
	}
	dst, err = mixed.CreatePart(textproto.MIMEHeader{"Content-Type": {fmt.Sprintf("multipart/alternative; boundary=%q", alternatives.Boundary())}})
	if err != nil {
		return err
	}
	_, err = body.WriteTo(dst)
	return err
}

// Only these constant Outlook layout guards are trusted markup. Dynamic
// book, recipient and template values still pass through html/template.
var mailLayout = template.Must(template.New("book").Funcs(template.FuncMap{
	"outlookStart": func() template.HTML {
		return `<!--[if mso]><table role="presentation" width="576" cellpadding="0" cellspacing="0"><tr><td><![endif]-->`
	},
	"outlookEnd": func() template.HTML { return `<!--[if mso]></td></tr></table><![endif]-->` },
}).Parse(`<!doctype html>
<html lang="{{if .Language}}{{.Language}}{{else}}fr{{end}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>{{.Heading}}</title></head>
<body style="margin:0;padding:0;background:#f6f4f0;color:#142c3d;font-family:Arial,sans-serif">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" bgcolor="#f6f4f0" style="width:100%;table-layout:fixed">
<tr><td align="center" style="padding:20px 10px">
{{outlookStart}}
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" bgcolor="#ffffff" style="background:#fff;max-width:576px;border-radius:20px;overflow:hidden;border:1px solid #e8e4de;table-layout:fixed">
<tr><td align="center" bgcolor="#ffffff" style="padding:33px 0 34px;background:#fff;border-bottom:3px solid #ee6945">
<table role="presentation" align="center" cellpadding="0" cellspacing="0" style="margin:0 auto"><tr>
<td valign="middle" style="padding-right:10px"><img src="cid:mark@lectivane" alt="" width="38" height="35" style="display:block;border:0"></td>
<td valign="middle" style="font:bold 31px/34px Georgia,serif;color:#10293b;letter-spacing:-1px">Lectivane</td></tr></table>
</td></tr>
<tr><td style="padding:26px 6% 27px;overflow-wrap:anywhere;word-break:break-word">
<h1 style="margin:0;font:bold 27px/34px Georgia,serif;letter-spacing:-.6px;color:#10293b">{{.Heading}}</h1>
{{if .ResetURL}}<p><a href="{{.ResetURL}}" style="display:inline-block;background:#eb633e;padding:12px 18px;font:bold 15px Arial,sans-serif;border-radius:8px;color:#ffffff;text-decoration:none">Choisir mon mot de passe</a></p>{{end}}
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="table-layout:fixed">
<tr><td style="padding:14px 0 20px;font:15px/23px Arial,sans-serif;color:#3c5060">{{range $i,$line:=.Body}}{{if $i}}<br>{{end}}{{$line}}{{end}}</td></tr>
{{if .Code}}<tr><td bgcolor="#fff4ec" style="padding:16px;border-left:4px solid #ef6843;background:#fff4ec;color:#10293b;font:bold 16px/24px monospace;word-break:break-all">{{.Code}}</td></tr>
<tr><td height="22" style="height:22px;font-size:1px">&nbsp;</td></tr>{{end}}
{{if .File}}<tr><td bgcolor="#fff4ec" style="padding:17px 18px 19px;border-radius:4px 12px 12px 4px;border-left:4px solid #ef6843;background:#fff4ec">
<div style="color:#aa3e1f;font:bold 11px/18px Arial,sans-serif;letter-spacing:1.6px">{{if .Link}}TÉLÉCHARGEMENT{{else}}PIÈCE JOINTE{{end}}</div>
<h2 style="margin:6px 0 3px;color:#10293b;font:bold 23px/28px Georgia,serif">{{.Title}}</h2>
{{if .Author}}<div style="font:15px/22px Arial,sans-serif;color:#3c5060">{{.Author}}</div>{{end}}
<div style="padding-top:10px;font:bold 13px/18px Arial,sans-serif;color:#84422d">{{.File}}</div>
{{if .Link}}<div style="padding-top:16px"><a href="{{.Link}}" style="display:inline-block;background:#10293b;color:#ffffff;padding:12px 18px;font:bold 15px/20px Arial,sans-serif;text-decoration:none;border-radius:9px">Télécharger dans Lectivane</a></div>{{end}}
</td></tr><tr><td height="22" style="height:22px;font-size:1px">&nbsp;</td></tr>{{end}}
<tr><td><div style="font:bold 19px/26px Georgia,serif;color:#10293b">{{.Closing}}</div>
<div style="font:14px/21px Arial,sans-serif;color:#526373">{{range $i,$line:=.Signature}}{{if $i}}<br>{{end}}{{$line}}{{end}}</div>
</td></tr></table></td></tr></table>
{{outlookEnd}}
</td></tr></table></body></html>`))
