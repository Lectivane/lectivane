package core

import (
	"context"
	"database/sql"
)

type analysisRow struct {
	origin, id, format, raw, revision, dismissed string
	protected                                    bool
	book                                         analysisBook
	suggestion                                   localSuggestion
}

// In addition to identity, protect fields like genre and year and any manual
// edition correction made while the owner was looking at the comparison.
func reviewSnapshot(raw, revision string) string { return digest(raw + "\x00" + revision) }

func (a *App) analyzeLibrary(ctx context.Context, u user, body M) (any, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	filter, err := reviewFilter(body)
	if err != nil {
		return nil, err
	}
	if _, busy := a.synchronizing.LoadOrStore("local-analysis", true); busy {
		return nil, conflict("Une analyse est déjà en cours.")
	}
	defer a.synchronizing.Delete("local-analysis")
	// Loading and fitting run entirely outside the write transaction. No client,
	// file accessor, imported credential or worker queue is used on this path.
	rows, err := a.db.QueryContext(ctx, `SELECT l.origin,l.book_id,l.format,b.data,coalesce(e.revision,''),coalesce(d.signature,''),
 EXISTS(SELECT 1 FROM mcp_annotations a WHERE (a.origin,a.book_id,a.format)=(l.origin,l.book_id,l.format))
 FROM library l JOIN books b ON b.id=l.book_id
 LEFT JOIN library_editions e ON (e.origin,e.book_id,e.format)=(l.origin,l.book_id,l.format)
 LEFT JOIN analysis_dismissals d ON (d.origin,d.book_id,d.format)=(l.origin,l.book_id,l.format)
 WHERE l.origin NOT LIKE 'personal:%' ORDER BY l.rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	model := genreModel{}
	var targets []*analysisRow
	total, protected := 0, 0
	titles := map[string][]analysisBook{}
	for rows.Next() {
		var r analysisRow
		if err := rows.Scan(&r.origin, &r.id, &r.format, &r.raw, &r.revision, &r.dismissed, &r.protected); err != nil {
			return nil, err
		}
		if r.origin != "local" && !libraryID(r.origin) {
			continue
		}
		r.book = analysisFeatures(decode(r.raw), r.format)
		chosen := filter.includes(r.origin, r.id, r.format, r.book)
		if chosen {
			total++
		}
		if r.revision != "" {
			if chosen {
				protected++
			}
			continue
		}
		model.learn(r.book)
		if !chosen {
			continue
		}
		if r.protected {
			protected++
			continue
		}
		targets = append(targets, &r)
		titles[r.book.title] = nil
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	sources, err := a.db.QueryContext(ctx, "SELECT b.data"+cachedMetadata+"ORDER BY b.id")
	if err != nil {
		return nil, err
	}
	defer sources.Close()
	for sources.Next() {
		var raw string
		if err = sources.Scan(&raw); err != nil {
			return nil, err
		}
		b := decode(raw)
		title := canonical(str(b, "title"))
		if _, needed := titles[title]; !needed {
			continue
		}
		// A combined provider record may describe different audio and print
		// editions. Use edition-specific data or the actual preferred medium.
		for _, format := range []string{"book", "audio"} {
			detail := obj(b[format+"Edition"])
			if len(detail) == 0 && first(str(b, "preferred"), "book") != format {
				continue
			}
			titles[title] = append(titles[title], analysisFeatures(combine(b, detail), format))
		}
	}
	if err = sources.Err(); err != nil {
		return nil, err
	}
	var proposals []*analysisRow
	skipped := 0
	for _, r := range targets {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		s := editionSuggestion(r.book, titles[r.book.title])
		if len(s.changes) == 0 && filter.scope != "missing" {
			s = model.infer(r.book)
		}
		if len(s.changes) == 0 {
			continue
		}
		if digest(reviewSnapshot(r.raw, r.revision)+encoded(s.changes)) == r.dismissed {
			skipped++
			continue
		}
		r.suggestion = s
		proposals = append(proposals, r)
	}
	result := M{"total": total, "protected": protected, "dismissed": skipped, "finished": now(), "scope": filter.scope}
	err = a.write(ctx, func(tx *sql.Tx) error {
		added, high := 0, 0
		insert, err := tx.Prepare(`INSERT INTO mcp_annotations(origin,book_id,format,fingerprint,changes,created,engine,confidence,evidence,snapshot)
 SELECT l.origin,l.book_id,l.format,?,?,?,'local',?,?,? FROM library l JOIN books b ON b.id=l.book_id
 WHERE l.origin=? AND l.book_id=? AND l.format=? AND b.data=?
 AND NOT EXISTS(SELECT 1 FROM library_editions e WHERE (e.origin,e.book_id,e.format)=(l.origin,l.book_id,l.format))
 AND NOT EXISTS(SELECT 1 FROM mcp_annotations a WHERE (a.origin,a.book_id,a.format)=(l.origin,l.book_id,l.format))
 AND NOT EXISTS(SELECT 1 FROM analysis_dismissals d WHERE (d.origin,d.book_id,d.format)=(l.origin,l.book_id,l.format) AND d.signature=?)`)
		if err != nil {
			return err
		}
		defer insert.Close()
		for _, r := range proposals {
			s := r.suggestion
			fp := mcpFingerprint(r.origin, r.id, r.format, r.book.data)
			snapshot := reviewSnapshot(r.raw, r.revision)
			res, err := insert.ExecContext(ctx, fp, encoded(s.changes), result["finished"], s.confidence, encoded(s.evidence), snapshot, r.origin, r.id, r.format, r.raw, digest(snapshot+encoded(s.changes)))
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil {
				return err
			} else if n > 0 {
				added++
				if s.confidence >= 90 {
					high++
				}
			}
		}
		result["added"], result["high"] = added, high
		if _, err = tx.Exec("INSERT OR REPLACE INTO analysis_summary VALUES(1,?)", encoded(result)); err != nil {
			return err
		}
		return logEvent(tx, u.ID, "Analyse locale", text(added)+" / "+text(total))
	})
	return result, err
}
