package core

import (
	"context"
	"encoding/json"
)

// All users can see that a title has already been requested. The compact
// projection contains no owner, delivery status, destination, notes or
// filenames. Compare the exact display fields (even within one timestamp).
func (a *App) pendingCatalogue(ctx context.Context, uid int64, root M, known *string) error {
	const from = ` FROM requests r JOIN books b ON r.book_id=b.id WHERE r.status IN ('pending','waiting','queued','running','failed')`
	if known == nil {
		rows, err := a.query(ctx, `SELECT r.id AS request,b.id,b.work,b.isbn,r.format,json_extract(b.data,'$.title') AS title,json_extract(b.data,'$.author') AS author,json_extract(b.data,'$.seriesNumber') AS seriesNumber`+from)
		root["pending"] = rows
		return err
	}
	// SQLite can emit the entire small catalogue in one scan. Do not allocate
	// per-field maps and regenerate JSON for every idle connected session.
	var raw string
	err := a.db.QueryRowContext(ctx, `SELECT json_group_array(json_object(
 'request',r.id,'id',b.id,'isbn',b.isbn,'format',r.format,
 'title',json_extract(b.data,'$.title'),'author',json_extract(b.data,'$.author'),
 'seriesNumber',json_extract(b.data,'$.seriesNumber')))`+from).Scan(&raw)
	if err != nil {
		return err
	}
	version := digest(text(uid) + "|" + raw)
	root["pendingVersion"] = version
	if version != *known {
		root["pending"] = json.RawMessage(raw)
	}
	return nil
}
