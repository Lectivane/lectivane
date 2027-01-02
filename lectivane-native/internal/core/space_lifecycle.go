package core

import (
	"context"
	"database/sql"
	"time"
)

// This proves ownership to avoid importing a second reader account. An
// external identity never authenticates as an administrator.
func (a *App) linkPersonal(ctx context.Context, u user, b M) error {
	id := str(b, "id")
	if !namedServer(id) || !a.managesDirectory(ctx, u, id) {
		return forbidden
	}
	if yes(b["remove"]) {
		return a.exec(ctx, "DELETE FROM manager_links WHERE server=? AND manager=?", id, u.ID)
	}
	c := a.config(id)
	base, name := loginServer(c), limit(b["login"], 150)
	if !libraryProvider(id, c) || name == "" || str(b, "password") == "" {
		return invalid
	}
	if err := a.localProof(ctx, u, str(b, "current")); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	subject, err := a.remoteSubject(ctx, connector(id), base, name, str(b, "password"))
	if err != nil || subject == "" {
		return loginDenied
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		var exists bool
		if e := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM library_accounts WHERE provider=? AND server=? AND subject=?)", id, base, subject).Scan(&exists); e != nil {
			return e
		}
		if exists {
			return conflict("Ce compte possède déjà un profil lecteur.")
		}
		var raw string
		if e := tx.QueryRow("SELECT config FROM services JOIN community_servers s USING(id) WHERE s.id=? AND s.manager=? AND s.approved AND NOT s.retired", id, u.ID).Scan(&raw); e != nil || loginServer(decode(raw)) != base || !libraryProvider(id, decode(raw)) {
			return forbidden
		}
		if _, e := tx.Exec("INSERT OR REPLACE INTO manager_links(server,manager,base,subject,login) VALUES(?,?,?,?,?)", id, u.ID, base, subject, name); e != nil {
			return e
		}
		return logEvent(tx, u.ID, "Compte personnel vérifié", id)
	})
}

func clearDestination(tx *sql.Tx, id string) error {
	var busy bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM imports WHERE target=? AND status='running')", id).Scan(&busy); err != nil {
		return err
	}
	if busy {
		return conflict("Attendez la fin de la livraison en cours.")
	}
	if _, err := tx.Exec("UPDATE imports SET status='declined',updated=?,error=NULL WHERE target=? AND status IN('queued','offered','deferred')", now(), id); err != nil {
		return err
	}
	for _, q := range []string{"DELETE FROM services WHERE id='send'||?", "DELETE FROM community_file_requests WHERE origin=?", "DELETE FROM sessions WHERE user_id IN (SELECT user_id FROM library_accounts WHERE provider=?)", "DELETE FROM legacy_downloads WHERE user_id IN(SELECT user_id FROM library_accounts WHERE provider=?)"} {
		if _, err := tx.Exec(q, id); err != nil {
			return err
		}
	}
	return nil
}
func retireServer(tx *sql.Tx, id string) error {
	if err := clearDestination(tx, id); err != nil {
		return err
	}
	for _, q := range []string{"UPDATE community_servers SET retired=1,approved=0,receive=0,revision=revision+1 WHERE id=?", "UPDATE users SET enabled=0 WHERE id IN (SELECT user_id FROM library_accounts WHERE provider=?)", "DELETE FROM library_editions WHERE origin=?", "DELETE FROM library WHERE origin=?", "DELETE FROM library_files WHERE origin=?", "DELETE FROM native_sync WHERE id=?", "DELETE FROM services WHERE id=?"} {
		if _, e := tx.Exec(q, id); e != nil {
			return e
		}
	}
	return nil
}
func (a *App) handoff(tx *sql.Tx, u user, b M) error {
	id := str(b, "id")
	var from, to, version int64
	if err := tx.QueryRow(`SELECT s.manager,s.revision,coalesce(h.recipient,0) FROM community_servers s LEFT JOIN manager_handoffs h ON h.server=s.id AND h.revision=s.revision WHERE s.id=? AND s.approved AND NOT s.retired AND s.provider<>'plex'`, id).Scan(&from, &version, &to); err != nil {
		return forbidden
	}
	if version != number(b["revision"]) {
		return staleRoute
	}
	switch str(b, "action") {
	case "offer":
		to = number(b["recipient"])
		if u.ID != from || to == from {
			return forbidden
		}
		if err := checkCapacity(tx, to, a.ownerID.Load()); err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT OR REPLACE INTO manager_handoffs(server,recipient,revision,proposed_at) VALUES(?,?,?,?)", id, to, version, now()); err != nil {
			return err
		}
		if err := queueConfirmation(tx, "transfer_proposed", id); err != nil {
			return err
		}
		return logEvent(tx, u.ID, "Transfert proposé", id)
	case "decline":
		if u.ID != from && u.ID != to {
			return forbidden
		}
		if _, err := tx.Exec("DELETE FROM manager_handoffs WHERE server=?", id); err != nil {
			return err
		}
		return logEvent(tx, u.ID, "Transfert annulé", id)
	case "accept":
		if u.ID != to {
			return forbidden
		}
		if err := checkCapacity(tx, to, a.ownerID.Load()); err != nil {
			return err
		}
		if err := clearDestination(tx, id); err != nil {
			return err
		}
		// Only the catalogue identity is transferred. Drop secrets and force
		// fresh service credentials and explicit permission for file reception.
		if _, err := tx.Exec(`UPDATE services SET config=json_object('url',(SELECT url FROM community_servers WHERE id=?1),'enabled',json('false'),'onlyImported',json('true')) WHERE id=?1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE community_servers SET manager=?,revision=revision+1,receive=0 WHERE id=?", to, id); err != nil {
			return err
		}
		return logEvent(tx, u.ID, "Transfert accepté", id)
	}
	return invalid
}
func (a *App) releaseManager(tx *sql.Tx, id int64) error {
	rows, err := tx.Query("SELECT id FROM community_servers WHERE manager=? AND retired=0", id)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var key string
		if e := rows.Scan(&key); e != nil {
			_ = rows.Close()
			return e
		}
		ids = append(ids, key)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	for _, key := range ids {
		if err = retireServer(tx, key); err != nil {
			return err
		}
	}
	if _, err = tx.Exec("UPDATE requests SET status='cancelled',options=NULL,remote=NULL,updated=? WHERE responsible=? AND status IN('waiting','queued','pending','running','failed')", now(), id); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM proposals WHERE request_id IN(SELECT id FROM requests WHERE responsible=?)", id); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE community_servers SET manager=? WHERE manager=? AND retired=1", a.ownerID.Load(), id); err != nil {
		return err
	}
	_, err = tx.Exec("DELETE FROM community_managers WHERE user_id=?", id)
	return err
}
