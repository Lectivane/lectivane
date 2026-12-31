package core

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"
)

// The session view needs these four settings together. Read their primary
// keys in the same statement, without retaining any personal data between
// requests. A missing row on the left represents a revoked account.
type readerOverview struct {
	language          string
	policy, recipient M
	paused            bool
}

const readerOverviewSQL = `SELECT coalesce(l.language,''), coalesce(p.rules,'{}'), coalesce(p.daily,0),
 coalesce(r.address,''), coalesce(r.device,''), coalesce(r.automatic,0), n.user_id IS NOT NULL
 FROM users u
 LEFT JOIN reading_languages l ON l.user_id=u.id
 LEFT JOIN policies p ON p.user_id=u.id
 LEFT JOIN recipients r ON r.user_id=u.id
 LEFT JOIN notification_watch_pauses n ON n.user_id=u.id
 WHERE u.id=? AND u.enabled=1`

func (s *Store) readerOverview(ctx context.Context, uid int64) (readerOverview, error) {
	var v readerOverview
	var rules, address, device string
	var daily int64
	var automatic bool
	err := s.db.QueryRowContext(ctx, readerOverviewSQL, uid).Scan(&v.language, &rules, &daily, &address, &device, &automatic, &v.paused)
	if errors.Is(err, sql.ErrNoRows) {
		return v, unauthorized
	}
	if err != nil {
		return v, err
	}
	v.language = first(v.language, "any")
	v.policy = M{"rules": decode(rules), "daily": daily}
	v.recipient = M{"address": address, "device": device, "automatic": automatic}
	return v, nil
}

func (a *App) readerState(ctx context.Context, u user, overview readerOverview, m M) error {
	enabled := obj(overview.policy["rules"])["shelf"] != false
	m["shelfEnabled"] = enabled
	device, err := a.koboSummaryFor(ctx, u.ID, enabled)
	if err != nil {
		return err
	}
	m["kobo"] = device
	if overview.paused {
		m["watchesPaused"] = true
	}
	for k, q := range map[string]string{
		"shelf":   `SELECT s.state,b.data FROM reader_shelf s JOIN books b ON b.id=s.book_id WHERE s.user_id=? ORDER BY s.updated DESC`,
		"watches": `SELECT s.format,s.attempts,b.data FROM availability_watches s JOIN books b ON b.id=s.book_id WHERE s.user_id=? AND s.sent IS NULL ORDER BY s.created DESC`,
	} {
		if k == "shelf" && !enabled {
			continue
		}
		rows, err := a.query(ctx, q, u.ID)
		if err != nil {
			return err
		}
		for _, item := range rows {
			item["book"] = visible(decode(item["data"]))
			delete(item, "data")
		}
		m[k] = rows
	}
	return nil
}

func (a *App) setShelf(ctx context.Context, u user, b M) error {
	id, state := str(b, "id"), str(b, "state")
	if id == "" || len(id) > 500 || !among(state, "want", "read", "remove") {
		return invalid
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		var allowed bool
		if err := tx.QueryRow(`SELECT NOT EXISTS(SELECT 1 FROM policies WHERE user_id=?1 AND json_extract(rules,'$.shelf')=0) AND EXISTS(SELECT 1 FROM books WHERE id=?2)`, u.ID, id).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return forbidden
		}
		if state == "remove" {
			_, err := tx.Exec("DELETE FROM reader_shelf WHERE user_id=? AND book_id=?", u.ID, id)
			return err
		}
		_, err := tx.Exec("INSERT OR REPLACE INTO reader_shelf VALUES(?,?,?,?)", u.ID, id, state, now())
		return err
	})
}

func (a *App) watchAvailability(ctx context.Context, u user, b M) error {
	id, f := str(b, "id"), str(b, "format")
	if id == "" || len(id) > 500 || !among(f, "book", "audio") {
		return invalid
	}
	if yes(b["remove"]) {
		return a.exec(ctx, "DELETE FROM availability_watches WHERE user_id=? AND book_id=? AND format=?", u.ID, id, f)
	}
	book, err := a.book(ctx, id)
	if err != nil || !slices.Contains(stringsOf(book["formats"]), f) {
		return missing
	}
	if !a.on("smtp") {
		return bad("L’administrateur doit activer l’envoi par mail.")
	}
	if !email(str(a.recipient(u.ID), "address")) {
		return bad("Renseignez votre adresse e-mail personnelle dans Mon profil.")
	}
	if a.availableOrigin(ctx, u.ID, id, f) != "" {
		return conflict("Ce format est déjà disponible en bibliothèque.")
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow("SELECT count(*) FROM availability_watches WHERE user_id=? AND sent IS NULL", u.ID).Scan(&n); err != nil {
			return err
		}
		if n >= 200 {
			return bad("Vous avez déjà 200 alertes actives.")
		}
		_, err := tx.Exec(`INSERT INTO availability_watches(user_id,book_id,format,created) VALUES(?,?,?,?) ON CONFLICT(user_id,book_id,format) DO UPDATE SET created=excluded.created,attempts=0,next_try=0,sent=NULL WHERE availability_watches.sent IS NOT NULL`, u.ID, id, f, now())
		return err
	})
}

