package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
)

// Only the fields shown in the review are submitted. Role changes and password
// resets keep their own confirmation and authentication flows.
type accountChanges struct {
	User          int64              `json:"user"`
	Enabled       *bool              `json:"enabled"`
	Policy        M                  `json:"policy"`
	TorrentAccess *torrentPermission `json:"torrentAccess"`
	Extensions    *[]string          `json:"extensions"`
	Recipient     *struct {
		Address   string `json:"address"`
		Device    string `json:"device"`
		Automatic bool   `json:"automatic"`
	} `json:"recipient"`
	Administration *struct {
		Quota            int64 `json:"quota"`
		DirectLibraryAdd bool  `json:"directLibraryAdd"`
		LocalIssues      bool  `json:"localIssues"`
	} `json:"administration"`
	Libraries []struct {
		ID       string `json:"id"`
		Revision int64  `json:"revision"`
		Receive  *bool  `json:"receive"`
	} `json:"libraries"`
}

func (a *App) updateAccountRights(ctx context.Context, u user, b M) error {
	var c accountChanges
	dec := json.NewDecoder(strings.NewReader(encoded(b)))
	dec.DisallowUnknownFields()
	if dec.Decode(&c) != nil || c.User <= 0 || len(c.Libraries) > 50 {
		return invalid
	}
	id := c.User
	owner := u.Admin == 1 && (a.ownerID.Load() == 0 || u.ID == a.ownerID.Load())
	if u.ID <= 0 || (id == u.ID && c.Enabled != nil) {
		return forbidden
	}
	ownerOnly := c.Extensions != nil || c.Recipient != nil || c.Administration != nil || len(c.Libraries) > 0
	if !owner && (a.ownerID.Load() == 0 || u.Role != "manager" || id == u.ID || ownerOnly) {
		return forbidden
	}
	a.communityMu.Lock()
	defer a.communityMu.Unlock()
	return a.write(ctx, func(tx *sql.Tx) error {
		var active bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM users WHERE id=? AND enabled=1 AND
 ((? AND admin=1) OR (NOT ? AND id IN(SELECT user_id FROM community_managers))))`, u.ID, owner, owner).Scan(&active); err != nil || !active {
			return forbidden
		}
		var target int64
		if !owner {
			if err := tx.QueryRow("SELECT u.id"+scopedReaders+" AND u.id=?", u.ID, id).Scan(&target); err != nil {
				return forbidden
			}
			if dest := str(c.Policy, "delivery"); namedServer(dest) {
				var allowed bool
				if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM community_servers WHERE id=? AND manager=? AND approved=1 AND receive=1 AND retired=0)", dest, u.ID).Scan(&allowed); err != nil || !allowed {
					return forbidden
				}
			}
		} else if err := tx.QueryRow("SELECT id FROM users WHERE id=?", id).Scan(&target); err != nil {
			return missing
		}
		if admin := c.Administration; admin != nil {
			if err := a.manageRoleTx(tx, u, M{"user": id, "role": "manager", "expectedRole": "manager", "quota": admin.Quota, "directLibraryAdd": admin.DirectLibraryAdd, "localIssues": admin.LocalIssues}); err != nil {
				return err
			}
		}
		seen := map[string]bool{}
		for _, lib := range c.Libraries {
			if seen[lib.ID] || a.ownerID.Load() == 0 || !namedServer(lib.ID) || !slices.Contains(defs.Targets, connector(lib.ID)) || lib.Receive == nil {
				return invalid
			}
			seen[lib.ID] = true
			var revision int64
			if err := tx.QueryRow("SELECT revision FROM community_servers WHERE id=? AND manager=? AND approved=1 AND retired=0", lib.ID, id).Scan(&revision); err != nil {
				return forbidden
			}
			if err := a.serverAccessTx(tx, u, M{"id": lib.ID, "manager": id, "revision": revision}, M{"manager": id, "revision": lib.Revision, "receive": *lib.Receive}); err != nil {
				return err
			}
		}
		if c.TorrentAccess != nil {
			if owner || c.Enabled != nil && !*c.Enabled && c.TorrentAccess.Mode == "auto" {
				return forbidden
			}
			if err := setReaderTorrent(tx, u, id, c.TorrentAccess); err != nil {
				return err
			}
			if c.Policy == nil {
				c.Policy = M{}
			}
			c.Policy["torrent"] = "request"
			if c.TorrentAccess.Mode == "deny" {
				c.Policy["torrent"] = "deny"
			}
		}
		if c.Policy != nil {
			if err := a.savePolicyTx(tx, id, c.Policy, true); err != nil {
				return err
			}
			if a.ownerID.Load() != 0 {
				if err := logEvent(tx, u.ID, "Droits du lecteur modifiés", text(id)); err != nil {
					return err
				}
			}
		}
		if c.Extensions != nil {
			if err := a.grantDepositsTx(tx, u, M{"user": id, "extensions": *c.Extensions}); err != nil {
				return err
			}
		}
		if r := c.Recipient; r != nil {
			var private bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM library_accounts l JOIN community_servers s ON s.id=l.provider WHERE l.user_id=? AND s.manager<>?)", id, u.ID).Scan(&private); err != nil || private || protectedManager(tx, id) {
				return forbidden
			}
			if err := setRecipient(tx, id, r.Address, &r.Device, r.Automatic); err != nil {
				return err
			}
		}
		if c.Enabled != nil {
			return a.setEnabledTx(tx, u, id, *c.Enabled)
		}
		return nil
	})
}
