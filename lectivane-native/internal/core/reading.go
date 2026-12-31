package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
	"unicode/utf8"
)

// Word offsets for reflowable books, page offsets for fixed layouts. Text
// from the book is never copied into the database or the shared catalogue.
type readingPosition struct {
	Loc    int   `json:"loc"`
	Marks  []int `json:"marks"`
	Quotes []struct {
		A    int    `json:"a"`
		Z    int    `json:"z"`
		H    int    `json:"h"`
		Note string `json:"note"`
	} `json:"quotes"`
}

func (p readingPosition) valid() bool {
	const limit = 500000
	if p.Loc < 0 || p.Loc >= limit || len(p.Marks) > 42 || len(p.Quotes) > 18 {
		return false
	}
	for _, loc := range p.Marks {
		if loc < 0 || loc >= limit {
			return false
		}
	}
	for _, q := range p.Quotes {
		if q.A < 0 || q.A >= q.Z || q.Z > limit || q.H < 0 || q.H > 2 || utf8.RuneCountInString(q.Note) > 140 {
			return false
		}
	}
	return true
}

func readerSettings(v any) (string, error) {
	settings := obj(v)
	if len(settings) == 0 || len(settings) > 2 {
		return "", invalid
	}
	for k, raw := range settings {
		if k == "profile" && raw == nil {
			continue
		}
		if !among(k, "prefs", "profile") || len(obj(raw)) == 0 {
			return "", invalid
		}
		for name, value := range obj(raw) {
			switch name {
			case "font", "theme", "size", "pad", "leading", "bright", "mode":
				if n, ok := value.(float64); !ok || n < 0 || n > 250 || float64(int(n)) != n {
					return "", invalid
				}
			case "auto", "heavy", "hyphens", "justify", "edges", "foot", "colors", "art", "rtl":
				if _, ok := value.(bool); !ok {
					return "", invalid
				}
			default:
				return "", invalid
			}
		}
	}
	return encoded(settings), nil
}

