package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// b is the requested edition, m is a possible holding or pending request.
// work contains the normalized title and the sorted author names. An ISBN
// can fill in a missing author, but cannot contradict a known author or tome.
// Differently titled series editions are resolved separately by volumeState.
const sameBookSQL = `(m.id=b.id OR (
 (m.work=b.work AND substr(b.work,instr(b.work,'|')+1) NOT IN ('','auteur inconnu')
  OR b.isbn<>'' AND m.isbn=b.isbn AND substr(m.work,1,instr(m.work,'|'))=substr(b.work,1,instr(b.work,'|'))
  AND (m.work=b.work OR substr(b.work,instr(b.work,'|')+1) IN ('','auteur inconnu')
                     OR substr(m.work,instr(m.work,'|')+1) IN ('','auteur inconnu')))
 AND NOT (coalesce(json_extract(b.data,'$.archiveShelf'),'') IN ('manga','bd','book')
          AND coalesce(json_extract(m.data,'$.archiveShelf'),'') IN ('manga','bd','book')
          AND json_extract(b.data,'$.archiveShelf')<>json_extract(m.data,'$.archiveShelf'))
 AND coalesce(nullif(json_extract(b.data,'$.seriesNumber'), '')=nullif(json_extract(m.data,'$.seriesNumber'), ''),true)))`

const ownedSQL = `SELECT EXISTS(SELECT 1 FROM books b JOIN library l JOIN books m ON m.id=l.book_id
 WHERE b.id=? AND l.format=? AND (l.origin NOT LIKE 'personal:%' OR l.origin=?) AND ` + sameBookSQL + `)`

// Writes use BEGIN IMMEDIATE so a second reader cannot insert a duplicate between checks.
func (a *App) changeBook(ctx context.Context, u user, op string, in input) error {
	return a.write(ctx, func(tx *sql.Tx) error {
		return changeBookTx(tx, u, op, in)
	})
}

// Manual approval applies to the whole format, including a file chosen from a
// source with a legacy "direct" permission. Administrators may approve a file.
func canLaunch(u user, rules M, format string) bool {
	mode := permission(rules, format)
	return format != "review" && mode != "deny" && (u.Admin == 1 || mode == "auto")
}

func changeBookTx(tx *sql.Tx, u user, op string, in input) error {
	return changeCheckedBookTx(tx, u, op, in, false)
}

