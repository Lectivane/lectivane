package core

import (
	"context"
	"database/sql"
	"maps"
	"slices"
)

// Only the interactive owner/standalone administrator can issue a key or
// review proposals. The MCP endpoint never dispatches into the admin API.
func (a *App) mcpAccess(ctx context.Context, u user, b M) (any, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	mode := str(b, "mode")
	if mode == "lookup" {
		online, ok := b["online"].(bool)
		if !ok {
			return nil, invalid
		}
		return nil, a.write(ctx, func(tx *sql.Tx) error {
			res, err := tx.Exec("UPDATE mcp_access SET online=? WHERE singleton=1", online)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return invalid
			}
			if !online {
				if _, err := tx.Exec("DELETE FROM mcp_lookups"); err != nil {
					return err
				}
			}
			return logEvent(tx, u.ID, "Recherche MCP en ligne", encoded(online))
		})
	}
	if !among(mode, "off", "read", "propose") {
		return nil, invalid
	}
	out := M{}
	online, _ := b["online"].(bool)
	if mode != "off" && yes(b["setup"]) {
		// Prepare the response before replacing a working credential.
		view := mcpSetupView{Lang: a.interfaceLanguage(ctx, u), Enabled: true, Created: true,
			Online: online, Offline: a.cfg.Offline, Proposals: mode == "propose"}
		panel, err := view.render()
		if err != nil {
			return nil, err
		}
		out = panel
	}
	a.reviews.Lock()
	defer a.reviews.Unlock()
	err := a.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM mcp_access"); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM mcp_lookups"); err != nil {
			return err
		}
		if mode != "off" {
			key := "lv_mcp_" + random()
			if _, err := tx.Exec("INSERT INTO mcp_access(singleton,token_hash,proposals,online) VALUES(1,?,?,?)", digest(key), mode == "propose", online); err != nil {
				return err
			}
			out["key"] = key
		}
		return logEvent(tx, u.ID, "MCP", mode)
	})
	if err == nil {
		a.reviews.clear()
	}
	return out, err
}

const mcpInbox = ` FROM mcp_annotations a LEFT JOIN library l ON (l.origin,l.book_id,l.format)=(a.origin,a.book_id,a.format)
 LEFT JOIN books b ON b.id=l.book_id
 LEFT JOIN library_editions e ON (e.origin,e.book_id,e.format)=(l.origin,l.book_id,l.format) `

// Keep potentially thousands of pending corrections out of the reader state.
// The owner fetches the comparisons only when opening the review panel.
func (a *App) mcpState(ctx context.Context, u user, m M) error {
	rows, err := a.query(ctx, `SELECT a.origin,a.book_id,a.format,a.changes,a.fingerprint,b.data AS current`+mcpInbox+`WHERE a.approved=1 AND b.id IS NOT NULL AND e.revision IS NULL`)
	if err != nil {
		return err
	}
	// Derive virtual collections only from the same approved, still current
	// corrections as the cards. An undo does not change libraryVersion.
	collections := make(map[string]bool)
	for _, row := range rows {
		origin, id, f := str(row, "origin"), str(row, "book_id"), str(row, "format")
		if str(row, "fingerprint") != mcpFingerprint(origin, id, f, decode(row["current"])) {
			continue
		}
		edits := decode(row["changes"])
		delete(edits, "reason")
		if m["annotations"] == nil {
			m["annotations"] = M{}
		}
		obj(m["annotations"])[origin+":"+f+":"+id] = edits
		if name := str(edits, "collection"); name != "" {
			collections[name] = true
		}
	}
	if len(collections) != 0 {
		m["virtualCollections"] = slices.Sorted(maps.Keys(collections))
	}
	if a.canManageInstance(u) {
		var enabled, propose, online bool
		var pending int
		var last string
		err := a.db.QueryRowContext(ctx, `SELECT count(*),coalesce(max(proposals),0),coalesce(max(online),0),
   (SELECT count(*) FROM mcp_annotations WHERE approved=0),
   coalesce((SELECT data FROM analysis_summary WHERE singleton=1),'{}') FROM mcp_access`).Scan(&enabled, &propose, &online, &pending, &last)
		if err != nil {
			return err
		}
		m["mcp"] = M{"enabled": enabled, "proposals": propose, "pending": pending, "last": decode(last), "online": online, "offline": a.cfg.Offline}
	}
	return nil
}

