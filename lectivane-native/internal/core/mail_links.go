package core

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

const mailLinkLifetime = 48 * time.Hour

var mailLinkToken = regexp.MustCompile("^[0-9a-f]{64}$")

// An address set by the owner is the only source of links sent by the worker.
// In particular, never infer it from a request's Host or forwarded headers.
func mailLinkBase(input string) (string, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 500 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || strings.ContainsAny(raw, "?#\\%") ||
		strings.HasSuffix(u.Host, ":") || (u.Port() != "" && (number(u.Port()) < 1 || number(u.Port()) > 65535)) {
		return "", bad("Indiquez l’adresse HTTPS de Lectivane sans chemin, par exemple https://lecture.exemple.fr.")
	}
	return "https://" + u.Host, nil
}

func allowMailLink(c M) bool {
	address := str(c, "address")
	return !yes(c["deviceDelivery"]) && str(c, "linkBase") != "" && email(address) && !strings.EqualFold(address, str(c, "device")) && !kindleAddress(address)
}

func (a *App) sendMailLink(ctx context.Context, c M, uid int64, book mailBook, requestID any, ref M) error {
	base, err := mailLinkBase(str(c, "linkBase"))
	if err != nil || !allowMailLink(c) {
		return forbidden
	}
	token := random()
	content, err := renderBookMail(a.config("mailTemplate"), book, base+"/#retrait="+token)
	if err != nil {
		return err
	}
	address := str(c, "address")
	hash := digest(token)
	err = a.exec(ctx, `INSERT INTO mail_links(token_hash,user_id,recipient_hash,request_id,file_ref,expires)
 VALUES(?,?,?,?,?,?)`, hash, uid, digest(address), requestID, encoded(ref), now()+mailLinkLifetime.Milliseconds())
	if err != nil {
		return err
	}
	if err = smtpDelivery(ctx, c, address, nil, "", content); err != nil {
		_ = a.exec(context.WithoutCancel(ctx), "DELETE FROM mail_links WHERE token_hash=?", hash)
	}
	return err
}

// The token is a locator, not authorization. Recheck the session, exact
// holding, recipient and current sharing rules on both preview and download.
func (a *App) mailLink(w http.ResponseWriter, r *http.Request, u user, key string, download bool) (M, error) {
	ctx := r.Context()
	w.Header().Set("Cache-Control", "private, no-store")
	unavailable := fail{404, "Ce lien a expiré ou n’est pas disponible pour ce compte. Connectez-vous avec le compte destinataire ou demandez un nouveau lien."}
	if !mailLinkToken.MatchString(key) {
		return nil, unavailable
	}
	link, err := a.one(ctx, `SELECT l.* FROM mail_links l JOIN users u ON u.id=l.user_id
 WHERE l.token_hash=? AND l.user_id=? AND u.enabled=1 AND l.expires>?`, digest(key), u.ID, now())
	if err != nil {
		return nil, unavailable
	}
	ref := decode(link["file_ref"])
	c := combine(a.config("smtp"), a.recipient(u.ID))
	if !yes(c["enabled"]) || !allowMailLink(c) || digest(str(c, "address")) != str(link, "recipient_hash") || !slices.Contains(stringsOf(c["formats"]), str(ref, "format")) {
		return nil, unavailable
	}
	var book M
	if id := number(link["request_id"]); id > 0 {
		row, e := a.requestRow(ctx, id)
		var sum string
		if e != nil || number(row["user_id"]) != u.ID || row["status"] != "done" || str(row, "filename") == "" ||
			row["format"] != ref["format"] || requestKind(row) == "review" || permission(obj(a.policy(u.ID)["rules"]), requestKind(row)) == "deny" ||
			a.db.QueryRowContext(ctx, "SELECT digest FROM checksums WHERE request_id=?", id).Scan(&sum) != nil || sum != str(ref, "checksum") {
			return nil, unavailable
		}
		if download {
			return nil, a.serveDownload(w, r, u, id)
		}
		book = decode(row["data"])
	} else {
		file, e := a.resolveLibraryFile(ctx, u, ref)
		if e != nil || namedServer(str(ref, "origin")) && !yes(file.config["shareMail"]) {
			return nil, unavailable
		}
		if download {
			_, err = a.sendLibraryFile(ctx, w, r, u, ref, false)
			return nil, err
		}
		book = a.displayEdition(ctx, decode(file.row["data"]), str(ref, "origin"), str(ref, "id"), str(ref, "format"))
	}
	return M{"title": book["title"], "author": book["author"], "expires": link["expires"]}, nil
}
