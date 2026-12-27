package core

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
)

func TestSharedMailHeader(t *testing.T) {
	check := func(msg mailContent, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		header, _, ok := strings.Cut(msg.HTML, "<h1 ")
		if !ok || !strings.Contains(header, `<td align="center" bgcolor="#ffffff"`) ||
			!strings.Contains(header, `src="cid:mark@lectivane"`) || !strings.Contains(header, ">Lectivane</td>") ||
			strings.Count(msg.HTML, "<img ") != 1 || strings.Contains(msg.HTML, "pequod") || msg.Plain == "" {
			t.Errorf("en-tête ou alternative texte incorrects pour %q", msg.Subject)
		}
	}
	check(previewMail(defaultMailText))
	check(previewMail(combine(defaultMailText, M{"media": "audio"})))
	check(renderBookMail(nil, mailBook{Title: "Le livre", Ext: "epub"}, "https://example.org/livre"))
	check(availabilityMail(M{"title": "Le livre"}, "book", "Kavita"))
	check(resetMail("Camille", "code-exemple"))
	check(recoveryMail("Camille", "code-exemple", "https://example.org"))
	check(testMail())
}

func TestBookMailAlternativesAndSingleAttachment(t *testing.T) {
	settings := M{"subject": "{lecteur} · {titre}", "body": "Bonjour {lecteur},\n{auteur} <script>test</script> {format}", "signature": "L’équipe"}
	book := mailBook{Reader: "Maëlle", Title: "L'été <bleu>\r\nBcc: other@example.com", Author: "A & B", Audio: true, Ext: "m4b", Size: 2 << 20}
	msg, err := renderMail(settings, book)
	if err != nil {
		t.Fatal(err)
	}
	var result bytes.Buffer
	const payload = "some audio bytes\x00\x02"
	if err = message(&result, "test@example.com", "reader@example.com", msg, "Été.m4b", strings.NewReader(payload)); err != nil {
		t.Fatal(err)
	}
	raw, err := mail.ReadMessage(&result)
	if err != nil {
		t.Fatal(err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(raw.Header.Get("Subject"))
	if err != nil || subject != msg.Subject || !strings.HasPrefix(subject, "Maëlle · L'été") || raw.Header.Get("Bcc") != "" {
		t.Fatal("objet ou en-têtes")
	}
	kind, params, err := mime.ParseMediaType(raw.Header.Get("Content-Type"))
	if err != nil || kind != "multipart/mixed" {
		t.Fatal("enveloppe MIME")
	}
	parts := multipart.NewReader(raw.Body, params["boundary"])
	body, err := parts.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	kind, params, err = mime.ParseMediaType(body.Header.Get("Content-Type"))
	if err != nil || kind != "multipart/alternative" {
		t.Fatal("corps MIME")
	}
	alternatives := multipart.NewReader(body, params["boundary"])
	for _, kind := range []string{"text/plain", "text/html"} {
		p, e := alternatives.NextPart()
		var related *multipart.Reader
		if e == nil && kind == "text/html" {
			typ, params, err := mime.ParseMediaType(p.Header.Get("Content-Type"))
			if err != nil || typ != "multipart/related" || params["type"] != "text/html" {
				t.Fatal("ressources HTML manquantes")
			}
			related = multipart.NewReader(p, params["boundary"])
			p, e = related.NextPart()
		}
		if e != nil || !strings.HasPrefix(p.Header.Get("Content-Type"), kind) {
			t.Fatal(kind)
		}
		b, e := io.ReadAll(p)
		if e != nil {
			t.Fatal(e)
		}
		v := string(b)
		for _, expected := range []string{"Bonjour Maëlle", "M4B · 2,0 Mio", "Bonne écoute !", "L’équipe", "livre audio"} {
			if !strings.Contains(v, expected) {
				t.Errorf("%s ne contient pas %s", kind, expected)
			}
		}
		if kind == "text/html" && (strings.Contains(v, "<script>") || strings.Contains(v, "<bleu>") || !strings.Contains(v, "A &amp; B") || strings.Count(v, "src=") != 1) {
			t.Fatal("HTML non échappé ou ressource externe")
		}
		if related != nil {
			part, e := related.NextPart()
			if e != nil || !strings.Contains(v, `src="cid:mark@lectivane"`) || part.Header.Get("Content-ID") != "<mark@lectivane>" ||
				part.Header.Get("Content-Type") != "image/png" || part.Header.Get("Content-Disposition") != "inline" {
				t.Fatal("logo Lectivane non intégré")
			}
			got, e := io.ReadAll(base64.NewDecoder(base64.StdEncoding, part))
			if e != nil || len(got) == 0 || !bytes.Equal(got, mailLogo) {
				t.Fatal("logo altéré")
			}
			if _, err := related.NextPart(); err != io.EOF {
				t.Fatal("ressource inattendue")
			}
		}
	}
	if _, e := alternatives.NextPart(); e != io.EOF {
		t.Fatal("partie supplémentaire")
	}
	f, err := parts.NextPart()
	if err != nil || f.FileName() != "Été.m4b" {
		t.Fatal("pièce jointe")
	}
	data, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, f))
	if err != nil || string(data) != payload {
		t.Fatal("fichier altéré")
	}
	if _, err = parts.NextPart(); err != io.EOF {
		t.Fatal("pièce jointe supplémentaire")
	}
}