func (a *App) readingAction(ctx context.Context, u user, op string, b M) (M, error) {
	// Don't apply a pending write to a different account after a change of session.
	if number(b["account"]) != u.ID || obj(a.policy(u.ID)["rules"])["shelf"] == false {
		return nil, forbidden
	}
	if str(b, "format") != "book" {
		return nil, invalid
	}
	asset, err := a.resolveLibraryFile(ctx, u, b)
	if err != nil {
		return nil, err
	}
	if !among(asset.ext, "epub", "cbz", "pdf", "txt", "original") {
		return nil, invalid
	}
	origin, id := str(b, "origin"), str(b, "id")
	if op == "reading/open" {
		row, e := a.one(ctx, `SELECT coalesce(p.revision,0) revision,p.position,p.progress,p.via_kobo,p.locator,s.settings
 FROM (SELECT CAST(? AS BIGINT) AS uid) me LEFT JOIN reading_positions p ON p.user_id=me.uid AND p.origin=? AND p.book_id=? AND p.ref=?
 LEFT JOIN reading_settings s ON s.user_id=me.uid`, u.ID, origin, id, asset.ref)
		if e != nil {
			return nil, e
		}
		out := M{"revision": row["revision"], "position": decode(row["position"]), "settings": decode(row["settings"]), "progress": row["progress"]}
		if yes(row["via_kobo"]) {
			out["resume"] = decode(row["locator"])
		}
		return out, nil
	}
	expected := number(b["revision"])
	stationary := expected > 0 && yes(b["stationary"])
	var pos readingPosition
	var settings string
	var locator string
	progress := number(b["progress"])
	if op == "reading/save" {
		if len(obj(b["position"])) == 0 || json.Unmarshal([]byte(encoded(b["position"])), &pos) != nil || !pos.valid() || progress < 0 || progress > 100 {
			return nil, invalid
		}
		if b["locator"] != nil && !stationary && among(asset.ext, "epub", "original") {
			var loc epubLocator
			if json.Unmarshal([]byte(encoded(b["locator"])), &loc) != nil || loc.Percent < 0 || loc.Percent > 100 || int64(loc.displayPercent()) != progress {
				return nil, invalid
			}
			loc.normalize()
			locator = encoded(loc)
		}
		if b["settings"] != nil {
			settings, err = readerSettings(b["settings"])
			if err != nil {
				return nil, err
			}
		}
	}
	var revision int64
	err = a.write(ctx, func(tx *sql.Tx) error {
		var current, changed int64
		e := tx.QueryRowContext(ctx, `SELECT revision,place_changed FROM reading_positions WHERE user_id=? AND origin=? AND book_id=? AND ref=?`, u.ID, origin, id, asset.ref).Scan(&current, &changed)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		if current != expected {
			return conflict("Cette lecture a changé sur un autre appareil. Rouvrez le livre pour la retrouver.")
		}
		if op == "reading/remove" {
			if current == 0 {
				return nil
			}
			if _, e = tx.ExecContext(ctx, `UPDATE kobo_items SET cleared_at=? WHERE user_id=? AND origin=? AND book_id=?
 AND (file_ref=? OR (origin='local' AND file_ref=''))`, max(changed+1, now()), u.ID, origin, id, asset.ref); e != nil {
				return e
			}
			_, e = tx.ExecContext(ctx, `DELETE FROM reading_positions WHERE user_id=? AND origin=? AND book_id=? AND ref=?`, u.ID, origin, id, asset.ref)
			return e
		}
		revision = max(current+1, time.Now().UnixMicro())
		if stationary {
			// Only annotations changed. Retain the authoritative position, including
			// an unresolved device bookmark and its original timestamp.
			_, e = tx.ExecContext(ctx, `UPDATE reading_positions SET revision=?,position=json_set(?, '$.loc',json_extract(position,'$.loc'))
 WHERE user_id=? AND origin=? AND book_id=? AND ref=?`, revision, encoded(pos), u.ID, origin, id, asset.ref)
		} else {
			placeTime := max(now(), changed+1)
			if current == 0 && pos.Loc == 0 && progress == 0 {
				// Merely opening the book must not outrank a reading made offline.
				placeTime = 0
			}
			_, e = tx.ExecContext(ctx, `INSERT INTO reading_positions(user_id,origin,book_id,ref,revision,progress,position,place_changed,locator)
 VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(user_id,origin,book_id,ref) DO UPDATE SET revision=excluded.revision,progress=excluded.progress,
 position=excluded.position,place_changed=excluded.place_changed,via_kobo=0,locator=excluded.locator`, u.ID, origin, id, asset.ref, revision, progress, encoded(pos), placeTime, locator)
		}
		if e == nil && settings != "" {
			_, e = tx.ExecContext(ctx, `INSERT INTO reading_settings(user_id,settings) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET settings=excluded.settings`, u.ID, settings)
		}
		return e
	})
	return M{"revision": revision}, err
}

func (a *App) recentReadings(ctx context.Context, u user) (M, error) {
	if obj(a.policy(u.ID)["rules"])["shelf"] == false {
		return nil, forbidden
	}
	rows, err := a.query(ctx, `SELECT origin,book_id,ref,progress,revision FROM reading_positions WHERE user_id=? ORDER BY revision DESC LIMIT 40`, u.ID)
	if err != nil {
		return nil, err
	}
	items := []M{}
	for _, row := range rows {
		origin, id := str(row, "origin"), str(row, "book_id")
		params := M{"origin": origin, "id": id, "ref": row["ref"], "format": "book"}
		file, e := a.resolveLibraryFile(ctx, u, params)
		if e != nil {
			continue
		}
		b := a.displayEdition(ctx, decode(file.row["data"]), origin, id, "book")
		items = append(items, M{"params": params, "title": b["title"], "author": b["author"], "ext": file.ext, "bytes": number(file.row["bytes"]), "progress": row["progress"], "revision": row["revision"]})
		if len(items) == 20 {
			break
		}
	}
	return M{"items": items, "account": u.ID}, ctx.Err()
}