func changeCheckedBookTx(tx *sql.Tx, u user, op string, in input, checkedVolume bool) error {
	var raw string
	err := tx.QueryRow("SELECT data FROM books WHERE id=?", in.ID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return fail{404, "Livre introuvable."}
	}
	if err != nil {
		return err
	}
	if op == "favorites" {
		q := "INSERT OR IGNORE INTO favorites VALUES(?,?)"
		if in.Remove {
			q = "DELETE FROM favorites WHERE user_id=? AND book_id=?"
		}
		_, err = tx.Exec(q, u.ID, in.ID)
		return err
	}
	var b struct {
		Title, Author string
		Formats       []string
	}
	if err = json.Unmarshal([]byte(raw), &b); err != nil {
		return err
	}
	if !slices.Contains(b.Formats, in.Format) {
		return fail{400, "Format incompatible."}
	}
	personal := fmt.Sprintf("personal:%d", u.ID)
	if op == "library" {
		origin := personal
		if u.Admin == 1 {
			origin = "local"
		}
		q := "INSERT OR IGNORE INTO library VALUES(?,?,?)"
		if in.Remove {
			q = "DELETE FROM library WHERE origin=? AND book_id=? AND format=?"
		}
		_, err = tx.Exec(q, origin, in.ID, in.Format)
		return err
	}
	var rules string
	var daily int
	if err = tx.QueryRow("SELECT rules,daily FROM policies WHERE user_id=?", u.ID).Scan(&rules, &daily); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var policy map[string]any
	if rules != "" {
		if err = json.Unmarshal([]byte(rules), &policy); err != nil {
			return err
		}
	}
	category, reason, snapshot, err := requestClassification(tx, in, decode(raw), policy)
	if err != nil {
		return err
	}
	mode := permission(policy, category)
	if mode == "deny" {
		return fail{403, "Les demandes de ce type de livre sont bloquées pour ce compte."}
	}
	now := time.Now()
	if daily > 0 {
		var count int
		if err = tx.QueryRow(requestsInWindow, u.ID, now.Add(-24*time.Hour).UnixMilli()).Scan(&count); err != nil {
			return err
		}
		if count >= daily {
			return fail{429, "Vous avez atteint la limite de demandes sur 24 heures."}
		}
	}
	var alreadyHeld, alreadyRequested bool
	if !checkedVolume {
		alreadyHeld, alreadyRequested, err = volumeState(tx, in.ID, in.Format, personal)
		if err != nil {
			return err
		}
	}
	var owned, pending bool
	if err = tx.QueryRow(ownedSQL, in.ID, in.Format, personal).Scan(&owned); err != nil {
		return err
	}
	if owned || alreadyHeld {
		return fail{409, "Ce format est déjà dans votre bibliothèque."}
	}
	if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM books b JOIN requests r JOIN books m ON m.id=r.book_id WHERE b.id=? AND r.format=? AND r.status IN ('pending','waiting','queued','running','failed') AND `+sameBookSQL+`)`, in.ID, in.Format).Scan(&pending); err != nil {
		return err
	}
	if pending || alreadyRequested {
		return fail{409, "Une demande existe déjà pour ce titre et ce format."}
	}
	route := loadAccess(context.Background(), tx, u.ID)
	if in.Choice != nil && route.requestOnly {
		return forbidden
	}
	if in.Choice != nil && (!route.active || str(in.Choice.data, "binding") != route.key()) {
		return staleRoute
	}
	size := int64(0)
	if in.Choice != nil {
		size = number(in.Choice.data["size"])
	}
	if err = limits(tx, route, M{"user_id": u.ID}, size, true); err != nil {
		return err
	}
	status := "pending"
	delegated := route.autoReader() && policy["torrent"] != "deny" && category != "review"
	automatic := delegated || mode == "auto" && route.active && !route.requestOnly
	// A personal request without a file needs a choice, not a second approval.
	// Only the authenticated owner on the central route can defer that choice.
	deferred := in.Choice == nil && u.Role == "owner" && u.Admin == 1 && route.manager == 0 && route.active && !route.requestOnly
	if in.DeferChoice {
		if !deferred {
			return forbidden
		}
		// Respect the explicit choice even if the policy changed since the form was opened.
		automatic = false
	}
	if automatic || deferred {
		status = "waiting"
	}
	if in.Choice != nil {
		c := in.Choice
		src := str(c.data, "source")
		if policy[src] == "deny" {
			return forbidden
		}
		if yes(c.data["distant"]) {
			config := encoded(route.indexer)
			if route.manager == 0 {
				if err := tx.QueryRow("SELECT config FROM services WHERE id='prowlarr'").Scan(&config); err != nil {
					return err
				}
			}
			if !showDistant(u, policy, decode(config)) {
				return forbidden
			}
			c.direct = c.direct && (u.Admin == 1 || yes(c.data["readerConfirmed"]))
		}
		if yes(c.data["readerConfirmed"]) && policy["distantResults"] != "confirm" {
			return forbidden
		}
		c.direct = c.direct && canLaunch(u, policy, category)
		if c.direct && u.Admin != 1 {
			c.data["readerAuto"] = true
		}
		if c.direct {
			status = "queued"
		} else {
			status = "pending"
		}
	}
	note := []rune(strings.TrimSpace(in.Note))
	var id int64
	err = tx.QueryRow(`INSERT INTO requests(id,user_id,book_id,format,status,note,created,updated,category,classified_by,classification)
 SELECT 1+max(highest,coalesce((SELECT max(id) FROM requests),0)),?,?,?,?,?,?,?,?,?,? FROM removed_request_id RETURNING id`, u.ID, in.ID, in.Format, status, string(note[:min(len(note), 500)]), now.UnixMilli(), now.UnixMilli(), category, reason, snapshot).Scan(&id)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE requests SET responsible=?,resource_revision=? WHERE id=?", route.manager, route.revision, id); err != nil {
		return err
	}
	if in.Mail != nil {
		if err = saveMailChoice(tx, id, u.ID, in.Format, *in.Mail, in.MailAddress); err != nil {
			return err
		}
	}
	if _, err = tx.Exec("INSERT INTO request_languages SELECT ?,language FROM reading_languages WHERE user_id=? AND language<>'any'", id, u.ID); err != nil {
		return err
	}
	if choice := in.Choice; choice != nil {
		choice.id = id
		var opts any
		if choice.direct {
			opts = encoded(choice.data)
		} else if _, err = tx.Exec("INSERT INTO proposals VALUES(?,?,?,?)", id, limit(choice.data["chosenLabel"], 360), encoded(choice.data), now.UnixMilli()+day); err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE requests SET source=?,options=? WHERE id=?", choice.data["source"], opts, id); err != nil {
			return err
		}
	}
	if status == "waiting" && automatic {
		if delegated {
			if _, err = tx.Exec("UPDATE requests SET options=? WHERE id=?", encoded(M{"delegatedGrant": route.grant}), id); err != nil {
				return err
			}
		}
		if _, err = tx.Exec("INSERT INTO autoselect(request_id,phase) VALUES(?,'searching')", id); err != nil {
			return err
		}
	}
	return queueNotification(tx, id, status)
}

// Only the requester's configured destination may receive an automatic delivery.
func saveMailChoice(tx *sql.Tx, id, uid int64, format string, wanted bool, expected string) error {
	var signature string
	if wanted {
		var address, device, raw string
		err := tx.QueryRow(`SELECT address,device,config FROM recipients JOIN services ON services.id='smtp' WHERE user_id=?`, uid).Scan(&address, &device, &raw)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		c := decode(raw)
		useDevice := expected != "" && device == expected
		if useDevice {
			if format != "book" {
				return bad("La liseuse reçoit uniquement les livres numériques.")
			}
			address = device
		}
		if !email(address) || !yes(c["enabled"]) || !slices.Contains(stringsOf(c["formats"]), format) {
			return bad("Vérifiez votre adresse d’envoi et les formats autorisés pour la livraison par mail.")
		}
		if expected != "" && address != expected {
			return bad("Votre adresse de réception a changé. Rouvrez la demande.")
		}
		signature = digest(address)
		if useDevice {
			signature = "device:" + signature
		}
	}
	_, err := tx.Exec("INSERT INTO request_mail(request_id,wanted,address_digest) VALUES(?,?,?)", id, wanted, signature)
	return err
}