func TestMailEditorAndSample(t *testing.T) {
	a := testApp(t)
	c, sent, messages := mailSink(t)
	call(t, a, "Admin", "recipients/1", M{"address": "admin@example.com"}, 200)
	sample := M{"subject": "Pour {lecteur}", "body": "Voici {titre} de {auteur}", "signature": "Bibliothèque", "password": "ignored"}
	for _, op := range []string{"smtp/template", "smtp/preview", "smtp/sample"} {
		call(t, a, "Alice", op, sample, 403)
	}
	call(t, a, "Admin", "smtp/template", M{"subject": "bon\r\ncc: autre@example.org"}, 400)
	out := call(t, a, "Admin", "smtp/preview", sample, 200)
	if out["subject"] != "Pour Camille" || !strings.Contains(str(out, "html"), "Moby Dick de Herman Melville") || len(a.config("mailTemplate")) > 0 {
		t.Fatal("aperçu incorrect ou sauvegardé")
	}
	call(t, a, "Admin", "smtp/template", sample, 200)
	c["test"] = false
	c["from"] = `"Exemple TEST" <test@example.com>`
	call(t, a, "Admin", "smtp", c, 200)
	saved := a.config("smtp")
	if saved["from"] != "test@example.com" || saved["fromName"] != "Exemple TEST" || a.config("mailTemplate")["subject"] != sample["subject"] || len(a.config("mailTemplate")) != 3 {
		t.Fatal("réglages expéditeur/modèle")
	}
	if call(t, a, "Alice", "state", nil, 200)["mailTemplate"] != nil {
		t.Fatal("modèle privé")
	}
	c["test"] = true
	c["sampleAddress"] = "other@example.com"
	call(t, a, "Admin", "smtp/sample", c, 409)
	call(t, a, "Admin", "smtp", combine(c, M{"fromName": "A\nCc: other@example.com"}), 400)
	if sent.Load() != 0 {
		t.Fatal("envoi non sollicité")
	}
	c["sampleAddress"] = "admin@example.com"
	c["fromName"] = "Nouveau nom"
	call(t, a, "Admin", "smtp/sample", c, 200)
	m := <-messages
	if sent.Load() != 1 || !strings.Contains(m, `From: "Nouveau nom" <test@example.com>`) || !strings.Contains(m, "To: admin@example.com") || strings.Contains(m, "attachment") || strings.Contains(m, "other@example.com") || a.config("smtp")["fromName"] != "Exemple TEST" {
		t.Fatal("destinataire, nom ou pièce jointe du test")
	}
}
