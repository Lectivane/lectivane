package core

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
)

// Setup and explicit provisioning share the same unique binding. The display
// name may change later. Only the local account ID grants ownership.
func bindOwner(tx *sql.Tx, id int64, name string) error {
	if _, err := tx.Exec("INSERT INTO instance_owner(singleton,user_id,deployment_name) VALUES(1,?,?)", id, name); err != nil {
		return err
	}
	return logEvent(tx, id, "Mode communautaire activé", text(id))
}

func (a *App) initCommunity(ctx context.Context) error {
	name := strings.TrimSpace(a.cfg.Owner)
	var ownerID int64
	var current, deployment string
	err := a.db.QueryRowContext(ctx, "SELECT u.id,u.name,o.deployment_name FROM instance_owner o JOIN users u ON u.id=o.user_id WHERE u.admin=1 AND u.enabled=1").Scan(&ownerID, &current, &deployment)
	if err == nil {
		if name != "" && !strings.EqualFold(name, current) && !strings.EqualFold(name, deployment) {
			return errors.New("un propriétaire est déjà enregistré. Vérifiez LECTIVANE_OWNER")
		}
		a.ownerID.Store(ownerID)
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if name == "" {
		if a.cfg.OwnerPasswordFile != "" {
			return errors.New("LECTIVANE_OWNER requis avec le fichier d’initialisation")
		}
		return nil
	}
	if !accountPattern.MatchString(name) {
		return errors.New("identifiant du propriétaire invalide")
	}
	err = a.write(ctx, func(tx *sql.Tx) error {
		var n int
		if e := tx.QueryRow("SELECT count(*) FROM users").Scan(&n); e != nil {
			return e
		}
		if n == 0 {
			raw, e := os.ReadFile(a.cfg.OwnerPasswordFile)
			if e != nil || len(raw) > 1024 {
				return errors.New("nouvelle instance communautaire, renseignez LECTIVANE_OWNER_PASSWORD_FILE avec le chemin du secret monté")
			}
			hash, e := password(strings.TrimRight(string(raw), "\r\n"), random())
			if e != nil {
				return e
			}
			if _, e = tx.Exec(insertAccount, name, hash, 1); e != nil {
				return e
			}
		}
		if e := tx.QueryRow(`SELECT id FROM users WHERE name=? AND enabled=1 AND admin=1 AND id NOT IN(SELECT user_id FROM library_accounts) AND id NOT IN(SELECT user_id FROM oidc_identities WHERE managed=1)`, name).Scan(&ownerID); e != nil {
			return errors.New("le propriétaire doit être un administrateur local actif déjà présent sur cette instance")
		}
		if e := bindOwner(tx, ownerID, name); e != nil {
			return e
		}
		for _, q := range []string{
			"INSERT INTO community_managers(user_id) SELECT id FROM users WHERE admin=1 AND id<>?",
			"DELETE FROM sessions WHERE user_id IN (SELECT id FROM users WHERE admin=1 AND id<>?)",
			"DELETE FROM password_resets WHERE user_id IN (SELECT id FROM users WHERE admin=1 OR id=?)",
			"UPDATE users SET admin=0 WHERE id<>? AND admin=1",
		} {
			if _, e := tx.Exec(q, ownerID); e != nil {
				return e
			}
		}
		return nil
	})
	if err == nil {
		a.ownerID.Store(ownerID)
	}
	return err
}

func logEvent(tx *sql.Tx, actor int64, action, subject string) error {
	_, err := tx.Exec("INSERT INTO community_events(happened,actor,action,subject) VALUES(?,?,?,?)", now(), actor, action, subject)
	return err
}
func managerActive(tx *sql.Tx, id int64) bool {
	var ok bool
	return tx.QueryRow("SELECT EXISTS(SELECT 1 FROM community_managers c JOIN users u ON u.id=c.user_id WHERE c.user_id=? AND u.enabled=1)", id).Scan(&ok) == nil && ok
}
func (a *App) role(ctx context.Context, u user, err error) (user, error) {
	if err != nil || u.ID == 0 {
		return u, err
	}
	// A proxy can identify the first user as soon as the transaction commits,
	// even before the browser receives its cookie.
	a.setupMu.RLock()
	owner := a.ownerID.Load()
	a.setupMu.RUnlock()
	if owner == 0 {
		return u, nil
	}
	if u.ID == owner && u.Admin == 1 {
		u.Role = "owner"
		return u, nil
	}
	u.Admin = 0
	u.Role = "reader"
	var active bool
	if err = a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM community_managers c JOIN users u ON u.id=c.user_id WHERE u.enabled=1 AND c.user_id=?)", u.ID).Scan(&active); err != nil {
		return user{}, err
	}
	if active {
		u.Role = "manager"
	}
	return u, nil
}
func (a *App) manageRole(ctx context.Context, u user, b M) error {
	return a.write(ctx, func(tx *sql.Tx) error { return a.manageRoleTx(tx, u, b) })
}
func (a *App) manageRoleTx(tx *sql.Tx, u user, b M) error {
	id := number(b["user"])
	if u.ID != a.ownerID.Load() || id == u.ID || id < 1 {
		return forbidden
	}

	var isManager bool
	if e := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM community_managers WHERE user_id=users.id) FROM users WHERE id=? AND admin=0 AND (enabled=1 OR ? AND id IN(SELECT user_id FROM community_managers)) AND id NOT IN (SELECT user_id FROM library_accounts UNION SELECT user_id FROM oidc_identities WHERE managed=1)`, id, str(b, "role") == "reader").Scan(&isManager); e != nil {
		return forbidden
	}
	// A stale quota editor must never promote a former manager again.
	// Earlier clients do not include the role they saw.
	if expected, ok := b["expectedRole"]; ok {
		if expected != "reader" && expected != "manager" {
			return invalid
		}
		if isManager != (expected == "manager") {
			return conflict("Le rôle de ce compte a changé. Actualisez la page.")
		}
	}
	var action string
	switch str(b, "role") {
	case "manager":
		quota := number(b["quota"])
		if text(quota) != str(b, "quota") || quota < 0 || quota > 50 {
			return bad("Choisissez une limite de 0 à 50 connexions.")
		}
		var used int64
		if e := tx.QueryRow("SELECT count(*) FROM community_servers WHERE manager=? AND retired=0", id).Scan(&used); e != nil {
			return e
		}
		if quota < used {
			return conflict("Transférez ou retirez des connexions avant de réduire la limite.")
		}
		if _, e := tx.Exec("INSERT INTO community_managers(user_id,quota) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET quota=excluded.quota", id, quota); e != nil {
			return e
		}
		if allow, ok := b["localIssues"].(bool); ok {
			if _, e := tx.Exec("UPDATE community_managers SET local_issues=? WHERE user_id=?", allow, id); e != nil {
				return e
			}
		}
		action = "Administration accordée · " + text(quota) + " connexions"
		if isManager {
			action = "Administration mise à jour · " + text(quota) + " connexions"
		}
		// Older clients can change the quota without overwriting this grant.
		if value, present := b["directLibraryAdd"]; present {
			allow, ok := value.(bool)
			if !ok {
				return invalid
			}
			if _, e := tx.Exec("UPDATE community_managers SET direct_library_add=? WHERE user_id=?", allow, id); e != nil {
				return e
			}
			if allow {
				action += " · Ajout direct de bibliothèques"
			} else {
				action += " · Validation du propriétaire"
			}
		}
	case "reader":
		if !isManager {
			return invalid
		}
		var servers, readers int64
		if e := tx.QueryRow("SELECT count(*),coalesce(sum((SELECT count(*) FROM library_accounts l WHERE l.provider=s.id)),0) FROM community_servers s WHERE s.manager=? AND s.retired=0", id).Scan(&servers, &readers); e != nil {
			return e
		}
		if servers > 0 && (!yes(b["confirmRemoval"]) || number(b["servers"]) != servers || number(b["readers"]) != readers) {
			return conflict("Vérifiez les connexions et les lecteurs avant de retirer ce rôle.")
		}
		if e := a.releaseManager(tx, id); e != nil {
			return e
		}
		action = "Administration retirée · connexions retirées"
	default:
		return invalid
	}
	if !isManager || b["role"] == "reader" {
		if _, e := tx.Exec("DELETE FROM sessions WHERE user_id=?", id); e != nil {
			return e
		}
		if _, e := tx.Exec("DELETE FROM password_resets WHERE user_id=?", id); e != nil {
			return e
		}
	}
	return logEvent(tx, u.ID, action, text(id))

}

var instanceCode = regexp.MustCompile("^[a-f0-9]{12}$")

func connector(id string) string {
	p, key, found := strings.Cut(id, "-")
	if found && instanceCode.MatchString(key) && slices.Contains(defs.Libraries, p) {
		return p
	}
	return id
}
func namedServer(id string) bool { return connector(id) != id }
func libraryName(id string, c M) string {
	return first(str(c, "serverLabel"), str(definitionsByID[connector(id)], "name"), id)
}
func libraryKeys(configs map[string]M) []string {
	ids := slices.Clone(defs.Libraries)
	for k := range configs {
		if namedServer(k) {
			ids = append(ids, k)
		}
	}
	slices.Sort(ids[len(defs.Libraries):])
	return ids
}
func (a *App) targetKeys(ctx context.Context) ([]string, error) {
	ids := slices.Clone(defs.Targets)
	if a.ownerID.Load() == 0 {
		return ids, nil
	}
	rows, e := a.query(ctx, "SELECT id FROM community_servers WHERE retired=0 AND approved=1 AND receive=1 ORDER BY id")
	for _, m := range rows {
		ids = append(ids, str(m, "id"))
	}
	return ids, e
}
func (a *App) manages(ctx context.Context, u user, id string) bool {
	if !libraryID(id) {
		return false
	}
	if !namedServer(id) {
		return u.Admin == 1
	}
	var ok bool
	return a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM community_servers WHERE id=? AND retired=0 AND approved=1 AND (?=1 OR manager=?))", id, u.Admin, u.ID).Scan(&ok) == nil && ok && (u.Admin == 1 || u.Role == "manager")
}

const allReaders = ` FROM users u LEFT JOIN library_accounts l ON l.user_id=u.id LEFT JOIN community_servers s ON s.id=l.provider AND s.retired=0
 WHERE u.id>0 AND u.admin=0 AND u.id NOT IN(SELECT user_id FROM community_managers UNION SELECT user_id FROM oidc_identities WHERE managed=1)`
const scopedReaders = allReaders + ` AND u.id IN(SELECT uid FROM acquisition_access WHERE sponsor=?)`

func (a *App) manageReader(ctx context.Context, u user, b M) error {
	id := number(b["user"])
	if id == u.ID || u.Role != "manager" {
		return forbidden
	}
	if _, err := a.one(ctx, "SELECT u.id"+scopedReaders+" AND u.id=?", u.ID, id); err != nil {
		return forbidden
	}
	switch str(b, "action") {
	case "policy":
		dest := str(obj(b["policy"]), "delivery")
		if namedServer(dest) && !a.manages(ctx, u, dest) && dest != str(obj(a.policy(id)["rules"]), "delivery") {
			return forbidden
		}
		if err := a.savePolicy(ctx, id, obj(b["policy"])); err != nil {
			return err
		}
	case "active":
		on, ok := b["enabled"].(bool)
		if !ok {
			return invalid
		}
		return a.write(ctx, func(tx *sql.Tx) error {
			if _, e := tx.Exec("UPDATE users SET enabled=? WHERE id=?", on, id); e != nil {
				return e
			}
			if _, e := tx.Exec("DELETE FROM sessions WHERE user_id=?", id); e != nil {
				return e
			}
			return logEvent(tx, u.ID, "État du lecteur modifié", text(id))
		})
	default:
		return invalid
	}
	return a.exec(ctx, "INSERT INTO community_events(happened,actor,action,subject) VALUES(?,?,?,?)", now(), u.ID, "Droits du lecteur modifiés", text(id))
}
