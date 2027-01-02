package core

import (
	"context"
	"crypto/hmac"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

func (a *App) configureImport(ctx context.Context, id string, b M) (any, error) {
	test := yes(b["test"])
	var c M
	var err error
	if !yes(b["keepDestination"]) || test {
		c, err = a.importConfig(id, b, test)
		if err != nil {
			return nil, err
		}
	}
	if test {
		if c["mode"] == "upload" {
			return a.testDestination(ctx, id, c)
		}
		f, e := os.CreateTemp(folder(id), ".lectivane-test-")
		if e != nil {
			return nil, bad("Dossier inaccessible en écriture.")
		}
		if err := errors.Join(f.Close(), os.Remove(f.Name())); err != nil {
			return nil, err
		}
		return M{"message": "Dossier accessible en écriture."}, nil
	}
	// Only write the sections edited in this dialog. In particular, changing
	// global rules must never re-enable or overwrite a server's credentials.
	var settings M
	if _, changed := b["classification"]; changed {
		settings, err = importClassification(b)
		if err != nil {
			return nil, err
		}
	}
	inventory, editInventory := b["inventory"]
	if c == nil && settings == nil && !editInventory {
		return nil, invalid
	}
	return nil, a.write(ctx, func(tx *sql.Tx) error {
		if c != nil {
			if _, e := tx.ExecContext(ctx, upsertService, "send"+id, encoded(c)); e != nil {
				return e
			}
		}
		if settings != nil {
			if _, e := tx.ExecContext(ctx, upsertService, "classification", encoded(settings)); e != nil {
				return e
			}
		}
		if editInventory {
			return updateInventoryRules(ctx, tx, id, obj(inventory))
		}
		return nil
	})
}

// Inventory hints affect the next catalogue read, never the existing files
// or the server address, access permissions and synchronization schedule.
func updateInventoryRules(ctx context.Context, tx *sql.Tx, id string, input M) error {
	detect, ok := input["detectShelves"].(bool)
	if !ok || !among(id, "grimmory", "bookorbit", "komga", "kavita", "jellyfin") {
		return invalid
	}
	var raw string
	if err := tx.QueryRowContext(ctx, "SELECT config FROM services WHERE id=?", id).Scan(&raw); err != nil {
		return err
	}
	old := decode(raw)
	if !enabled(old, id) || str(old, "url") == "" || !unchanged(old, input, "url", "username", "libraryId") {
		return conflict("La bibliothèque a changé. Rouvrez les réglages de classement.")
	}
	c := combine(old, M{"detectShelves": detect})
	if err := configureShelves(id, c, old, input); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE services SET config=? WHERE id=?", encoded(c), id)
	return err
}

func importClassification(b M) (M, error) {
	cfg := obj(b["classification"])
	if _, ok := cfg["enabled"].(bool); !ok || str(cfg, "cbz") == "" || str(cfg, "cbr") == "" {
		return nil, invalid
	}
	return checkedClassification(cfg)
}

// A dry run only needs the routing plan. Credentials and remote access
// are reserved for connection checks and the actual import.
func importPlan(id string, b M, test bool) (M, error) {
	c := M{"enabled": yes(b["enabled"]), "formats": mediaFormats(b["formats"]), "mode": first(str(b, "mode"), "upload"), "template": first(limit(b["template"], 120), "{auteur} - {titre}"), "username": limit(b["username"], 200), "libraryId": limit(b["libraryId"], 12), "pathId": limit(b["pathId"], 12), "pathLabel": limit(b["pathLabel"], 500)}
	if !test {
		if err := importSettings(id, b, c); err != nil {
			return nil, err
		}
	}
	if connector(id) == "audiobookshelf" && slices.ContainsFunc(stringsOf(c["formats"]), func(f string) bool { return f != "audio" }) {
		return nil, invalid
	}
	if among(connector(id), "jellyfin", "audiobookshelf") && c["mode"] != "folder" {
		return nil, bad("Cette destination utilise un dossier surveillé.")
	}
	if !among(str(c, "mode"), "folder", "upload") || among(connector(id), "kavita", "komga") && (c["mode"] != "folder" || slices.Contains(stringsOf(c["formats"]), "audio")) {
		return nil, bad("Cette destination accepte les livres dans un dossier surveillé.")
	}
	if yes(c["enabled"]) && !test {
		if len(stringsOf(c["formats"])) == 0 {
			return nil, bad("Sélectionnez un format.")
		}
		needsDefault := slices.ContainsFunc(stringsOf(c["formats"]), func(f string) bool { return f == "book" || str(obj(obj(c["routes"])[f]), "mode") == "same" })
		if needsDefault && c["mode"] == "upload" && connector(id) != "calibre" && (!numeric.MatchString(str(c, "libraryId")) || (connector(id) == "grimmory" || str(c, "pathId") != "") && !numeric.MatchString(str(c, "pathId"))) {
			return nil, bad("Chargez les bibliothèques et choisissez la destination des livres numériques.")
		}
	}
	if (yes(c["enabled"]) || test) && c["mode"] == "folder" && folder(id) == "" {
		return nil, bad("Configurez le dossier partagé sur le serveur.")
	}
	return c, nil
}

func (a *App) importConfig(id string, b M, test bool) (M, error) {
	c, err := importPlan(id, b, test)
	if err != nil {
		return nil, err
	}
	if !strings.Contains(str(c, "template"), "{titre}") || strings.ContainsAny(str(c, "template"), "/\\") {
		return nil, bad("Le modèle doit contenir {titre}, sans chemin.")
	}
	if str(b, "url") != "" {
		uri, e := baseURL(str(b, "url"), true)
		if e != nil {
			return nil, e
		}
		c["url"] = uri
	}
	c["password"] = secret(c, b, a.config("send"+id), "password", "url", "username")
	if (yes(c["enabled"]) || test) && c["mode"] == "upload" {
		if str(c, "url") == "" || str(c, "password") == "" || connector(id) != "bookorbit" && str(c, "username") == "" {
			return nil, bad("Renseignez le serveur et les identifiants de ce compte d’import.")
		}
		if connector(id) == "bookorbit" && !regexp.MustCompile(`^bok_[\w-]+$`).MatchString(str(c, "password")) {
			return nil, bad("Clé BookOrbit bok_ requise.")
		}
	}
	return c, nil
}

var errDestinationDisabled = bad("Activez cette destination et le format du livre.")

func (a *App) route(ctx context.Context, r M, target string, auto bool) (M, string, error) {
	return a.routeWithConfig(ctx, r, target, auto, a.config("send"+target))
}

func (a *App) routeWithConfig(ctx context.Context, r M, target string, auto bool, c M) (M, string, error) {
	uid := number(r["user_id"])
	if !requestDeliveryAllowed(r, obj(a.policy(uid)["rules"])) {
		return nil, "", forbidden
	}
	var active bool
	if err := a.db.QueryRowContext(ctx, "SELECT enabled FROM users WHERE id=?", uid).Scan(&active); err != nil || !active {
		return nil, "", forbidden
	}
	if target == "email" {
		c = combine(a.config("smtp"), a.recipient(uid))
	}
	category := requestKind(r)
	if target == "email" {
		category = str(r, "format")
	}
	if !acceptsDelivery(c, category) {
		return nil, "", errDestinationDisabled
	}
	prefix := "manual:"
	if auto {
		prefix = "auto:"
	}
	if target == "email" {
		automatic := yes(c["automatic"])
		useDevice := auto && strings.HasPrefix(str(r, "address_digest"), "device:") || !auto && yes(r["sendToDevice"])
		if useDevice {
			if category != "book" || !email(str(c, "device")) {
				return nil, "", bad("Vérifiez l’adresse de la liseuse et le format du livre.")
			}
			c["address"] = c["device"]
			c["deviceDelivery"] = true
			prefix += "device:"
		}
		if r["mail_wanted"] != nil {
			expected := digest(str(c, "address"))
			if useDevice {
				expected = "device:" + expected
			}
			automatic = number(r["mail_wanted"]) == 1 && str(r, "address_digest") == expected
		}
		if !email(str(c, "address")) || auto && !automatic {
			return nil, "", bad("Vérifiez l’adresse de livraison et les autorisations.")
		}
		binding := []any{c["host"], c["port"], c["security"], c["username"], c["from"], c["address"], uid}
		if !useDevice && str(c, "linkBase") != "" {
			binding = append(binding, c["linkBase"])
		}
		return c, prefix + digest(encoded(binding)), nil
	}
	route := first(str(obj(a.policy(uid)["rules"]), "delivery"), "all")
	if auto && !among(route, "all", target) {
		return nil, "", forbidden
	}
	if namedServer(target) {
		if err := a.checkReception(ctx, target, uid, category, c); err != nil {
			return nil, "", err
		}
	}
	if auto && a.ownerID.Load() != 0 {
		manager, e := a.destinationManager(ctx, target)
		if e != nil {
			return nil, "", e
		}
		mode, _, e := a.receptionChoice(ctx, target, manager)
		if e != nil {
			return nil, "", e
		}
		if mode == "off" {
			return nil, "", forbidden
		}
		if mode != "inherit" {
			if !a.on(target) {
				return nil, "", forbidden
			}
			c = combine(c, M{"receptionMode": mode})
		}
	}
	c, err := importRoute(c, target, category)
	if err != nil {
		return nil, "", err
	}
	if namedServer(target) {
		prefix += "v" + str(c, "version") + ":"
	}
	return c, prefix + digest(encoded([]any{c["mode"], importDir(target, c), c["url"], c["username"], c["libraryId"], c["pathId"]})), nil
}

const queueDelivery = `INSERT INTO imports(request_id,target,destination,status,updated,file_override) VALUES(?,?,?,'queued',?,?)
 ON CONFLICT(request_id,target) DO UPDATE SET destination=excluded.destination,status='queued',updated=excluded.updated,error=NULL,receipt=NULL,file_override=excluded.file_override
 WHERE imports.status='failed' OR (imports.status='oversize' AND excluded.destination LIKE 'manual:%')
 OR (imports.status IN ('mailed','linked') AND ?)`

// Publish all automatic destinations together. A scheduler tick between two
// separate inserts used to retrieve the same torrent twice.
func (a *App) enqueueAutomatic(ctx context.Context, id int64) error {
	r, err := a.requestRow(ctx, id)
	if err != nil {
		return err
	}
	if r["status"] != "done" || str(r, "filename") == "" && r["client"] == nil {
		return nil
	}
	type delivery struct{ target, key, status string }
	var jobs []delivery
	keys, e := a.targetKeys(ctx)
	if e != nil {
		return e
	}
	deposit := r["source"] == "deposit"
	if !deposit {
		keys = append(keys, "email")
	}
	for _, target := range keys {
		if c, key, err := a.route(ctx, r, target, true); err == nil {
			status := "queued"
			if deposit && !namedServer(target) && c["receptionMode"] == nil {
				// Older destinations did not have an explicit reception choice.
				// Ask before copying a user-provided book to such a server.
				if !a.on(target) {
					continue
				}
				c = combine(c, M{"receptionMode": "ask"})
			}
			if namedServer(target) || c["receptionMode"] != nil {
				status, e = a.deliveryStatus(ctx, r, target, c)
				if e != nil {
					return e
				}
			}
			jobs = append(jobs, delivery{target, key, status})
		}
	}
	if len(jobs) == 0 && !deposit {
		return nil
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		if deposit {
			result, err := tx.Exec("DELETE FROM deposit_dispatch WHERE request_id=?", id)
			if err != nil {
				return err
			}
			if n, _ := result.RowsAffected(); n == 0 {
				return nil
			}
		}
		for _, j := range jobs {
			if deposit || namedServer(j.target) || j.status != "queued" {
				if _, err := tx.Exec("INSERT OR IGNORE INTO imports(request_id,target,destination,status,updated,file_override) VALUES(?,?,?,?,?,'')", id, j.target, j.key, j.status, now()); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.ExecContext(ctx, queueDelivery, id, j.target, j.key, now(), "", false); err != nil {
				return err
			}
		}
		return nil
	})
}

// Only admins can opt in, and only for an unsuccessful library import
// with an existing local file. No e-mail or accepted upload is retried.
func (a *App) deferImport(ctx context.Context, id int64, target string, cancel bool) error {
	if !libraryID(target) {
		return invalid
	}
	var res sql.Result
	var err error
	if cancel {
		res, err = a.writer.ExecContext(ctx, "UPDATE imports SET status='failed',updated=?,error='Nouvelle tentative annulée. La copie locale reste disponible.' WHERE request_id=? AND target=? AND status='deferred'", now(), id, target)
	} else {
		r, e := a.requestRow(ctx, id)
		if e != nil || r["status"] != "done" || str(r, "filename") == "" || !a.on(target) {
			return missing
		}
		_, key, e := a.route(ctx, r, target, false)
		if e != nil {
			return e
		}
		res, err = a.writer.ExecContext(ctx, `UPDATE imports SET status='deferred',error=NULL,updated=?,destination=?,file_override=''
			WHERE request_id=? AND target=? AND status='failed'
			AND EXISTS(SELECT 1 FROM services WHERE id=imports.target AND sync_failed IS NOT NULL)
			AND EXISTS(SELECT 1 FROM requests r JOIN checksums h ON h.request_id=r.id WHERE r.id=imports.request_id AND r.status='done' AND r.filename=? AND r.updated=?)`, now(), key, id, target, r["filename"], r["updated"])
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return conflict("L’état de l’import ou de la synchronisation a changé. Actualisez la page.")
	}
	return nil
}

func (a *App) enqueue(ctx context.Context, id int64, target string, u user, b M) error {
	auto := u.ID == 0
	r, e := a.requestRow(ctx, id)
	if e != nil || r["status"] != "done" || str(r, "filename") == "" && r["client"] == nil || !auto && u.Admin != 1 && u.ID != number(r["user_id"]) {
		return missing
	}
	recipient := str(b, "recipientType")
	kind, _, _ := strings.Cut(recipient, ":")
	if !auto && target == "email" {
		// Recent clients select a registered destination without round-tripping
		// a private address. Older clients still send the address itself.
		switch kind {
		case "device":
			r["sendToDevice"] = true
		case "personal":
			r["sendToDevice"] = false
		case "":
			if address := str(b, "address"); address != "" {
				r["sendToDevice"] = address == str(a.recipient(number(r["user_id"])), "device")
			}
		default:
			return invalid
		}
	}
	c, key, e := a.route(ctx, r, target, auto)
	if e != nil {
		return e
	}
	if !auto && target == "email" {
		address := str(c, "address")
		if recipient != "" {
			if !hmac.Equal([]byte(recipient), []byte(recipientRef(id, kind, address))) {
				return conflict("L’adresse a changé. Vérifiez le destinataire.")
			}
		} else if str(b, "address") != address {
			return conflict("L’adresse a changé. Vérifiez le destinataire.")
		}
	}
	file := ""
	if u.Admin == 1 && r["client"] != nil {
		file = limit(b["file"], 1024)
	}
	res, e := a.writer.ExecContext(ctx, queueDelivery, id, target, key, now(), file, target == "email" && yes(b["resend"]) && !auto)
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return conflict("Cet envoi est déjà prévu ou confirmé.")
	}
	return nil
}