// An accepted upload or a manual mark is not proof of a file. Remote
// libraries qualify only once synchronized, local copies after verification.
func (a *App) availableOrigin(ctx context.Context, uid int64, id, format string) string {
	rows, err := a.query(ctx, `SELECT l.origin,m.id FROM books b JOIN library l JOIN books m ON m.id=l.book_id WHERE b.id=? AND l.format=? AND l.origin NOT LIKE 'personal:%' AND `+sameBookSQL+` ORDER BY l.origin='local'`, id, format)
	if err != nil {
		return ""
	}
	for _, r := range rows {
		origin := str(r, "origin")
		if a.ownerID != 0 {
			who := user{ID: uid}
			if uid == a.ownerID {
				who.Admin = 1
			}
			files, e := a.availableFiles(ctx, who, origin, str(r, "id"), format)
			if e != nil || len(files) == 0 {
				continue
			}
		}
		if origin == "local" {
			files, _ := a.localCopies(ctx)
			if files[format+":"+str(r, "id")] {
				return "Lectivane"
			}
		} else if libraryID(origin) && a.on(origin) {
			return libraryName(origin, a.config(origin))
		}
	}
	return ""
}

func availabilityMail(book M, f, origin string) (mailContent, error) {
	title, author := mailLine(str(book, "title")), mailLine(str(book, "author"))
	kind := "livre numérique"
	if f == "audio" {
		kind = "livre audio"
	} else if k := genreKind(str(book, "genre")); k == "manga" {
		kind = "manga"
	} else if k == "bd" {
		kind = "bande dessinée"
	}
	heading := "Disponible en bibliothèque"
	lines := []string{"« " + title + " » de " + author + " est maintenant disponible dans " + origin + " au format " + kind + ".", "Ouvrez Lectivane et recherchez ce titre dans la bibliothèque. Vous recevez ce message à la suite de votre demande d’alerte."}
	var html bytes.Buffer
	err := mailLayout.Execute(&html, M{"Heading": heading, "Body": lines, "Closing": "Bonne découverte !", "Signature": []string{"L’équipe Lectivane"}})
	return mailContent{Subject: limit("Lectivane · Disponible · "+title, 180), HTML: html.String(), Plain: heading + "\n\n" + strings.Join(lines, "\n\n")}, err
}

func (a *App) sendAvailability(ctx context.Context) {
	if a.cfg.Offline || !a.on("smtp") {
		return
	}
	a.deliverWatches(ctx, func(ctx context.Context, addr string, msg mailContent) error {
		cfg := combine(defs.Mail, a.config("smtp"))
		if !yes(cfg["enabled"]) {
			return forbidden
		}
		return smtpDelivery(ctx, cfg, addr, nil, "", msg)
	})
}

func (a *App) deliverWatches(ctx context.Context, send func(context.Context, string, mailContent) error) {
	rows, err := a.query(ctx, `SELECT s.user_id,s.book_id,s.format,s.created,s.attempts,b.data FROM availability_watches s JOIN users u ON u.id=s.user_id JOIN books b ON b.id=s.book_id WHERE s.sent IS NULL AND s.next_try<=? AND u.enabled=1
 AND NOT EXISTS(SELECT 1 FROM notification_watch_pauses n WHERE n.user_id=s.user_id)
 AND EXISTS(SELECT 1 FROM library l JOIN books m ON m.id=l.book_id WHERE l.format=s.format AND l.origin NOT LIKE 'personal:%' AND `+sameBookSQL+`) ORDER BY s.next_try,s.created LIMIT 40`, now())
	if err != nil {
		return
	}
	for _, row := range rows {
		if ctx.Err() != nil {
			return
		}
		uid, id, f := number(row["user_id"]), str(row, "book_id"), str(row, "format")
		origin := a.availableOrigin(ctx, uid, id, f)
		address := str(a.recipient(uid), "address")
		args := []any{uid, id, f, row["created"]}
		const where = ` WHERE user_id=? AND book_id=? AND format=? AND created=? AND sent IS NULL`
		if origin == "" || !email(address) {
			_ = a.exec(ctx, "UPDATE availability_watches SET next_try=?"+where, append([]any{now() + 600000}, args...)...)
			continue
		}
		msg, e := availabilityMail(decode(row["data"]), f, origin)
		if e != nil {
			continue
		}
		res, e := a.writer.ExecContext(ctx, "UPDATE availability_watches SET next_try=?"+where+" AND next_try<=? AND NOT EXISTS(SELECT 1 FROM notification_watch_pauses WHERE user_id=?)", append(append([]any{now() + 300000}, args...), now(), uid)...)
		if e != nil {
			continue
		}
		if n, _ := res.RowsAffected(); n != 1 {
			continue
		}
		job, cancel := context.WithTimeout(ctx, 60*time.Second)
		e = send(job, address, msg)
		cancel()
		if e == nil {
			_ = a.exec(context.WithoutCancel(ctx), "UPDATE availability_watches SET sent=?"+where, append([]any{now()}, args...)...)
		} else {
			delay := int64(300000) << min(number(row["attempts"]), 7)
			_ = a.exec(ctx, "UPDATE availability_watches SET attempts=attempts+1,next_try=?"+where, append([]any{now() + delay}, args...)...)
		}
		a.refreshAccount(uid)
	}
}
