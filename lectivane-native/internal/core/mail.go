package core

import (
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var emailRE = regexp.MustCompile(`^[a-zA-Z0-9_+%-]+(?:\.[a-zA-Z0-9_+%-]+)*@[a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)+$`)

func email(s string) bool { return len(s) <= 254 && emailRE.MatchString(s) }
func (a *App) saveRecipient(ctx context.Context, id int64, b M) error {
	var device *string
	if v, ok := b["device"].(string); ok {
		device = &v
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		if protectedManager(tx, id) {
			return forbidden
		}
		return setRecipient(tx, id, str(b, "address"), device, yes(b["automatic"]))
	})
}
func setRecipient(tx *sql.Tx, id int64, raw string, input *string, automatic bool) error {
	address := strings.TrimSpace(raw)
	var device string
	if input == nil {
		if err := tx.QueryRow("SELECT coalesce((SELECT device FROM recipients WHERE user_id=?),'')", id).Scan(&device); err != nil {
			return err
		}
	} else {
		device = strings.TrimSpace(*input)
	}
	if device != "" && (!email(device) || strings.EqualFold(address, device)) {
		return bad("Indiquez une adresse de liseuse valide et différente de l’adresse personnelle.")
	}
	if address != "" && !email(address) {
		return bad("Indiquez une seule adresse e-mail valide.")
	}
	// Requests made before the per-request delivery option used the live account
	// address. Never redirect those old deliveries to a newly entered recipient.
	if _, err := tx.Exec(`INSERT OR IGNORE INTO request_mail(request_id,wanted,address_digest)
 SELECT id,0,'' FROM requests WHERE user_id=?1 AND ?2<>coalesce((SELECT address FROM recipients WHERE user_id=?1),'')`, id, address); err != nil {
		return err
	}
	if address == "" && device == "" {
		_, err := tx.Exec("DELETE FROM recipients WHERE user_id=?", id)
		return err
	}
	_, err := tx.Exec("INSERT INTO recipients(user_id,address,automatic,device) VALUES(?,?,?,?) ON CONFLICT(user_id) DO UPDATE SET address=excluded.address, automatic=excluded.automatic,device=excluded.device", id, address, automatic, device)
	return err
}
func mediaFormats(v any) []string {
	fs := []string{}
	for _, f := range []string{"book", "audio"} {
		if slices.Contains(stringsOf(v), f) {
			fs = append(fs, f)
		}
	}
	return fs
}
func (a *App) configureMail(ctx context.Context, b M, sampleUser int64) (any, error) {
	saved := a.config("smtp")
	form := a.cfg.Defaults.mailForm(saved)
	b = combine(M{"linkBase": form["linkBase"], "maxMB": form["maxMB"]}, b)
	base, err := mailLinkBase(str(b, "linkBase"))
	if err != nil {
		return nil, err
	}
	c := M{
		"linkBase": base,
		"host":     limit(b["host"], 254), "port": number(first(str(b, "port"), "587")),
		"security": first(str(b, "security"), "starttls"), "authMethod": first(str(b, "authMethod"), "auto"),
		"enabled": yes(b["enabled"]), "username": limit(b["username"], 260),
		"formats": mediaFormats(b["formats"]), "maxMB": number(first(str(b, "maxMB"), "20")),
	}
	if number(c["port"]) < 1 || number(c["port"]) > 65535 || number(c["maxMB"]) < 1 || number(c["maxMB"]) > 100 || !among(str(c, "security"), "tls", "starttls", "relay") || !among(str(c, "authMethod"), "auto", "LOGIN", "PLAIN") {
		return nil, bad("Vérifiez le port, le mode de connexion et la taille maximale.")
	}
	from, sender := strings.TrimSpace(str(b, "from")), strings.TrimSpace(str(b, "fromName"))
	if strings.ContainsAny(from+sender, "\r\n\x00") {
		return nil, bad("L’expéditeur doit tenir sur une seule ligne.")
	}
	if strings.Contains(from, "<") {
		entry, err := mail.ParseAddress(from)
		if err != nil {
			return nil, bad("Indiquez un seul nom et une adresse d’expédition valide.")
		}
		from = entry.Address
		sender = first(sender, entry.Name)
	}
	if len([]rune(sender)) > 80 || strings.ContainsAny(sender, "\r\n\x00") || (from != "" && !email(from)) {
		return nil, bad("Vérifiez le nom et l’adresse d’expédition.")
	}
	c["from"], c["fromName"] = from, mailLine(sender)
	c["password"] = secret(c, b, saved, "password", "host", "port", "security", "username")
	if c["security"] == "relay" && (str(c, "username") != "" || str(c, "password") != "") {
		return nil, bad("Le relais sans TLS doit fonctionner sans identifiants.")
	}
	if yes(c["enabled"]) || yes(b["test"]) || sampleUser > 0 {
		host := str(c, "host")
		if !ircField.MatchString(host) && net.ParseIP(host) == nil {
			return nil, bad("Indiquez le nom d’hôte du serveur SMTP sans adresse e-mail, port ni protocole.")
		}
		if !email(str(c, "from")) || len(stringsOf(c["formats"])) == 0 {
			return nil, bad("Vérifiez l’adresse d’envoi et sélectionnez au moins un format.")
		}
		if (str(c, "username") == "") != (str(c, "password") == "") {
			return nil, bad("Renseignez le compte et le mot de passe de ce serveur.")
		}
	}
	if sampleUser > 0 {
		address := str(a.recipient(sampleUser), "address")
		if !email(address) {
			return nil, bad("Ajoutez une adresse d’envoi à votre profil pour recevoir le mail de test.")
		}
		if address != str(b, "sampleAddress") {
			return nil, conflict("L’adresse de votre profil a changé. Rouvrez les réglages SMTP.")
		}
		content, err := testMail()
		if err != nil {
			return nil, err
		}
		err = smtpDelivery(ctx, c, address, nil, "", content)
		return M{"message": "Mail de test envoyé à " + address + "."}, err
	}
	if yes(b["test"]) {
		err := smtpDelivery(ctx, c, "", nil, "", mailContent{})
		return M{"message": "Connexion SMTP réussie. Aucun message envoyé."}, err
	}
	return nil, a.put(ctx, "smtp", c)
}

