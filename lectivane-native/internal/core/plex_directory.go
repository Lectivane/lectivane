package core

import (
	"context"
	"database/sql"
	"encoding/xml"
	"slices"
	"strconv"
	"strings"
)

// Only the manager who registered this exact server may read its shares.
// A Lectivane owner approving a delegated server does not inherit that right.
func (a *App) plexDirectoryServer(ctx context.Context, u user, id string) (string, string, error) {
	var machine, label string
	if a.cfg.Offline || u.Proxy || !among(u.Role, "owner", "manager") || a.db.QueryRowContext(ctx, "SELECT s.url,s.label"+activePlex+" AND s.id=? AND s.manager=?", id, u.ID).Scan(&machine, &label) != nil {
		return "", "", forbidden
	}
	return machine, label, nil
}

// plex.tv's directory contains shares on multiple servers and private fields.
// Retain only usable account names and immutable user IDs for this machine.
type plexSharedUser struct {
	ID         string `xml:"id,attr"`
	Username   string `xml:"username,attr"`
	Restricted bool   `xml:"restricted,attr"`
	Managed    bool   `xml:"managed,attr"`
	Pending    bool   `xml:"pending,attr"`
	Servers    []struct {
		Machine   string `xml:"machineIdentifier,attr"`
		Pending   bool   `xml:"pending,attr"`
		Libraries string `xml:"numLibraries,attr"`
		All       bool   `xml:"allLibraries,attr"`
	} `xml:"Server"`
}

func plexSharedReaders(data []byte, machine string, owner int64) ([]directoryReader, error) {
	var doc struct {
		XMLName xml.Name         `xml:"MediaContainer"`
		Users   []plexSharedUser `xml:"User"`
	}
	if len(data) > 4<<20 || xml.Unmarshal(data, &doc) != nil || len(doc.Users) > 2000 {
		return nil, invalid
	}
	seen := map[int64]bool{owner: true}
	readers := []directoryReader{}
	for _, person := range doc.Users {
		id, err := strconv.ParseInt(person.ID, 10, 64)
		if err != nil || id <= 0 || seen[id] || person.Restricted || person.Managed || person.Pending || strings.Contains(person.Username, "@") || len(person.Username) > 80 {
			continue
		}
		reader, ok := directoryEntry("plex", M{"id": text(id), "username": person.Username})
		if !ok {
			continue
		}
		for _, share := range person.Servers {
			if !share.Pending && (share.All || share.Libraries != "0") && subjectPattern.MatchString(share.Machine) && plexMachine(share.Machine) == machine {
				readers = append(readers, reader)
				seen[id] = true
				break
			}
		}
	}
	slices.SortFunc(readers, func(a, b directoryReader) int {
		return strings.Compare(strings.ToLower(a.login), strings.ToLower(b.login))
	})
	return readers, nil
}

func (a *App) previewPlex(ctx context.Context, u user, f plexFlow, h headers, owner int64) (M, error) {
	machine, label, err := a.plexDirectoryServer(ctx, u, f.directory)
	if err != nil || !f.has(machine) {
		return nil, bad("Utilisez le compte Plex propriétaire de ce serveur.")
	}
	h["Accept"] = "application/xml"
	data, _, fetchErr := request(ctx, a.client, plexIssuer+"/api/users/", h, nil)
	if fetchErr != nil && among(safeError(fetchErr), "HTTP 301", "HTTP 302", "HTTP 308", "HTTP 404") {
		data, _, fetchErr = request(ctx, a.client, plexIssuer+"/api/users", h, nil)
	}
	var readers []directoryReader
	if fetchErr == nil {
		readers, fetchErr = plexSharedReaders(data, machine, owner)
	}
	if current, _, e := a.plexDirectoryServer(ctx, u, f.directory); e != nil || current != machine || f.expires <= now() {
		return nil, forbidden
	}
	rows, err := a.query(ctx, "SELECT l.subject FROM library_accounts l JOIN community_servers s ON s.id=l.provider WHERE s.provider='plex' AND NOT s.retired")
	if err != nil {
		return nil, err
	}
	linked := map[string]bool{}
	for _, row := range rows {
		linked[str(row, "subject")] = true
	}
	snap := directoryPreview{provider: f.directory, base: machine, plex: true, allowInvite: fetchErr != nil || len(readers) == 0}
	cfg := M{"serverLabel": label, "onlyImported": true, "plex": true, "unavailable": fetchErr != nil, "allowInvite": snap.allowInvite}
	return a.directoryResult(ctx, u, snap, cfg, readers, directoryHints{linked: linked, render: true}), nil
}

func plexAccountExists(tx *sql.Tx, subject string) (bool, error) {
	var used bool
	err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM library_accounts l JOIN community_servers s ON s.id=l.provider WHERE s.provider='plex' AND NOT s.retired AND l.subject=?)", subject).Scan(&used)
	return used, err
}

func checkPlexPreview(tx *sql.Tx, u user, snap directoryPreview) error {
	var machine string
	if !snap.plex || u.Proxy || snap.until <= now() || tx.QueryRow("SELECT s.url"+activePlex+" AND s.manager=? AND s.id=?", u.ID, snap.provider).Scan(&machine) != nil || machine != snap.base {
		return forbidden
	}
	return nil
}

func importPlexReaders(tx *sql.Tx, u user, snap directoryPreview, chosen []directoryReader) (int, error) {
	if err := checkPlexPreview(tx, u, snap); err != nil {
		return 0, err
	}
	added := 0
	for _, reader := range chosen {
		used, err := plexAccountExists(tx, reader.subject)
		if err != nil {
			return 0, err
		}
		if used {
			continue
		}
		if _, err = createLibraryReader(tx, snap.provider, plexIssuer, reader.subject, reader.login, snap.profile); err != nil {
			return 0, err
		}
		if _, err = tx.Exec("DELETE FROM plex_requests WHERE subject=?", reader.subject); err != nil {
			return 0, err
		}
		added++
	}
	if added > 0 {
		return added, logEvent(tx, u.ID, "Import de lecteurs · "+text(added), snap.provider)
	}
	return 0, nil
}

// Fallback is available only after proving server ownership to Plex.
// The link lets one member reply privately. It never grants access by itself.
func (a *App) plexInvite(ctx context.Context, u user, b M) (M, error) {
	if a.cfg.Offline || u.Proxy || !among(u.Role, "owner", "manager") {
		return nil, forbidden
	}
	a.lock.Lock()
	snap, ok := a.directories[u.ID]
	ok = ok && snap.allowInvite && equal(snap.token, str(b, "token"))
	if ok {
		delete(a.directories, u.ID)
	}
	a.lock.Unlock()
	if !ok {
		return nil, conflict("Cet aperçu a expiré ou a déjà été utilisé. Rechargez la liste des utilisateurs.")
	}
	secret := random()
	err := a.write(ctx, func(tx *sql.Tx) error {
		if err := checkPlexPreview(tx, u, snap); err != nil {
			return err
		}
		_, err := tx.Exec("INSERT OR REPLACE INTO plex_invitations(source,manager,token_hash,expires) VALUES(?,?,?,?)", snap.provider, u.ID, digest(secret), now()+day)
		if err != nil {
			return err
		}
		return logEvent(tx, u.ID, "Invitation Plex créée", snap.provider)
	})
	if err != nil {
		return nil, err
	}
	return M{"path": "/connexion#plex-invite=" + secret}, nil
}
