package core

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/url"
	"strings"
	"time"
)

const resetPrefix = "LV-"
const resetTTL = 20 * time.Minute
const localActive = `u.enabled=1 AND NOT EXISTS (SELECT 1 FROM library_accounts WHERE user_id=u.id)
 AND NOT EXISTS (SELECT 1 FROM oidc_identities WHERE user_id=u.id AND managed=1)`

func resetMail(name, code string) (mailContent, error) {
	const heading = "Votre mot de passe provisoire"
	body := []string{"Bonjour " + name + ",", "Sur votre page de connexion habituelle, choisissez votre compte Lectivane et saisissez ce mot de passe provisoire. Vous aurez ensuite à définir votre mot de passe personnel."}
	const closing = "Valable 20 minutes, à usage unique"
	const safety = "Ne communiquez ce code à personne. Si vous n’avez pas demandé ce changement, ignorez ce message et prévenez votre administrateur. Votre mot de passe actuel reste valable."
	var html bytes.Buffer
	err := mailLayout.Execute(&html, M{"Heading": heading, "Body": body, "Code": code, "Closing": closing, "Signature": []string{safety, "Lectivane"}})
	return mailContent{Subject: "Lectivane · " + heading, Plain: strings.Join([]string{heading, strings.Join(body, "\n"), code, closing, safety, "Lectivane"}, "\n\n"), HTML: html.String()}, err
}

func (a *App) sendPasswordReset(ctx context.Context, u user, id int64, confirmed string) error {
	var manager bool
	if err := a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM community_managers WHERE user_id=?)", id).Scan(&manager); err != nil || manager || u.Admin != 1 || u.ID == id {
		return forbidden
	}
	return a.deliverReset(ctx, id, confirmed, false)
}

// Keep SMTP latency, delivery errors and account eligibility out of the public
// response. Never send to an address from the request or the e-reader field.
func (a *App) requestRecovery(handle string) {
	if handle == "" || len(handle) > 254 {
		return
	}
	select {
	case a.recoverySlots <- struct{}{}:
	default:
		return
	}
	a.wg.Go(func() {
		defer func() { <-a.recoverySlots }()
		ctx, cancel := context.WithTimeout(a.ctx, 45*time.Second)
		defer cancel()
		var id int64
		var address string
		err := a.db.QueryRowContext(ctx, `SELECT min(u.id),min(r.address) FROM users u JOIN recipients r ON u.id=r.user_id
		 WHERE (u.name=? OR r.address=? COLLATE NOCASE) AND `+localActive+`
		 HAVING count(*)=1`, handle, handle).Scan(&id, &address)
		if err == nil {
			_ = a.deliverReset(ctx, id, address, true)
		}
	})
}

func recoveryMail(name, code, base string) (mailContent, error) {
	const heading = "Réinitialiser mon mot de passe"
	const closing = "Valable 20 minutes, à usage unique"
	const safety = "Si vous n’avez pas demandé ce changement, ignorez ce message. Votre mot de passe reste inchangé."
	body := []string{"Bonjour " + name + ",", "Sur votre page de connexion Lectivane, saisissez votre identifiant et utilisez ce code à la place du mot de passe. Vous pourrez alors en choisir un nouveau."}
	link := ""
	if trusted, e := mailLinkBase(base); e == nil && trusted != "" {
		link = trusted + "/connexion?reset=1#" + url.Values{"reset": {code}, "name": {name}}.Encode()
	}
	var html bytes.Buffer
	err := mailLayout.Execute(&html, M{"Heading": heading, "Body": body, "Code": code, "ResetURL": link, "Closing": closing, "Signature": []string{safety, "Lectivane"}})
	lines := []string{heading, strings.Join(body, "\n"), code}
	if link != "" {
		lines = append(lines, link)
	}
	return mailContent{Subject: "Lectivane · " + heading, Plain: strings.Join(append(lines, closing, safety), "\n\n"), HTML: html.String()}, err
}