func placeholderVote(row M) bool {
	return !yes(row["approved"]) && str(row, "engine") == "local" &&
		among(str(decode(row["evidence"]), "signal"), "author", "series") &&
		analysisFeatures(decode(row["current"]), str(row, "format")).author == ""
}
func validProposal(row M) bool {
	if placeholderVote(row) {
		return false
	}
	b := decode(row["current"])
	if str(b, "title") == "" || str(row, "revision") != "" || str(row, "fingerprint") != mcpFingerprint(str(row, "origin"), str(row, "book_id"), str(row, "format"), b) {
		return false
	}
	return yes(row["approved"]) || str(row, "snapshot") == "" || str(row, "snapshot") == reviewSnapshot(str(row, "current"), str(row, "revision"))
}

const proposalFields = `SELECT a.id,a.origin,a.book_id,a.format,a.changes,a.approved,a.fingerprint,a.confidence,a.engine,a.snapshot,a.evidence,
 EXISTS(SELECT 1 FROM mcp_annotations prev WHERE (prev.origin,prev.book_id,prev.format)=(a.origin,a.book_id,a.format) AND prev.approved=1) AS replaces,
 coalesce(b.data,'{}') AS current,coalesce(e.revision,'') AS revision` + mcpInbox

func prepareProposals(rows []M) {
	for _, r := range rows {
		r["valid"] = validProposal(r)
		if placeholderVote(r) {
			r["placeholder"] = true
		}
		current := decode(r["current"])
		r["current"] = mcpFields(current)
		obj(r["current"])["hasCover"] = mcpHasCover(current)
		r["changes"] = decode(r["changes"])
		if obj(r["changes"])["description"] != nil {
			obj(r["current"])["description"] = cleanSynopsis(str(current, "description"))
		}
		r["evidence"] = decode(r["evidence"])
		for _, k := range []string{"fingerprint", "revision", "snapshot", "book_id"} {
			delete(r, k)
		}
	}
}

// Existing GET clients receive both tabs. The UI uses the paginated POST.
func (a *App) reviewInbox(ctx context.Context, u user) (any, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	rows, err := a.query(ctx, proposalFields+"ORDER BY a.approved,a.confidence DESC,a.id DESC")
	if err != nil {
		return nil, err
	}
	prepareProposals(rows)
	var last string
	if err := a.db.QueryRowContext(ctx, "SELECT coalesce((SELECT data FROM analysis_summary WHERE singleton=1),'{}')").Scan(&last); err != nil {
		return nil, err
	}
	return M{"inbox": rows, "last": decode(last)}, nil
}

func (a *App) mcpReview(ctx context.Context, u user, b M) error {
	if !a.canManageInstance(u) {
		return forbidden
	}
	action := str(b, "decision")
	if !among(action, "accept", "reject", "undo") {
		return invalid
	}
	ids := []any{b["id"]}
	if batch, ok := b["ids"]; ok {
		if b["id"] != nil || b["confirm"] != true {
			return invalid
		}
		ids = asList(batch)
	}
	if len(ids) < 1 || len(ids) > 50 {
		return invalid
	}
	seen := map[int64]bool{}
	for _, v := range ids {
		id := number(v)
		if id < 1 || seen[id] || text(v) != text(id) {
			return invalid
		}
		seen[id] = true
	}
	// A stale selection must never silently apply part of a batch.
	return a.write(ctx, func(tx *sql.Tx) error {
		for _, v := range ids {
			id := number(v)
			rows, err := rowsOf(ctx, tx, proposalFields+"WHERE a.id=? AND a.approved=?", id, action == "undo")
			if err != nil {
				return err
			}
			if len(rows) != 1 {
				if len(ids) > 1 {
					return conflict("La sélection a changé. Actualisez les propositions.")
				}
				return missing
			}
			r := rows[0]
			switch action {
			case "accept":
				if str(decode(r["evidence"]), "signal") == "illustration" && b["ids"] != nil {
					return invalid
				}
				if !validProposal(r) {
					return conflict("La fiche a changé. Demandez une nouvelle proposition.")
				}
				if _, err = tx.Exec("DELETE FROM mcp_annotations WHERE origin=? AND book_id=? AND format=? AND approved=1", r["origin"], r["book_id"], r["format"]); err != nil {
					return err
				}
				_, err = tx.Exec("UPDATE mcp_annotations SET approved=1 WHERE id=?", id)
			case "reject", "undo":
				if action == "reject" && r["engine"] == "local" {
					_, err = tx.Exec("INSERT OR REPLACE INTO analysis_dismissals VALUES(?,?,?,?)", r["origin"], r["book_id"], r["format"], digest(str(r, "snapshot")+str(r, "changes")))
					if err != nil {
						return err
					}
				}
				_, err = tx.Exec("DELETE FROM mcp_annotations WHERE id=?", id)
			}
			if err != nil {
				return err
			}
		}
		return logEvent(tx, u.ID, "MCP", action+" "+encoded(ids))
	})
}