// A batch contains only one request and one file selection. Reuse the temporary
// copy across its destinations, checking each target's permissions separately.
type deliveryBatch struct {
	dir  string
	file *os.File
}

func (a *App) deliverBatch(ctx context.Context, items []M) {
	var batch deliveryBatch
	defer func() {
		if batch.file != nil {
			_ = batch.file.Close()
		}
		if batch.dir != "" {
			_ = os.RemoveAll(batch.dir)
		}
	}()
	for _, j := range items {
		if ctx.Err() != nil {
			return
		}
		a.deliver(ctx, j, &batch)
	}
}

func (a *App) deliver(ctx context.Context, j M, batch *deliveryBatch) {
	id, target := number(j["request_id"]), str(j, "target")
	res, err := a.writer.ExecContext(ctx, "UPDATE imports SET status='running',updated=? WHERE request_id=? AND target=? AND status='queued'", now(), id, target)
	if err != nil {
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return
	}
	a.notify("activity")
	job, stop := context.WithTimeout(ctx, 35*time.Minute)
	defer stop()
	result, e := a.sendFile(job, j, id, target, batch)
	if ctx.Err() != nil {
		return
	}
	status := result.status
	event := "imported"
	if target == "email" {
		event = "mailed"
	}
	var msg any
	if e != nil {
		status = "failed"
		event = "import_failed"
		if target == "email" {
			event = "mail_failed"
		}
		msg = safeError(e)
		if errors.Is(e, os.ErrExist) {
			msg = "Le fichier existe déjà. Aucun écrasement effectué."
		} else if errors.Is(e, os.ErrPermission) || errors.Is(e, os.ErrNotExist) {
			msg = "Fichier ou volume inaccessible. Vérifiez les montages et permissions."
		}
	}
	_ = a.exec(ctx, "UPDATE imports SET status=?,error=?,updated=?,receipt=NULLIF(?, '') WHERE request_id=? AND target=?", status, msg, now(), result.receipt, id, target)
	if status != "oversize" {
		a.event(ctx, id, event)
	}
	a.notify("refresh")
	if e == nil && connector(target) == "grimmory" && status == "accepted" {
		a.job("index:"+target+":"+text(id), func(ctx context.Context) {
			_ = a.indexGrimmoryAt(ctx, id, target, true)
			a.checkDeliveries(target)
		})
	} else if e == nil && target != "email" && status != "present" {
		a.checkDeliveries(target)
	}
}

