package core

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"
)

// Cache results per language. The identity guard prevents an administrator's
// new association or a namesake from inheriting a previous match.
func (s *shelfSeries) identity() string {
	return digest(s.id + "|" + authorSignature(s.author) + "|" + s.reference)
}

func mergeSeriesCache(ctx context.Context, tx *sql.Tx, uid int64, only string, list map[string]*shelfSeries) error {
	if uid == 0 {
		return nil
	} // local-only validation when editing totals
	var raw, lang string
	err := tx.QueryRowContext(ctx, `SELECT config,coalesce(nullif((SELECT language FROM reading_languages WHERE user_id=?1),'any'),
 nullif((SELECT json_extract(rules,'$.language') FROM policies WHERE user_id=?1),'any'),'fr') FROM services WHERE id='hardcover'`, uid).Scan(&raw, &lang)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !hcSeriesEnabled(decode(raw)) {
		return nil
	}
	if iso[lang] == "" {
		lang = "fr"
	}
	for _, s := range list {
		s.lang = lang
	}
	rows, err := tx.QueryContext(ctx, "SELECT series_id,identity,data,checked,retry,outcome FROM series_metadata WHERE language=? AND (?2='' OR series_id=?2)", lang, only)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, key, raw, outcome string
		var checked, retry int64
		if err := rows.Scan(&id, &key, &raw, &checked, &retry, &outcome); err != nil {
			return err
		}
		s := list[id]
		if s == nil || key != s.identity() {
			continue
		}
		data := decode(raw)
		s.metadata = M{"status": outcome, "checked": checked, "retry": retry, "id": data["id"], "name": data["name"], "slug": data["slug"], "complete": data["complete"], "through": data["through"], "localTotal": s.total}
		high := int(number(data["through"]))
		if high < 1 || high > maxVolumes {
			continue
		}
		if s.total == 0 {
			s.through = max(s.through, high)
			if yes(data["complete"]) && s.through == high {
				s.total = high
			}
		}
		for pos, rawEditions := range obj(data["volumes"]) {
			if n := number(pos); n < 1 || n > int64(high) || (s.total > 0 && n > int64(s.total)) {
				continue
			}
			v := s.slot(pos)
			v.editions = obj(rawEditions)
		}
	}
	return rows.Err()
}

func (a *App) seriesSnapshot(ctx context.Context, uid int64, id string) (map[string]*shelfSeries, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return readSeries(ctx, tx, uid, id)
}

func (a *App) updateSeriesCache(ctx context.Context, s *shelfSeries) (string, error) {
	if s.lang == "" {
		return "", forbidden
	}
	key := s.identity()
	data, err := a.fetchSeries(ctx, s)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	t := now()
	retry, outcome := t+day, "matched"
	if err != nil {
		outcome = "error"
		retry = t + 15*time.Minute.Milliseconds()
	} else if data == nil {
		outcome = "unmatched"
	}
	// An outage never discards valid metadata. An explicit unmatched response
	// is cached too, so page navigation cannot consume the quota in a loop.
	dbErr := a.exec(ctx, `INSERT INTO series_metadata(series_id,language,identity,data,checked,retry,outcome)
 VALUES(?,?,?,?,?,?,?) ON CONFLICT(series_id,language) DO UPDATE SET
 data=CASE WHEN excluded.outcome='error' AND identity=excluded.identity THEN data ELSE excluded.data END,
 identity=excluded.identity,checked=excluded.checked,retry=excluded.retry,outcome=excluded.outcome`,
		s.id, s.lang, key, encoded(data), t, retry, outcome)
	if dbErr != nil {
		return "", dbErr
	}
	return outcome, err
}

func (a *App) enrichSeries(ctx context.Context, u user, b M) (any, error) {
	id := str(b, "id")
	if len(id) != 64 {
		return nil, invalid
	}
	if a.cfg.Offline || yes(b["force"]) && u.Admin != 1 {
		return nil, forbidden
	}
	shelves, err := a.seriesSnapshot(ctx, u.ID, id)
	if err != nil {
		return nil, err
	}
	s := shelves[id]
	if s == nil {
		return nil, missing
	}
	if !yes(b["force"]) && number(s.metadata["retry"]) > now() {
		return s.describe(), nil
	}
	if _, busy := a.synchronizing.LoadOrStore("hc:"+s.id+s.lang, true); busy {
		return nil, conflict("Cette série est en cours de mise à jour.")
	}
	defer a.synchronizing.Delete("hc:" + s.id + s.lang)
	if _, err = a.updateSeriesCache(ctx, s); err != nil {
		return nil, err
	}
	shelves, err = a.seriesSnapshot(ctx, u.ID, id)
	if err != nil {
		return nil, err
	}
	if s = shelves[id]; s == nil {
		return nil, missing
	}
	return s.describe(), nil
}

const hcBatch = "hardcover:series"

func (a *App) batchStatus() M {
	a.lock.Lock()
	defer a.lock.Unlock()
	return combine(a.batchProgress, M{"active": a.active[hcBatch] != nil})
}

func (a *App) startSeriesBatch(ctx context.Context, u user, b M) (M, error) {
	if yes(b["stop"]) {
		a.lock.Lock()
		if cancel := a.active[hcBatch]; cancel != nil {
			cancel()
		}
		a.lock.Unlock()
		return a.batchStatus(), nil
	}
	if a.cfg.Offline || !hcSeriesEnabled(a.config("hardcover")) {
		return nil, forbidden
	}
	if a.busy(hcBatch) {
		return a.batchStatus(), nil
	}
	shelves, err := a.seriesSnapshot(ctx, u.ID, "")
	if err != nil {
		return nil, err
	}
	todo := []*shelfSeries{}
	for _, s := range shelves {
		if number(s.metadata["retry"]) <= now() {
			todo = append(todo, s)
		}
	}
	slices.SortFunc(todo, func(a, b *shelfSeries) int { return strings.Compare(a.name, b.name) })
	if !a.job(hcBatch, func(ctx context.Context) {
		progress := M{"total": len(todo), "processed": 0, "matched": 0}
		show := func() { a.lock.Lock(); a.batchProgress = combine(progress); a.lock.Unlock() }
		show()
		defer a.notify("refresh")
		for i, s := range todo {
			if ctx.Err() != nil {
				break
			}
			k := "hc:" + s.id + s.lang
			if _, busy := a.synchronizing.LoadOrStore(k, true); !busy {
				var retry int64
				e := a.db.QueryRowContext(ctx, "SELECT retry FROM series_metadata WHERE series_id=? AND language=? AND identity=?", s.id, s.lang, s.identity()).Scan(&retry)
				if errors.Is(e, sql.ErrNoRows) || e == nil && retry <= now() {
					status, err := a.updateSeriesCache(ctx, s)
					if err != nil {
						a.synchronizing.Delete(k)
						if ctx.Err() == nil {
							progress["error"] = "Actualisation interrompue. Vérifiez la connexion et les limites de Hardcover."
						}
						break
					}
					if status == "matched" {
						progress["matched"] = number(progress["matched"]) + 1
					}
				}
				a.synchronizing.Delete(k)
			}
			progress["processed"] = i + 1
			show()
		}
		if ctx.Err() != nil {
			progress["stopped"] = true
		}
		show()
	}) {
		return nil, conflict("Actualisation déjà en cours.")
	}
	return M{"active": true, "total": len(todo), "processed": 0, "matched": 0}, nil
}
