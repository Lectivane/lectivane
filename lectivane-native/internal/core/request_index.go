package core

import (
	"context"
	"slices"
)

// Every read of requests, including counts, deliveries and the short index,
// must use the same authorization predicate. Deposits have a separate inbox.
func requestScope(u user) (string, []any) {
	managerID := int64(-2)
	if u.Role == "manager" {
		managerID = u.ID
	}
	return " WHERE r.source IS NOT 'deposit' AND ((?=1 AND r.responsible<=0) OR r.user_id=? OR r.responsible=?)", []any{u.Admin, u.ID, managerID}
}

// Outside the requests and download pages the client needs counters, links,
// provisional volumes and notices. No need to load recipient addresses, build
// menus or deserialize the complete book for every historical request.
func (a *App) requestIndex(ctx context.Context, u user, configs map[string]M) ([]M, error) {
	scope, args := requestScope(u)
	rows, err := a.query(ctx, `SELECT r.id,r.status,r.user_id,r.updated,r.format,r.book_id,
 a.phase AS selection,
 CASE WHEN r.status IN ('pending','waiting','failed') AND json_extract(b.data,'$.provisional')=1 THEN b.data END AS provisional,
 CASE WHEN r.status='waiting' AND a.label=? THEN 1
 WHEN r.status='done' AND coalesce(r.filename,'')='' AND EXISTS(SELECT 1 FROM outputs WHERE request_id=r.id) THEN 1 ELSE 0 END AS notice
 FROM requests r JOIN books b ON b.id=r.book_id JOIN users u ON u.id=r.user_id
 LEFT JOIN autoselect a ON a.request_id=r.id`+scope+` ORDER BY r.updated DESC,r.id DESC`, append([]any{packReview}, args...)...)
	if err != nil || len(rows) == 0 {
		return rows, err
	}
	deliveries, err := a.requestDeliveries(ctx, scope, args)
	if err != nil {
		return nil, err
	}
	candidates := []int64{}
	for _, r := range rows {
		id := number(r["id"])
		if yes(r["notice"]) {
			candidates = append(candidates, id)
		}
		if r["provisional"] != nil {
			r["book"] = visible(decode(r["provisional"]))
		}
		if items := deliveries[id]; len(items) > 0 {
			r["imports"] = items
			for _, item := range items {
				r["updated"] = max(number(r["updated"]), number(item["updated"]))
			}
		}
	}
	if len(candidates) == 0 {
		return rows, nil
	}
	// Only potential notices require a full permission check. Use the same
	// reviewer, expiry, priority and torrent rules as the actual task cards.
	if configs == nil {
		configs, err = a.requestConfigs(ctx, u)
		if err != nil {
			return nil, err
		}
	}
	detailed, err := a.requestDetails(ctx, u, configs, scope+" AND r.id IN (SELECT value FROM json_each(?))", append(args, encoded(candidates)))
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]M, len(detailed))
	for _, r := range detailed {
		byID[number(r["id"])] = r
	}
	for _, r := range rows {
		d := byID[number(r["id"])]
		if d != nil && d["bookNotice"] != nil && d["status"] == r["status"] && str(obj(d["book"]), "id") == str(r, "book_id") && d["format"] == r["format"] {
			r["bookNotice"] = d["bookNotice"]
			r["canPickTorrent"] = yes(d["canPickTorrent"])
		}
	}
	return rows, nil
}

func taskReference(r M) M {
	ref := M{"id": r["id"], "status": r["status"]}
	if book := obj(r["book"]); yes(book["provisional"]) && str(book, "seriesId") != "" {
		ref["book"] = M{"title": book["title"], "provisional": true, "seriesId": book["seriesId"], "seriesNumber": book["seriesNumber"]}
		ref["format"] = r["format"]
	}
	if r["bookNotice"] != nil {
		ref["bookNotice"], ref["bookId"], ref["format"] = r["bookNotice"], r["book_id"], r["format"]
		ref["canPickTorrent"] = r["canPickTorrent"]
		items, _ := r["imports"].([]M)
		ref["deliveryFailed"] = slices.ContainsFunc(items, func(item M) bool { return item["status"] == "failed" })
	}
	return ref
}
