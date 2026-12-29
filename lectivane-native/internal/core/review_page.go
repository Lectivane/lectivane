package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

const reviewPageSize = 20
const reviewOrder = " ORDER BY a.confidence DESC,a.id DESC"

type inboxFilter struct {
	Approved bool   `json:"approved"`
	Minimum  int    `json:"minimum"`
	Engine   string `json:"engine"`
	Query    string `json:"query"`
	Page     int    `json:"page"`
}

// The ordinary view uses the mcp_by_status index. A text filter also needs
// the visible book fields, including accents and ligatures. Stream these in
// rank order, retaining only the requested page (or the last page if shorter).
func (f inboxFilter) matchingIDs(ctx context.Context, tx *sql.Tx, where string, args []any) ([]int64, int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id,
 coalesce(json_extract(b.data,'$.title'),''),coalesce(json_extract(b.data,'$.author'),''),
 coalesce(json_extract(a.changes,'$.title'),''),coalesce(json_extract(a.changes,'$.author'),''),
 coalesce(json_extract(a.changes,'$.genre'),''),coalesce(json_extract(a.changes,'$.collection'),''),
 coalesce(json_extract(b.data,'$.isbn'),'')`+mcpInbox+where+reviewOrder, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	ids := make([]int64, 0, reviewPageSize)
	count := 0
	for rows.Next() {
		var id int64
		var title, author, nextTitle, nextAuthor, genre, collection, isbn string
		if err := rows.Scan(&id, &title, &author, &nextTitle, &nextAuthor, &genre, &collection, &isbn); err != nil {
			return nil, 0, err
		}
		// Use the same redaction as the review cards, even when only counting.
		current := M{"title": title, "author": author, "isbn": isbn}
		fields := []string{mcpPublicField(current, "title"), mcpPublicField(current, "author"), nextTitle, nextAuthor, genre, collection, mcpPublicField(current, "isbn")}
		if !strings.Contains(canonical(strings.Join(fields, " ")), f.Query) {
			continue
		}
		if count/reviewPageSize <= f.Page {
			if count%reviewPageSize == 0 {
				ids = ids[:0]
			}
			ids = append(ids, id)
		}
		count++
	}
	return ids, count, rows.Err()
}

func (a *App) reviewPage(ctx context.Context, u user, b M) (M, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	if b["view"] == "progress" {
		return a.reviewControls(ctx, u, a.interfaceLanguage(ctx, u), nil, true)
	}
	var f inboxFilter
	if json.Unmarshal([]byte(encoded(b)), &f) != nil || f.Page < 0 || f.Minimum < 0 || f.Minimum > 100 ||
		!among(f.Engine, "", "mcp", "local") || utf8.RuneCountInString(f.Query) > 256 {
		return nil, invalid
	}
	f.Query = canonical(f.Query)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	// Keep counters, page boundaries and cards on the same database revision.
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var pending, applied int
	var last string
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE approved=0),count(*) FILTER(WHERE approved=1),
 coalesce((SELECT data FROM analysis_summary WHERE singleton=1),'{}') FROM mcp_annotations`).Scan(&pending, &applied, &last); err != nil {
		return nil, err
	}

	where := " WHERE a.approved=?"
	args := []any{f.Approved}
	if f.Engine != "" {
		where += " AND a.engine=?"
		args = append(args, f.Engine)
	}
	if f.Minimum > 0 {
		where += " AND a.confidence>=?"
		args = append(args, f.Minimum)
	}
	count := pending
	if f.Approved {
		count = applied
	}
	if f.Query != "" {
		ids, total, err := f.matchingIDs(ctx, tx, where, args)
		if err != nil {
			return nil, err
		}
		count = total
		where = " WHERE a.id IN (SELECT value FROM json_each(?))"
		args = []any{encoded(ids)}
	} else if len(args) > 1 {
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM mcp_annotations a"+where, args...).Scan(&count); err != nil {
			return nil, err
		}
	}
	pages := max(1, (count+reviewPageSize-1)/reviewPageSize)
	index := min(f.Page, pages-1)
	offset := 0
	if f.Query == "" {
		offset = index * reviewPageSize
	}
	rows, err := rowsOf(ctx, tx, proposalFields+where+reviewOrder+" LIMIT ? OFFSET ?", append(args, reviewPageSize, offset)...)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	prepareProposals(rows)
	lang := a.interfaceLanguage(ctx, u)
	if len(rows) > 0 {
		for i, row := range rows {
			rows[i] = reviewCard(row, lang)
		}
	}
	result := M{"page": index, "pages": pages, "count": count, "pending": pending, "applied": applied, "last": decode(last)}
	if b["view"] == "results" {
		result["results"] = reviewResults(lang, rows, f.Approved, count, index, pages)
		if yes(b["controls"]) {
			result["controls"], err = a.reviewControls(ctx, u, lang, obj(result["last"]), false)
			if err != nil {
				return nil, err
			}
		}
	} else {
		result["inbox"] = rows
	}
	return result, nil
}
