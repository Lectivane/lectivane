package core

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

// Visibility follows the reporting account, independent of the book's origin.
// Bind ?1 to the viewer and ?2 to their local administrator flag.
const delegatedIssue = `(CASE
 WHEN EXISTS(SELECT 1 FROM library_accounts l JOIN community_servers s ON s.id=l.provider WHERE l.user_id=i.user_id)
 THEN EXISTS(SELECT 1 FROM library_accounts l JOIN community_servers s ON s.id=l.provider
             WHERE l.user_id=i.user_id AND s.manager=?1 AND (s.retired=0 OR ?2=1))
 ELSE ?2=1 OR (NOT EXISTS(SELECT 1 FROM library_accounts l WHERE l.user_id=i.user_id)
  AND EXISTS(SELECT 1 FROM community_managers m WHERE m.user_id=?1 AND local_issues=1))
 END)`

// Only the reporting account and authorized administrators can follow a discussion.
// The activity feed carries summaries, never the text of the conversation.
func (a *App) issues(ctx context.Context, u user) ([]M, error) {
	return a.issueDetails(ctx, u, "", nil)
}

const issueVisibility = ` (i.user_id=?1 OR ` + delegatedIssue + `) AND (i.purge_at IS NULL OR i.purge_at>?3)`

func (a *App) issueDetails(ctx context.Context, u user, condition string, params []any) ([]M, error) {
	args := append([]any{u.ID, u.Admin, now()}, params...)
	rows, err := a.query(ctx, `SELECT i.id,i.user_id,u.name,i.format,i.category,i.origin,i.status,i.created,i.updated,i.purge_at AS purgeAt,
  (SELECT count(*) FROM issue_events e WHERE e.issue_id=i.id) AS events,b.data,`+delegatedIssue+` AS delegated,d.data AS edition,d.revision
  FROM book_issues i JOIN users u ON u.id=i.user_id JOIN books b ON b.id=i.book_id
  LEFT JOIN library_editions d ON (d.origin,d.book_id,d.format)=(i.origin,i.book_id,i.format)
  WHERE `+issueVisibility+condition+` ORDER BY i.updated DESC,i.id DESC`, args...)
	for _, row := range rows {
		b := visible(decode(row["data"]))
		if row["edition"] != nil {
			applyEdition(b, decode(row["edition"]), str(row, "format"), str(row, "revision"))
		}
		delete(row, "revision")
		delete(row, "edition")
		row["book"] = M{"id": b["id"], "title": b["title"], "author": b["author"], "art": b["art"], "cover": b["cover"]}
		delete(row, "data")
		if action := issueArchiveAction(str(row, "status"), yes(row["delegated"]), number(row["purgeAt"])); action != "" {
			row["archiveAction"] = action
		}
	}
	return rows, err
}

// A thread and its actions must refer to the same revision. Read the
// reporter and the delegation again in the write transaction on submission.
type issueState struct {
	owner, updated, purgeAt      int64
	status, book, format, origin string
	delegated                    bool
}

func loadIssue(ctx context.Context, tx *sql.Tx, u user, id int64) (issueState, error) {
	var s issueState
	err := tx.QueryRowContext(ctx, `SELECT user_id,status,updated,book_id,format,origin,coalesce(purge_at,0),`+delegatedIssue+` AS delegated FROM book_issues i
		WHERE id=?3 AND (user_id=?1 OR delegated) AND (purge_at IS NULL OR purge_at>?4)`, u.ID, u.Admin, id, now()).
		Scan(&s.owner, &s.status, &s.updated, &s.book, &s.format, &s.origin, &s.purgeAt, &s.delegated)
	if errors.Is(err, sql.ErrNoRows) {
		return issueState{}, missing
	}
	return s, err
}

func issueArchiveAction(status string, delegated bool, purgeAt int64) string {
	if status != "resolved" || !delegated {
		return ""
	}
	if purgeAt != 0 {
		return "restore"
	}
	return "archive"
}

func (s issueState) commands(u user) []string {
	if s.status == "resolved" {
		commands := []string{"open"}
		if action := issueArchiveAction(s.status, s.delegated, s.purgeAt); action != "" {
			commands = append(commands, action)
		}
		return commands
	}
	commands := []string{"reply"}
	if s.delegated || u.Admin == 1 {
		if s.status == "open" {
			commands = append(commands, "working")
		}
		commands = append(commands, "resolved")
	}
	return commands
}