type deliveryResult struct {
	status  string
	receipt string
}

func (a *App) sendFile(ctx context.Context, j M, id int64, target string, batch *deliveryBatch) (deliveryResult, error) {
	r, e := a.requestRow(ctx, id)
	if e != nil {
		return deliveryResult{}, e
	}
	auto := strings.HasPrefix(str(j, "destination"), "auto:")
	r["sendToDevice"] = strings.HasPrefix(str(j, "destination"), "manual:device:")
	check := func() (M, error) {
		c, key, e := a.route(ctx, r, target, auto)
		if e != nil || key != j["destination"] {
			return nil, conflict("La destination ou les droits ont changé. Vérifiez les réglages avant de relancer.")
		}
		return c, nil
	}
	initial, err := check()
	if err != nil {
		return deliveryResult{}, err
	}
	if namedServer(target) || initial["receptionMode"] != nil || r["source"] == "deposit" && target != "email" {
		if err := a.requireInventory(ctx, target); err != nil {
			return deliveryResult{}, err
		}
	}
	if target != "email" {
		seen, e := a.targetHasCopy(ctx, r, target)
		if e != nil {
			return deliveryResult{}, e
		}
		if seen {
			return deliveryResult{status: "present"}, nil
		}
	}
	if batch.file == nil {
		batch.dir, e = os.MkdirTemp(a.cfg.Downloads, ".prepare-")
		if e != nil {
			return deliveryResult{}, e
		}
		batch.file, e = a.prepared(ctx, r, j, batch.dir)
		if e != nil {
			_ = os.RemoveAll(batch.dir)
			batch.dir = ""
			return deliveryResult{}, e
		}
	}
	file := batch.file
	if _, e = file.Seek(0, io.SeekStart); e != nil {
		return deliveryResult{}, e
	}
	c, e := check()
	if e != nil {
		return deliveryResult{}, e
	}
	// Preparing a torrent or a remote file may have taken several minutes.
	// An inventory completed in the meantime takes precedence over sending it.
	if target != "email" {
		if seen, err := a.targetHasCopy(ctx, r, target); err != nil {
			return deliveryResult{}, err
		} else if seen {
			return deliveryResult{status: "present"}, nil
		}
	}
	b := decode(r["data"])
	ext := extension(file.Name())
	if actual, _ := transferKind(r, decode(r["options"]), obj(a.policy(number(r["user_id"]))["rules"]), file.Name()); actual != requestKind(r) {
		return deliveryResult{}, conflict("Le fichier reçu ne correspond pas au classement. Un administrateur doit vérifier son type avant l’envoi.")
	}
	media := "Livre"
	switch r["category"] {
	case "manga":
		media = "Manga"
	case "bd":
		media = "BD"
	}
	if r["format"] == "audio" {
		media = "Audio"
	}
	pattern := strings.NewReplacer("{titre}", str(b, "title"), "{auteur}", str(b, "author"), "{annee}", str(b, "year"), "{format}", media, "{lecteur}", str(r, "name"))
	name := fileStem(pattern.Replace(first(str(c, "template"), "{auteur} - {titre}"))) + " [LV-" + text(id) + "]." + ext
	if target == "email" {
		p, err := a.preferences(ctx, user{ID: number(r["user_id"])})
		if err != nil {
			return deliveryResult{}, err
		}
		info, err := file.Stat()
		if err != nil {
			return deliveryResult{}, err
		}
		book := mailBook{Reader: first(p.Display, str(r, "name")), Title: str(b, "title"), Author: str(b, "author"), Ext: ext, Audio: r["format"] == "audio", Size: info.Size()}
		if info.Size() > number(c["maxMB"])<<20 {
			if str(r, "filename") == "" || !allowMailLink(c) {
				return deliveryResult{status: "oversize"}, nil
			}
			var sum string
			if err := a.db.QueryRowContext(ctx, "SELECT digest FROM checksums WHERE request_id=?", id).Scan(&sum); err != nil {
				return deliveryResult{}, err
			}
			return deliveryResult{status: "linked"}, a.sendMailLink(ctx, c, number(r["user_id"]), book, id, M{"checksum": sum, "format": r["format"]})
		}
		content, err := renderMail(a.config("mailTemplate"), book)
		if err != nil {
			return deliveryResult{}, err
		}
		return deliveryResult{status: "mailed"}, smtpDelivery(ctx, c, str(c, "address"), file, name, content)
	}
	return a.publishLibraryFile(ctx, target, c, file, name, ext)
}

