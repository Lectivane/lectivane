package core

import (
	"context"
	"database/sql"
	"path/filepath"
	"regexp"
	"strings"
)

// Old accounts have no explicit comic rules. Keep following their book rule
// until an administrator saves a per-category choice.
func permission(rules M, k string) string {
	switch k {
	case "manga", "bd":
		return first(str(rules, k), str(rules, "book"), "request")
	case "book", "audio":
		return first(str(rules, k), "request")
	case "review":
		if anyPrintAllowed(rules) {
			return "request"
		}
	}
	return "deny"
}

func anyPrintAllowed(rules M) bool {
	for _, k := range []string{"book", "manga", "bd"} {
		if permission(rules, k) != "deny" {
			return true
		}
	}
	return false
}

func requestKind(r M) string {
	if r["format"] == "audio" {
		return "audio"
	}
	return first(str(r, "category"), str(r, "format"))
}

func libraryAssetKind(rules, settings M, format string, row M, ext string) string {
	kind := format
	if str(row, "category") != "" {
		kind = requestKind(row)
	} else if format == "book" {
		book := decode(row["data"])
		kind, _ = classify(book, M{"ext": ext}, settings, rules, "", "")
		evidence, _ := printEvidence(book)
		if fromShelf := str(book, "archiveShelf"); evidence == "" && among(fromShelf, "book", "manga", "bd", "review") {
			kind = fromShelf
		}
	}
	return kind
}
func allowLibraryFile(rules, settings M, format string, row M, ext string) bool {
	kind := libraryAssetKind(rules, settings, format, row, ext)
	if format == "book" && str(row, "category") == "" {
		if match := str(decode(row["data"]), "archiveMatch"); among(match, "manga", "bd") && permission(rules, match) == "deny" {
			return false
		}
	}
	if kind == "review" {
		return permission(rules, "manga") != "deny" && permission(rules, "bd") != "deny" && permission(rules, "book") != "deny"
	}
	return permission(rules, kind) != "deny"
}

func classificationSettings(b M) M {
	return M{"enabled": yes(b["enabled"]), "cbz": first(str(b, "cbz"), "review"), "cbr": first(str(b, "cbr"), "review")}
}

func checkedClassification(b M) (M, error) {
	c := classificationSettings(b)
	for _, k := range []string{"cbz", "cbr"} {
		if !among(str(c, k), "book", "manga", "bd", "review") {
			return nil, invalid
		}
	}
	return c, nil
}

var mangaGenre = regexp.MustCompile(`\b(mangas?|manhwas?|manhuas?|shonen|shounen|shojo|shoujo|seinen|josei)\b`)
var bdGenre = regexp.MustCompile(`\b(bds?|bandes? dessinees?|comics?|romans? graphiques?|graphic novels?)\b`)
var comicFormat = regexp.MustCompile(`\b(cbz|cbr)\b`)

// A provider may put a broad subject such as Fantasy before the media type.
// Prefer its more specific genre, including when Manga follows Graphic Novels.
func primaryGenre(values any) string {
	var fallback, comic string
	for _, s := range stringsOf(values) {
		if fallback == "" {
			fallback = s
		}
		switch genreKind(s) {
		case "manga":
			return s
		case "bd":
			comic = s
		}
	}
	return first(comic, fallback)
}

func genreKind(value string) string {
	s := canonical(value)
	// Several catalogues use the parent category "BD et mangas" for both.
	manga, bd := mangaGenre.MatchString(s), bdGenre.MatchString(s)
	if manga == bd {
		return ""
	}
	if manga {
		return "manga"
	}
	return "bd"
}

func fileKind(opts M, filename string) string {
	if ext := extension(filename); compatible("book", ext) && ext != "zip" {
		return ext
	}
	if ext := strings.ToLower(str(opts, "ext")); compatible("book", ext) && ext != "zip" {
		return ext
	}
	return comicFormat.FindString(canonical(first(str(opts, "chosenLabel"), str(opts, "title"), str(opts, "name"))))
}

// The global switch controls routing, never whether a blocked category is
// enforced. Trusted metadata takes precedence over a generic archive suffix.
func classify(book, opts, settings, rules M, declared, filename string) (string, string) {
	if !yes(settings["enabled"]) {
		settings = nil
	}
	kind, reason := printEvidence(book)
	label := first(str(opts, "releaseTitle"), str(opts, "title"), str(opts, "chosenLabel"), str(opts, "name"))
	hint := releaseKind(book, label)
	fileHint := releaseKind(book, filepath.Base(filename))
	if hint != "" && fileHint != "" && hint != fileHint {
		return "review", "conflict"
	}
	hint = first(hint, fileHint)
	source := genreKind(str(opts, "categoryHint"))
	if hint == "" {
		hint = source
	}
	if kind == "" {
		kind, reason = hint, "label"
	}
	if hint != "" && kind != hint && (hint != source || reason == "label") {
		kind, reason = "review", "conflict"
	}
	ext := fileKind(opts, filename)
	if settings != nil {
		if kind != "" {
			return kind, reason
		}
		if among(ext, "cbz", "cbr") {
			return first(str(settings, ext), "review"), ext
		}
		return "book", "default"
	}
	// A manual selection is not evidence that a different permission applies.
	// Never silently increase a reader's rights by relabelling a file.
	if kind != "" {
		if declared == "" || kind == declared || kind == "review" || permission(rules, kind) != permission(rules, declared) {
			return kind, reason
		}
	}
	if kind == "" && among(ext, "cbz", "cbr") && (permission(rules, "manga") != permission(rules, "bd") || permission(rules, "book") != permission(rules, "manga")) {
		return "review", "archive"
	}
	if kind == "" && declared != "" && declared != "book" && permission(rules, declared) == "auto" && permission(rules, "book") != "auto" {
		return "review", "manual"
	}
	return first(declared, "book"), "manual"
}