func (a *App) issueThread(ctx context.Context, u user, id int64) (M, error) {
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	s, err := loadIssue(ctx, tx, u, id)
	if err != nil {
		return nil, err
	}
	rows, err := rowsOf(ctx, tx, `SELECT e.id,e.created,e.message,e.status,e.user_id,u.name,u.admin
  FROM issue_events e JOIN users u ON e.user_id=u.id WHERE e.issue_id=? ORDER BY e.id`, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, missing
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return M{"events": rows, "commands": s.commands(u), "updated": s.updated, "purgeAt": s.purgeAt}, nil
}

func issueMessage(b M) (string, error) {
	message := strings.TrimSpace(str(b, "message"))
	if utf8.RuneCountInString(message) > 2000 || strings.ContainsRune(message, 0) {
		return "", bad("Limitez le message à 2 000 caractères.")
	}
	return message, nil
}

func duplicateIssue(tx *sql.Tx, owner int64, book, format, origin string) error {
	var found bool
	err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM book_issues WHERE user_id=? AND book_id=? AND format=? AND origin=? AND status <> 'resolved')`, owner, book, format, origin).Scan(&found)
	if err != nil {
		return err
	}
	if found {
		return conflict("Un signalement est déjà ouvert pour cet exemplaire. Ajoutez un message au suivi existant.")
	}
	return nil
}

func (a *App) reportIssue(ctx context.Context, u user, b M) (M, error) {
	book, format, origin, category := str(b, "book"), str(b, "format"), str(b, "origin"), str(b, "category")
	if book == "" || !among(format, "book", "audio") || !among(category, "wrong", "edition", "file", "language", "missing", "metadata", "audio", "other") || (category == "audio" && format != "audio") {
		return nil, invalid
	}
	message, err := issueMessage(b)
	if err != nil {
		return nil, err
	}
	if message == "" {
		return nil, bad("Décrivez le problème rencontré.")
	}
	var id int64
	err = a.write(ctx, func(tx *sql.Tx) error {
		var raw string
		err := tx.QueryRow("SELECT data FROM books WHERE id=?", book).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return missing
		}
		if err != nil {
			return err
		}
		if !slices.Contains(stringsOf(decode(raw)["formats"]), format) {
			return bad("Format incompatible avec ce livre.")
		}
		if origin != "" {
			if !libraryID(origin) && origin != "local" && origin != "personal:"+text(u.ID) {
				return invalid
			}
			var exists bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM library WHERE origin=? AND book_id=? AND format=?)", origin, book, format).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return conflict("Cet exemplaire a changé. Rouvrez la fiche du livre.")
			}
		}
		if err := duplicateIssue(tx, u.ID, book, format, origin); err != nil {
			return err
		}
		at := now()
		res, err := tx.Exec(`INSERT INTO book_issues(user_id,book_id,format,origin,category,status,created,updated)
    VALUES(?,?,?,?,?,'open',?,?)`, u.ID, book, format, origin, category, at, at)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		_, err = tx.Exec("INSERT INTO issue_events(issue_id,user_id,created,status,message) VALUES(?,?,?,'open',?)", id, u.ID, at, message)
		return err
	})
	return M{"id": id}, err
}

func (a *App) updateIssue(ctx context.Context, u user, id int64, b M) error {
	message, err := issueMessage(b)
	if err != nil {
		return err
	}
	next := str(b, "status")
	action := str(b, "action")
	return a.write(ctx, func(tx *sql.Tx) error {
		s, err := loadIssue(ctx, tx, u, id)
		if err != nil {
			return err
		}
		if action != "" && !s.delegated {
			return forbidden
		}
		if next != "" && u.Admin != 1 && !s.delegated && (next != "open" || s.status != "resolved") {
			return forbidden
		}
		if (next != "" || action != "") && number(b["updated"]) != s.updated {
			return conflict("Le suivi a changé. Consultez le dernier message avant de modifier le statut.")
		}
		at := max(now(), s.updated+1)
		commands := s.commands(u)
		if action != "" {
			if next != "" || message != "" || !among(action, "archive", "restore") || !slices.Contains(commands, action) {
				return invalid
			}
			var deadline any
			if action == "archive" {
				deadline = at + 30*day
			}
			if _, err := tx.Exec("UPDATE book_issues SET updated=?,purge_at=? WHERE id=?", at, deadline, id); err != nil {
				return err
			}
			_, err = tx.Exec("INSERT INTO issue_events(issue_id,user_id,created,status,message) VALUES(?,?,?,?,'')", id, u.ID, at, action)
			return err
		}
		if next == "" {
			if !slices.Contains(commands, "reply") {
				return conflict("Rouvrez le signalement pour poursuivre la discussion.")
			}
			if message == "" {
				return bad("Écrivez un message avant de l’envoyer.")
			}
		} else if !among(next, "working", "resolved", "open") || !slices.Contains(commands, next) {
			return invalid
		}
		if next == "open" {
			if err := duplicateIssue(tx, s.owner, s.book, s.format, s.origin); err != nil {
				return err
			}
		}
		if _, err := tx.Exec("INSERT INTO issue_events(issue_id,user_id,created,status,message) VALUES(?,?,?,nullif(?,''),?)", id, u.ID, at, next, message); err != nil {
			return err
		}
		// A reader can still reopen their own issue during the grace period.
		_, err = tx.Exec("UPDATE book_issues SET updated=?,status=?,purge_at=NULL WHERE id=?", at, first(next, s.status), id)
		return err
	})
}

// Keep each maintenance pass bounded. The foreign key removes just the
// discussion of the expired issue. Never remove a book or a library file here.
func (a *App) purgeIssues(ctx context.Context, cutoff int64) error {
	result, err := a.writer.ExecContext(ctx, `DELETE FROM book_issues WHERE id IN
 (SELECT id FROM book_issues WHERE status='resolved' AND purge_at<=? ORDER BY purge_at LIMIT 100)`, cutoff)
	if err != nil {
		return err
	}
	if count, _ := result.RowsAffected(); count > 0 {
		a.notify("refresh")
	}
	return nil
}