func (a *App) deliverReset(ctx context.Context, id int64, confirmed string, self bool) error {
	key := "reset:" + text(id)
	if _, busy := a.synchronizing.LoadOrStore(key, true); busy {
		return conflict("Un envoi est déjà en cours pour ce compte.")
	}
	defer a.synchronizing.Delete(key)
	c := a.config("smtp")
	if !yes(c["enabled"]) {
		return bad("Activez l’envoi par mail dans Connexions.")
	}
	var name, address, stored string
	err := a.db.QueryRowContext(ctx, `SELECT u.name,coalesce(r.address,''),u.password FROM users u LEFT JOIN recipients r ON u.id=r.user_id WHERE u.id=? AND `+localActive, id).Scan(&name, &address, &stored)
	if errors.Is(err, sql.ErrNoRows) {
		return forbidden
	}
	if err != nil {
		return err
	}
	if !email(address) || kindleAddress(address) {
		return bad("Ce compte doit avoir une adresse e-mail personnelle pour recevoir un mot de passe provisoire.")
	}
	stale := conflict("Le compte ou l’adresse a changé. Rouvrez la fiche de l’utilisateur.")
	if confirmed != address {
		return stale
	}
	if self {
		var blocked bool
		if err = a.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM password_resets WHERE user_id=? AND expires>?)
		 OR EXISTS(SELECT 1 FROM recipients WHERE user_id=? AND device=? COLLATE NOCASE)`, id, now(), id, address).Scan(&blocked); err != nil || blocked {
			return err
		}
	}
	code := resetPrefix + rand.Text()
	var content mailContent
	if self {
		content, err = recoveryMail(name, code, str(c, "linkBase"))
	} else {
		content, err = resetMail(name, code)
	}
	if err != nil {
		return err
	}
	if err = smtpDelivery(ctx, c, address, nil, "", content); err != nil {
		return err
	}
	// Do not hold a write lock during SMTP or invalidate an earlier code on failure.
	res, err := a.writer.ExecContext(ctx, `INSERT INTO password_resets(user_id,token_hash,expires)
 SELECT u.id,?,? FROM users u JOIN recipients r ON r.user_id=u.id
 WHERE u.id=? AND u.name COLLATE BINARY=? AND u.password=? AND r.address=? AND `+localActive+`
 ON CONFLICT(user_id) DO UPDATE SET token_hash=excluded.token_hash,expires=excluded.expires`,
		digest(code), time.Now().Add(resetTTL).UnixMilli(), id, name, stored, address)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return stale
	}
	return nil
}

const resetUser = `SELECT u.id FROM users u JOIN password_resets p ON p.user_id=u.id
 WHERE u.name=? AND p.token_hash=? AND p.expires>? AND ` + localActive

func (a *App) validReset(ctx context.Context, name, code string) (bool, error) {
	var valid bool
	err := a.db.QueryRowContext(ctx, "SELECT EXISTS("+resetUser+")", strings.TrimSpace(name), digest(code), now()).Scan(&valid)
	return valid, err
}

func (a *App) completePasswordReset(ctx context.Context, in input) error {
	invalidCode := fail{401, "Mot de passe provisoire invalide ou expiré. Demandez un nouvel envoi."}
	valid, err := a.validReset(ctx, in.Name, in.Token)
	if err != nil {
		return err
	}
	if !valid {
		return invalidCode
	}
	if strings.EqualFold(strings.TrimSpace(in.Password), in.Token) {
		return bad("Choisissez un mot de passe personnel différent du mot de passe provisoire.")
	}
	hash, err := password(in.Password, random())
	if err != nil {
		return err
	}
	// Revalidate after hashing, under the write lock. The password update
	// invalidates this token in the same transaction as session revocation.
	return a.write(ctx, func(tx *sql.Tx) error {
		var id int64
		err := tx.QueryRow(resetUser, strings.TrimSpace(in.Name), digest(in.Token), now()).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return invalidCode
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE users SET password=? WHERE id=?", hash, id); err != nil {
			return err
		}
		_, err = tx.Exec("DELETE FROM sessions WHERE user_id=?", id)
		return err
	})
}
