package core

import (
	"context"
	"net/url"
	"strconv"
)

// A zero value keeps the complete response for clients that do not request
// lazy imports. In brief mode, only notifications need the book metadata.
type importView struct {
	brief, paged, history bool
	target                string
	page                  int64
}

const importPageSize = 50

func (a *App) importPage(ctx context.Context, u user, q url.Values) (M, error) {
	if u.ID == 0 || a.ownerID.Load() == 0 || !among(u.Role, "manager", "owner") || u.Role == "owner" && u.ID != a.ownerID.Load() {
		return nil, forbidden
	}
	page, err := strconv.ParseUint(first(q.Get("page"), "0"), 10, 31)
	if err != nil || !among(q.Get("tab"), "", "all", "history") || len(q.Get("target")) > 128 {
		return nil, invalid
	}
	filter := importView{paged: true, history: q.Get("tab") == "history", target: q.Get("target"), page: int64(page)}
	view := M{"pending": 0, "filtered": 0, "index": 0, "pages": 0}
	if err := a.receptionState(ctx, u, view, nil, filter); err != nil {
		return nil, err
	}
	view["items"] = view["deliveries"]
	delete(view, "deliveries")
	delete(view, "reception")
	return view, nil
}

// Limit the previous 100 deliveries across all managed destinations before
// applying the destination filter. Never apply this limit to pending decisions.
// The counts, last page and cards come from one SQLite statement, including
// when another session just removed the last entry on the requested page.
const importRows = `WITH eligible AS (
 SELECT i.request_id,i.target,i.status,i.updated,i.error FROM imports i
 WHERE i.target IN (SELECT value FROM json_each(?1))
 AND (i.target IN (SELECT s.id` + receivingServers + `AND s.manager=?2)
 OR (?3=1 AND i.target IN (SELECT value FROM json_each(?4)))))
 , history AS (
 SELECT * FROM eligible WHERE status<>'offered'
 ORDER BY updated DESC,request_id DESC,target LIMIT 100
 ), inbox AS (
 SELECT * FROM eligible WHERE status='offered' UNION ALL SELECT * FROM history)`

const importBooks = `
 LEFT JOIN requests r ON r.id=i.request_id LEFT JOIN books b ON b.id=r.book_id
 ORDER BY i.status='offered' DESC,i.updated DESC,i.request_id DESC,i.target`

const importCardFields = `i.request_id AS request,i.target,i.status,i.updated,i.error,b.data,r.format,r.category`

func (f importView) rows(ctx context.Context, a *App, u user, active, notified []string, view M) ([]M, error) {
	params := []any{encoded(active), u.ID, u.ID == a.ownerID.Load(), encoded(defs.Targets)}
	switch {
	case f.brief:
		const count = "SELECT count(*) AS pending FROM eligible WHERE status='offered'"
		query := importRows + " " + count
		if len(notified) != 0 {
			params = append(params, encoded(notified))
			query = importRows + `
 SELECT totals.pending,` + importCardFields + `
 FROM (` + count + `) totals
 LEFT JOIN inbox i ON i.target IN (SELECT value FROM json_each(?5))
 AND i.status IN ('offered','delivered','accepted','failed','confirmed')` + importBooks
		}
		rows, err := a.query(ctx, query, params...)
		if err == nil && len(rows) > 0 {
			view["pendingImports"] = number(rows[0]["pending"])
		}
		return rows, err
	case f.paged:
		query := importRows + `, filtered AS (
 SELECT * FROM inbox WHERE ?5='' OR target=?5
 ), candidates AS (
 SELECT * FROM filtered WHERE (status<>'offered')=?6
 ), totals AS (
 SELECT (SELECT count(*) FROM eligible WHERE status='offered') AS pending,
 (SELECT count(*) FROM filtered WHERE status='offered') AS filtered,
 (SELECT count(*) FROM candidates) AS total
 ), bounds AS (
 SELECT *,min(?7,max(0,(total-1)/?8)) AS page FROM totals
 ), portion AS (
 SELECT * FROM candidates ORDER BY updated DESC,request_id DESC,target
 LIMIT ?8 OFFSET (SELECT page*?8 FROM bounds)
 )
 SELECT pending,filtered,total,page,` + importCardFields + `
 FROM bounds LEFT JOIN portion i ON 1` + importBooks
		rows, err := a.query(ctx, query, append(params, f.target, f.history, f.page, importPageSize)...)
		if err == nil && len(rows) > 0 {
			row := rows[0]
			view["pending"], view["filtered"], view["index"] = row["pending"], row["filtered"], row["page"]
			view["pages"] = (number(row["total"]) + importPageSize - 1) / importPageSize
		}
		return rows, err
	default:
		return a.query(ctx, importRows+" SELECT "+importCardFields+" FROM inbox i"+importBooks, params...)
	}
}

func pendingImports(community M) int {
	if n, ok := community["pendingImports"]; ok {
		return int(number(n))
	}
	n := 0
	for _, item := range asList(community["deliveries"]) {
		if obj(item)["status"] == "offered" {
			n++
		}
	}
	return n
}