func (a *App) publishLibraryFile(ctx context.Context, target string, c M, file *os.File, name, ext string) (deliveryResult, error) {
	if c["mode"] == "folder" {
		if among(connector(target), "kavita", "komga") && !among(ext, "epub", "pdf", "cbz", "cbr") {
			return deliveryResult{}, bad("Cette bibliothèque attend un EPUB, PDF, CBZ ou CBR.")
		}
		dir := importDir(target, c)
		if str(c, "subfolder") != "" {
			if err := ensureImportDir(dir); err != nil {
				return deliveryResult{}, err
			}
		}
		if err := publish(file, dir, name, among(connector(target), "komga", "kavita", "jellyfin", "audiobookshelf")); err != nil {
			return deliveryResult{}, err
		}
		result := deliveryResult{status: "delivered"}
		if connector(target) == "komga" {
			if info, err := file.Stat(); err == nil {
				base := first(str(c, "url"), str(a.config(target), "url"))
				result.receipt = importReceipt(base, ext, strings.TrimSuffix(name, "."+ext), info.Size())
			}
		}
		return result, nil
	}
	reference, err := a.upload(ctx, connector(target), c, file, name)
	if err != nil {
		return deliveryResult{}, err
	}
	return deliveryResult{status: "accepted", receipt: importReceipt(str(c, "url"), ext, reference, 0)}, nil
}
func publish(file *os.File, dir, name string, subdir bool) error {
	if dir == "" || !filepath.IsLocal(name) || filepath.Base(name) != name {
		return invalid
	}
	if subdir {
		dir = filepath.Join(dir, strings.TrimSuffix(name, filepath.Ext(name)))
		if err := os.Mkdir(dir, 0750); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return bad("Dossier d’import invalide.")
	}
	dest := filepath.Join(dir, name)
	tmp, err := os.CreateTemp(dir, ".lectivane-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	n, e := io.Copy(tmp, io.LimitReader(file, maxBytes()+1))
	if e != nil || n <= 0 || n > maxBytes() {
		return bad("Copie incomplète ou fichier trop volumineux.")
	}
	if err = tmp.Chmod(0640); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Link(tmp.Name(), dest); err == nil || errors.Is(err, os.ErrExist) {
		return err
	}
	// A shared filesystem may not implement hard links. Reserve the name exclusively.
	in, e := os.Open(tmp.Name())
	if e != nil {
		return e
	}
	defer in.Close()
	out, e := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0640)
	if e != nil {
		return e
	}
	_, e = io.Copy(out, in)
	closed := out.Close()
	if e != nil || closed != nil {
		_ = os.Remove(dest)
		return errors.Join(e, closed)
	}
	return nil
}
