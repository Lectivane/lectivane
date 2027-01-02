package core

import (
	"context"
	"database/sql"
	"maps"
)

// A fresh numerical id prevents a new registration from inheriting stale
// tickets or audit references, even after the last row was removed.
const insertAccount = `INSERT INTO users(id,name,password,admin)
 VALUES(1+max((SELECT highest FROM removed_user_id),(SELECT coalesce(max(id),0) FROM users)),?,?,?)`

const otherLocalAdmin = `SELECT EXISTS(SELECT 1 FROM users WHERE admin=1 AND enabled=1 AND id<>?
     AND id NOT IN (SELECT user_id FROM oidc_identities WHERE managed=1)
     AND id NOT IN (SELECT user_id FROM library_accounts))`

const managedRemoval = "Ce compte est géré par votre administrateur. Contactez-le pour demander le retrait de votre accès."

func (a *App) deleteAccount(ctx context.Context, u user, b M, session string) error {
	if u.ID <= 0 || u.ID == a.ownerID.Load() {
		return forbidden
	}
	if u.Library != "" || u.Proxy || u.Managed != nil && *u.Managed == 1 {
		return fail{403, managedRemoval}
	}
	if session == "" || u.OIDC != 0 {
		return forbidden
	}
	if len(b) != 2 || b["confirm"] != true || str(b, "current") == "" {
		return bad("Confirmez la suppression avec votre mot de passe actuel.")
	}
	var hash string
	if err := a.db.QueryRowContext(ctx, "SELECT password FROM users WHERE id=? AND enabled=1", u.ID).Scan(&hash); err != nil || !verify(str(b, "current"), hash) {
		return fail{403, "Mot de passe actuel incorrect."}
	}
	a.communityMu.Lock()
	defer a.communityMu.Unlock()
	err := a.write(ctx, func(tx *sql.Tx) error {
		// Check again under the write lock. A change of session, role, password
		// or identity provider invalidates the confirmation.
		var admin, manager bool
		if e := tx.QueryRow(`SELECT admin,EXISTS(SELECT 1 FROM community_managers WHERE user_id=u.id)
  FROM users u JOIN sessions s ON u.id=s.user_id
  WHERE u.id=? AND s.token=? AND s.expires>? AND u.enabled=1 AND u.password=? AND u.admin=?
   AND NOT EXISTS(SELECT 1 FROM instance_owner WHERE user_id=u.id)
   AND NOT EXISTS(SELECT 1 FROM library_accounts WHERE user_id=u.id)
   AND NOT EXISTS(SELECT 1 FROM oidc_identities WHERE user_id=u.id AND managed=1)
   AND NOT EXISTS(SELECT 1 FROM oidc_sessions WHERE token=s.token)`, u.ID, session, now(), hash, u.Admin).Scan(&admin, &manager); e != nil || manager != (u.Role == "manager") {
			return forbidden
		}
		if admin {
			var other bool
			if e := tx.QueryRow(otherLocalAdmin, u.ID).Scan(&other); e != nil {
				return e
			}
			if !other {
				return conflict("Ajoutez un autre administrateur local actif avant de supprimer votre compte.")
			}
		}
		var busy bool
		if e := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM requests r WHERE user_id=? AND
   (status='running' OR EXISTS(SELECT 1 FROM imports i WHERE i.request_id=r.id AND i.status='running')))`, u.ID).Scan(&busy); e != nil {
			return e
		}
		if busy {
			return conflict("Un transfert est en cours. Attendez la fin du transfert avant de supprimer votre compte.")
		}
		if manager {
			if a.ownerID.Load() == 0 {
				return forbidden
			}
			if e := a.releaseManager(tx, u.ID); e != nil {
				return e
			}
		}
		if a.ownerID.Load() > 0 {
			if e := logEvent(tx, u.ID, "Compte supprimé par son titulaire", text(u.ID)); e != nil {
				return e
			}
		}
		return removeAccountData(tx, u.ID)
	})
	if err == nil {
		a.lock.Lock()
		delete(a.directories, u.ID)
		maps.DeleteFunc(a.tickets, func(_ string, t ticket) bool { return t.user == u.ID })
		maps.DeleteFunc(a.artResults, func(_ string, r artResult) bool { return r.uid == u.ID })
		maps.DeleteFunc(a.editionLookups, func(_ string, r editionPreview) bool { return r.user == u.ID })
		maps.DeleteFunc(a.flows, func(_ string, f flow) bool { return f.local == session })
		a.lock.Unlock()
	}
	return err
}

// Keep files that belong to the shared library and the state of outstanding
// reports. The single history reference is disabled and can never log in.
// Profile, shelf, reset links, watches and grants cascade from users.
func removeAccountData(tx *sql.Tx, id int64) error {
	const own = "(SELECT id FROM requests WHERE user_id=?)"
	for _, q := range []string{
		"DELETE FROM sessions WHERE user_id=?",
		"DELETE FROM oidc_identities WHERE user_id=?",
		"DELETE FROM favorites WHERE user_id=?",
		"DELETE FROM policies WHERE user_id=?",
		"DELETE FROM recipients WHERE user_id=?",
		"DELETE FROM reading_languages WHERE user_id=?",
		"DELETE FROM discovery_layouts WHERE owner=?",
		"DELETE FROM removed_request_times WHERE user_id=?",
		"DELETE FROM library WHERE origin='personal:'||?",
		"DELETE FROM library_versions WHERE origin='personal:'||?",
		"DELETE FROM request_mail WHERE request_id IN " + own,
		"DELETE FROM autoselect WHERE request_id IN " + own,
		"DELETE FROM proposals WHERE request_id IN " + own,
		"DELETE FROM outbox WHERE json_extract(payload,'$.id') IN " + own,
		"DELETE FROM imports WHERE target='email' AND request_id IN " + own,
		"UPDATE imports SET status='declined',error=NULL WHERE status IN ('queued','deferred','offered') AND request_id IN " + own,
		`INSERT OR IGNORE INTO users(id,name,password,admin,enabled)
    SELECT -1,'[Compte supprimé]','!',0,0 WHERE EXISTS(SELECT 1 FROM requests WHERE user_id=?1)
    OR EXISTS(SELECT 1 FROM book_issues WHERE user_id=?1) OR EXISTS(SELECT 1 FROM issue_events WHERE user_id=?1)`,
		`UPDATE requests SET user_id=-1,note='',reason='',error=NULL,
    status=CASE WHEN status IN ('pending','waiting','queued','failed') THEN 'cancelled' ELSE status END WHERE user_id=?`,
		"UPDATE book_issues SET user_id=-1 WHERE user_id=?",
		"UPDATE issue_events SET user_id=-1,message='' WHERE user_id=?",
		"DELETE FROM users WHERE id=?",
	} {
		if _, e := tx.Exec(q, id); e != nil {
			return e
		}
	}
	return nil
}
