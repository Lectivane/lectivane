package core

import (
	"bytes"
	"context"
	"database/sql"
	"net"
	"net/http"
	"strings"
	"time"
)

// A delegated administrator may follow their own requests and those explicitly
// routed to their services. A central webhook never receives a delegated request.
const noticeScope = `r.source IS NOT 'deposit' AND
 ((n.central AND r.responsible=0) OR (n.manager AND r.responsible=n.user_id)
 OR (n.user_id>0 AND r.user_id=n.user_id))
 AND json_extract(n.config,'$.enabled')=1
 AND (n.channel<>'email' OR EXISTS(SELECT 1 FROM services WHERE id='smtp' AND json_extract(config,'$.enabled')=1))`

func queueNotification(tx *sql.Tx, id int64, event string) error {
	_, err := tx.Exec(`INSERT INTO outbox(route,payload)
 SELECT n.route,json_object('event',?1,'id',r.id,'title',json_extract(b.data,'$.title'),
 'author',json_extract(b.data,'$.author'),'format',r.format,'user',u.name,
 'source',CASE WHEN n.central OR r.responsible=n.user_id THEN r.source END,'time',?3)
 FROM requests r JOIN books b ON b.id=r.book_id JOIN users u ON u.id=r.user_id
 JOIN notification_routes n WHERE r.id=?2 AND `+noticeScope+`
 AND EXISTS(SELECT 1 FROM json_each(n.config,'$.events') WHERE value=?1)`, event, id, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

func (a *App) event(ctx context.Context, id int64, event string) {
	_ = a.write(ctx, func(tx *sql.Tx) error { return queueNotification(tx, id, event) })
}

func (a *App) dispatchNotifications(ctx context.Context) {
	if a.cfg.Offline {
		return
	}
	for _, ch := range noticeChannels {
		key := "notification:" + ch.id
		if a.busy(key) {
			continue
		}
		rows, err := a.query(ctx, `SELECT o.id,o.route,o.payload,o.attempts FROM outbox o
 LEFT JOIN notification_channels n ON n.id=o.route
 WHERE o.after<=? AND coalesce(n.channel,'webhook')=? ORDER BY o.id LIMIT 1`, now(), ch.id)
		if err == nil && len(rows) > 0 {
			a.job(key, func(ctx context.Context) { a.deliverNotice(ctx, ch, rows[0]) })
		}
	}
}

func (a *App) deliverNotice(ctx context.Context, ch noticeChannel, row M) {
	payload := decode(row["payload"])
	// Re-read the live grant, request, and destination. Stale work cannot be
	// redirected to a different account or transport after editing a channel.
	var rows []M
	var err error
	if noticeByKey(str(payload, "event")).tab != "" {
		rows, err = a.confirmationRoutes(ctx, ch, row, payload)
		// Do not forward internal references, reader identities or server URLs.
		payload = onlyFields(payload, "event", "time")
	} else {
		rows, err = a.query(ctx, `SELECT n.*,p.address FROM outbox o JOIN notification_routes n ON n.route=o.route
 JOIN requests r ON r.id=? LEFT JOIN recipients p ON p.user_id=n.user_id
 WHERE o.id=? AND o.payload=? AND o.route=? AND n.channel=? AND `+noticeScope+
			` AND EXISTS(SELECT 1 FROM json_each(n.config,'$.events') WHERE value=?)`,
			payload["id"], row["id"], row["payload"], row["route"], ch.id, payload["event"])
	}
	if err != nil {
		return
	}
	const match = " WHERE id=? AND route=? AND payload=?"
	args := []any{row["id"], row["route"], row["payload"]}
	if len(rows) == 0 {
		_ = a.exec(ctx, "DELETE FROM outbox"+match, args...)
		return
	}
	route := rows[0]
	job, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	err = ch.send(job, a, route, payload)
	if ctx.Err() != nil {
		return
	}
	var problem any
	if err != nil {
		problem = safeError(err)
	}
	attempts := number(row["attempts"])
	_ = a.write(ctx, func(tx *sql.Tx) error {
		var res sql.Result
		var e error
		if err == nil || attempts >= 4 {
			res, e = tx.Exec("DELETE FROM outbox"+match, args...)
		} else {
			res, e = tx.Exec("UPDATE outbox SET attempts=attempts+1,after=?"+match, append([]any{now() + (15000 << attempts)}, args...)...)
		}
		if e != nil {
			return e
		}
		if n, e := res.RowsAffected(); e != nil || n != 1 {
			return e
		}
		if number(route["route"]) == 0 {
			_, e = tx.Exec("UPDATE services SET synced=?,problem=? WHERE id='webhook' AND config=?", now(), problem, route["config"])
		} else {
			_, e = tx.Exec("UPDATE notification_channels SET synced=?,problem=? WHERE id=?", now(), problem, route["route"])
		}
		return e
	})
	a.notify("refresh")
}

var managerHookClient = &http.Client{
	Transport: &http.Transport{DialContext: func(ctx context.Context, network, target string) (net.Conn, error) {
		return dialWebAddress(ctx, network, target, false)
	}, DisableKeepAlives: true, DisableCompression: true, TLSHandshakeTimeout: 10 * time.Second, MaxResponseHeaderBytes: 32768},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func sendNoticeHook(ctx context.Context, a *App, route, payload M) error {
	c := decode(route["config"])
	client := a.client
	if number(route["route"]) != 0 {
		if err := noticeDestination(str(c, "url"), true); err != nil {
			return err
		}
		client = managerHookClient
	}
	h := headers{"Content-Type": "application/json"}
	if key := str(c, "token"); key != "" {
		h["Authorization"] = "Bearer " + key
	}
	res, err := httpRequest(ctx, client, "POST", str(c, "url"), h, strings.NewReader(encoded(payload)))
	if err != nil {
		return err
	}
	_ = res.Body.Close()
	return nil
}

func sendNoticeMail(ctx context.Context, a *App, route, payload M) error {
	smtp := combine(defs.Mail, a.config("smtp"))
	if !yes(smtp["enabled"]) || !email(str(route, "address")) {
		return bad("Vérifiez le serveur SMTP et votre adresse personnelle.")
	}
	lang := a.interfaceLanguage(ctx, user{ID: number(route["user_id"])})
	msg, err := noticeMessage(lang, payload, yes(route["central"]) || yes(route["manager"]))
	if err != nil {
		return err
	}
	return smtpDelivery(ctx, smtp, str(route, "address"), nil, "", msg)
}

func noticeMessage(lang string, payload M, admin bool) (mailContent, error) {
	event := noticeByKey(str(payload, "event"))
	if event.title(admin) == "" {
		return mailContent{}, invalid
	}
	heading := interfaceText(lang, event.title(admin))
	if event.tab != "" {
		return noticeContent(lang, heading, "Lectivane · "+heading, []string{interfaceText(lang, "Ouvrez la cloche dans Lectivane, puis « À valider » pour répondre.")})
	}
	title := mailLine(limit(payload["title"], 300))
	details := "« " + title + " »"
	if author := mailLine(limit(payload["author"], 160)); author != "" {
		details += " · " + author
	}
	request := interfaceText(lang, "Demande") + " n° " + text(number(payload["id"]))
	if admin {
		request += " · " + mailLine(limit(payload["user"], 80))
	}
	return noticeContent(lang, heading, limit("Lectivane · "+heading+" · "+title, 160), []string{details, request})
}

func noticeContent(lang, heading, subject string, lines []string) (mailContent, error) {
	var body bytes.Buffer
	err := mailLayout.Execute(&body, M{"Language": lang, "Heading": heading, "Body": lines, "Signature": []string{"Lectivane"}})
	return mailContent{Subject: subject, HTML: body.String(), Plain: heading + "\n\n" + strings.Join(lines, "\n")}, err
}