type loginAuth struct {
	user, password string
	step           int
}

func (l *loginAuth) Start(s *smtp.ServerInfo) (string, []byte, error) {
	if !s.TLS {
		return "", nil, forbidden
	}
	return "LOGIN", nil, nil
}
func (l *loginAuth) Next(_ []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	l.step++
	switch l.step {
	case 1:
		return []byte(l.user), nil
	case 2:
		return []byte(l.password), nil
	}
	return nil, invalid
}
func smtpError(stage string, e error) error {
	var status *textproto.Error
	var dns *net.DNSError
	var neterr net.Error
	msg := "Vérifiez le serveur, le port et le mode TLS."
	switch {
	case errors.As(e, &status):
		msg = "Code SMTP " + text(status.Code) + "."
		if status.Code == 535 {
			msg += " Vérifiez le mot de passe d’application et la méthode d’authentification."
		}
	case errors.As(e, &dns):
		msg = "Nom de serveur introuvable."
	case errors.As(e, &neterr) && neterr.Timeout():
		msg = "Délai de réponse dépassé."
	case strings.Contains(e.Error(), "certificate"):
		msg = "Certificat TLS non valide pour ce serveur."
	}
	return fail{422, "SMTP · " + stage + " · " + msg}
}
func smtpDelivery(ctx context.Context, c M, address string, file *os.File, name string, content mailContent) error {
	if file != nil {
		info, err := file.Stat()
		if err != nil {
			return err
		}
		if info.Size() > number(c["maxMB"])<<20 {
			return bad("Pièce jointe trop volumineuse.")
		}
		if yes(c["deviceDelivery"]) {
			if err = checkDevice(address, extension(name), info.Size()); err != nil {
				return err
			}
			content = mailContent{Subject: "Lectivane", Plain: "Votre livre en pièce jointe."}
		}
	}
	host := str(c, "host")
	config := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	dial := net.Dialer{Timeout: 12 * time.Second}
	conn, e := dial.DialContext(ctx, "tcp", net.JoinHostPort(host, str(c, "port")))
	if e != nil {
		return smtpError("Connexion", e)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	var transport = conn
	if c["security"] == "tls" {
		secure := tls.Client(conn, config)
		if e = secure.HandshakeContext(ctx); e != nil {
			return smtpError("TLS immédiat", e)
		}
		transport = secure
	}
	client, e := smtp.NewClient(transport, host)
	if e != nil {
		return smtpError("Accueil", e)
	}
	defer client.Close()
	if e = client.Hello("localhost"); e != nil {
		return smtpError("Présentation", e)
	}
	if c["security"] == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return bad("Le serveur ne propose pas STARTTLS sur ce port.")
		}
		if e = client.StartTLS(config); e != nil {
			return smtpError("STARTTLS", e)
		}
	}
	if name := str(c, "username"); name != "" {
		_, mechs := client.Extension("AUTH")
		methods := strings.Fields(strings.ToUpper(mechs))
		method := str(c, "authMethod")
		if method == "auto" || method == "" {
			method = "PLAIN"
			if !slices.Contains(methods, method) {
				method = "LOGIN"
			}
		}
		if !slices.Contains(methods, method) || c["security"] == "relay" {
			return bad("Le serveur ne propose pas cette méthode SMTP. Essayez LOGIN ou PLAIN sur un port TLS.")
		}
		var auth = smtp.PlainAuth("", name, str(c, "password"), host)
		if method == "LOGIN" {
			auth = &loginAuth{user: name, password: str(c, "password")}
		}
		if e = client.Auth(auth); e != nil {
			return smtpError("Authentification "+method, e)
		}
	}
	if file == nil && address == "" {
		_ = client.Quit()
		return nil
	}
	_ = conn.SetDeadline(time.Now().Add(2 * time.Minute))
	if e = client.Mail(str(c, "from")); e != nil {
		return smtpError("Expéditeur", e)
	}
	if e = client.Rcpt(address); e != nil {
		return smtpError("Destinataire", e)
	}
	out, e := client.Data()
	if e != nil {
		return smtpError("Envoi", e)
	}
	from := str(c, "from")
	if sender := str(c, "fromName"); sender != "" {
		from = (&mail.Address{Name: mailLine(sender), Address: from}).String()
	}
	var reader io.Reader
	if file != nil {
		reader = file
	}
	if e = message(out, from, address, content, name, reader); e != nil {
		return smtpError("Pièce jointe", e)
	}
	if e = out.Close(); e != nil {
		return smtpError("Confirmation", e)
	}
	_ = client.Quit()
	return nil
}
func message(out io.Writer, from, to string, content mailContent, name string, file io.Reader) error {
	m := multipart.NewWriter(out)
	subject := mime.BEncoding.Encode("utf-8", mailLine(content.Subject))
	subject = strings.ReplaceAll(subject, "?= =?utf-8?b?", "?=\r\n =?utf-8?b?")
	_, e := fmt.Fprintf(out, "From: %s\r\nTo: %s\r\nDate: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=%q\r\n\r\n", from, to, time.Now().Format(time.RFC1123Z), subject, m.Boundary())
	if e != nil {
		return e
	}
	if e = content.writeBody(m); e != nil {
		return e
	}
	if file == nil {
		return m.Close()
	}
	kind := mime.TypeByExtension(filepath.Ext(name))
	if extension(name) == "epub" {
		kind = "application/epub+zip"
	}
	part, e := m.CreatePart(textproto.MIMEHeader{"Content-Type": {first(kind, "application/octet-stream")}, "Content-Disposition": {mime.FormatMediaType("attachment", map[string]string{"filename": name})}, "Content-Transfer-Encoding": {"base64"}})
	if e != nil {
		return e
	}
	if e = writeBase64(part, file); e != nil {
		return e
	}
	return m.Close()
}

func writeBase64(part io.Writer, file io.Reader) error {
	buf := make([]byte, 57)
	for {
		n, e := io.ReadFull(file, buf)
		if n > 0 {
			if _, err := io.WriteString(part, base64.StdEncoding.EncodeToString(buf[:n])+"\r\n"); err != nil {
				return err
			}
		}
		if e == io.EOF || e == io.ErrUnexpectedEOF {
			break
		}
		if e != nil {
			return e
		}
	}
	return nil
}

// The owner may distinguish contact and device fields without learning either address.
func maskedAddress(address string) string {
	local, host, ok := strings.Cut(address, "@")
	if !ok || local == "" || host == "" {
		return "•••"
	}
	return string([]rune(local)[:1]) + "•••@" + string([]rune(host)[:1]) + "•••"
}
