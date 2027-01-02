package core

import (
	"context"
	"database/sql"
	"time"
)

// Each pending action has exactly one recipient. Route zero belongs to the
// owner. A manager's private webhook must never receive another inbox.
const confirmationScope = `r.recipient=CASE WHEN n.route=0 THEN (SELECT user_id FROM instance_owner) ELSE n.user_id END
 AND (n.central OR n.manager) AND (r.expires IS NULL OR r.expires>?)
 AND json_extract(n.config,'$.enabled')=1
 AND (n.channel<>'email' OR EXISTS(SELECT 1 FROM services WHERE id='smtp' AND json_extract(config,'$.enabled')=1))
 AND EXISTS(SELECT 1 FROM json_each(n.config,'$.events') WHERE value=r.event)`

func queueConfirmation(tx *sql.Tx, event, ref string) error {
	_, err := tx.Exec(`INSERT INTO outbox(route,payload)
 SELECT n.route,json_object('event',r.event,'time',?,'reviewRef',r.ref,'reviewTime',r.updated)
 FROM notification_reviews r JOIN notification_routes n WHERE r.event=? AND r.ref=? AND `+confirmationScope,
		time.Now().UTC().Format(time.RFC3339Nano), event, ref, now())
	return err
}

func (a *App) confirmationRoutes(ctx context.Context, ch noticeChannel, row, payload M) ([]M, error) {
	return a.query(ctx, `SELECT n.*,p.address FROM outbox o JOIN notification_routes n ON n.route=o.route
 JOIN notification_reviews r ON r.event=? AND r.ref=? AND (r.updated=? OR r.event='plex_requested')
 LEFT JOIN recipients p ON p.user_id=n.user_id
 WHERE o.id=? AND o.payload=? AND o.route=? AND n.channel=? AND `+confirmationScope,
		payload["event"], payload["reviewRef"], payload["reviewTime"], row["id"], row["payload"], row["route"], ch.id, now())
}

func (a *App) confirmationInbox(ctx context.Context, u user, lang string) ([]M, error) {
	if a.ownerID.Load() == 0 || !among(u.Role, "owner", "manager") {
		return nil, nil
	}
	reviews, err := a.query(ctx, `SELECT event,ref,title,updated FROM notification_reviews
 WHERE recipient=? AND (expires IS NULL OR expires>?) ORDER BY updated DESC,event,ref`, u.ID, now())
	if err != nil {
		return nil, err
	}
	items := make([]M, 0, len(reviews))
	for _, r := range reviews {
		e := noticeByKey(str(r, "event"))
		if e.tab == "" || !e.available(u, true) {
			continue
		}
		item := M{"label": interfaceText(lang, e.label), "title": r["title"], "updated": r["updated"], "tab": e.tab}
		// Only the library review needs an ID to open its own approval dialog.
		if e.key == "library_proposed" {
			item["library"] = r["ref"]
		}
		items = append(items, item)
	}
	return items, nil
}