func requestClassification(tx *sql.Tx, in input, book, rules M) (kind, reason, snapshot string, err error) {
	if in.Format == "audio" {
		if in.Category != "" && in.Category != "audio" {
			err = invalid
		}
		return "audio", "", "", err
	}
	if in.Format != "book" || !among(in.Category, "", "book", "manga", "bd") {
		return "", "", "", invalid
	}
	var raw string
	if err = tx.QueryRow("SELECT coalesce((SELECT config FROM services WHERE id='classification'),'{}')").Scan(&raw); err != nil {
		return
	}
	settings := classificationSettings(decode(raw))
	if yes(settings["enabled"]) {
		snapshot = encoded(settings)
	}
	var opts M
	if in.Choice != nil {
		opts = in.Choice.data
	} else {
		opts = obj(book["release"])
	}
	if in.seriesGenre != "" && genreKind(str(book, "genre")) == "" {
		book["genre"] = in.seriesGenre
	}
	kind, reason = classify(book, opts, settings, rules, in.Category, "")
	return
}

func transferKind(r, opts, rules M, filename string) (string, string) {
	if r["format"] != "book" || r["classified_by"] == "admin" || r["classified_by"] == "" {
		return requestKind(r), str(r, "classified_by")
	}
	book := decode(r["data"])
	if r["classified_by"] == "genre" && genreKind(str(book, "genre")) == "" {
		book["genre"] = requestKind(r)
	}
	current := requestKind(r)
	kind, reason := classify(book, opts, decode(r["classification"]), rules, current, filename)
	// A generic file name from a client (e.g. "04.pdf") does not undo
	// positive category evidence from the originally selected release.
	if among(current, "bd", "manga") && r["classified_by"] == "label" {
		if among(reason, "default", "cbz", "cbr") {
			return current, "label"
		}
		if kind != current {
			return "review", "conflict"
		}
	}
	return kind, reason
}

// Re-evaluate the release selected by the administrator or automatic search.
// The write shares the transaction that checks the rights and starts the job.
func authorizeKind(tx *sql.Tx, r, opts, rules M, auto bool) error {
	kind, reason := transferKind(r, opts, rules, "")
	if kind == "review" {
		return conflict("Classez d’abord cette demande dans Livres, Mangas ou Bandes dessinées.")
	}
	mode := permission(rules, kind)
	if mode == "deny" || auto && mode != "auto" {
		return forbidden
	}
	if kind != requestKind(r) || reason != str(r, "classified_by") {
		if _, err := tx.Exec("UPDATE requests SET category=?,classified_by=? WHERE id=?", kind, reason, r["id"]); err != nil {
			return err
		}
	}
	return nil
}

// Some clients report only a directory. Consult the list of completed files
// without copying the book or trusting a path supplied by a reader.
func (a *App) finishedKind(ctx context.Context, r M, result transfer) (string, string) {
	if r["format"] != "book" || r["classified_by"] == "admin" || result.filename == "" && !result.external {
		return requestKind(r), str(r, "classified_by")
	}
	name := first(result.filename, result.clientPath)
	opts := decode(r["options"])
	rules := obj(a.policy(number(r["user_id"]))["rules"])
	if result.external && !compatible("book", extension(name)) && (str(r, "classification") != "" || permission(rules, "book") != permission(rules, "manga") || permission(rules, "book") != permission(rules, "bd")) {
		c := a.transferConfig(r)
		if path := incomingPath(c, M{"client_path": result.clientPath}, ""); path != "" {
			if file, err := incoming(ctx, path, "book", "", c); err == nil {
				name = file.Name()
				_ = file.Close()
			}
		}
		if result.torrentHash != "" && !compatible("book", extension(name)) {
			if parts, err := a.torrentFiles(ctx, c, result.torrentHash, "book"); err == nil && len(parts) == 1 {
				name = parts[0].Name
			}
		}
	}
	kind, reason := transferKind(r, opts, rules, name)
	if kind != requestKind(r) && permission(rules, kind) != "auto" {
		return "review", "changed"
	}
	return kind, reason
}

// An ambiguous request stays on hold until an administrator resolves it.
// Never resend a previously accepted import or mail.
func (a *App) resolveCategory(ctx context.Context, r, b M) error {
	k := str(b, "category")
	if r["format"] != "book" || !among(k, "book", "manga", "bd") {
		return invalid
	}
	id := number(r["id"])
	if !among(str(r, "status"), "pending", "waiting", "failed", "done") || number(b["updated"]) != number(r["updated"]) {
		return conflict("Actualisez la demande avant de la classer.")
	}
	if permission(obj(a.policy(number(r["user_id"]))["rules"]), k) == "deny" {
		return forbidden
	}
	result, e := a.writer.ExecContext(ctx, `UPDATE requests SET category=?,classified_by='admin',updated=?
 WHERE id=? AND updated=? AND status=? AND NOT EXISTS(SELECT 1 FROM imports WHERE request_id=? AND status NOT IN ('failed','oversize'))`, k, now(), id, r["updated"], r["status"], id)
	if e != nil {
		return e
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return conflict("La demande a changé ou un envoi est déjà engagé.")
	}
	if r["status"] == "done" {
		return a.enqueueAutomatic(ctx, id)
	}
	return nil
}
