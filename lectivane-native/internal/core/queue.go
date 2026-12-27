package core

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"
)

var errBusyGroup = errors.New("transfer slot already in use")

const requestSQL = `SELECT r.*,b.data,b.work,b.isbn,u.name,l.language,a.phase,a.label AS selection_label,o.client_path,o.request_id AS client,m.wanted AS mail_wanted,m.address_digest
 FROM requests r JOIN books b ON r.book_id=b.id JOIN users u ON u.id=r.user_id
 LEFT JOIN request_mail m ON m.request_id=r.id
 LEFT JOIN request_languages l ON l.request_id=r.id LEFT JOIN autoselect a ON a.request_id=r.id LEFT JOIN outputs o ON o.request_id=r.id `

func (a *App) requestRow(ctx context.Context, id int64) (M, error) {
	return a.one(ctx, requestSQL+" WHERE r.id=?", id)
}
func localTransfer(src string) bool { return among(src, "web", "webshare", "irc") }
func (a *App) canChooseWaiting(u user, r M) bool {
	return number(r["user_id"]) == u.ID && r["status"] == "waiting" && r["phase"] == "review" && r["selection_label"] != packReview && !a.access(context.Background(), u.ID).requestOnly && canLaunch(u, obj(a.policy(u.ID)["rules"]), requestKind(r))
}

// Readers can only supply an expiring server ticket issued for their own
// stalled request. Arbitrary URLs and admin decisions stay on the admin route.
func (a *App) chooseWaiting(ctx context.Context, u user, id int64, b M) (any, error) {
	r, e := a.requestRow(ctx, id)
	if e != nil || !a.canChooseWaiting(u, r) {
		return nil, forbidden
	}
	t, e := a.consume(str(b, "ticket"), u.ID, id)
	if e != nil {
		return nil, e
	}
	if t.book != r["book_id"] || t.format != r["format"] || (t.distant || t.confirm) && !yes(b["acknowledge"]) {
		return nil, forbidden
	}
	lang := first(str(r, "language"), "any")
	match, reason := manualCandidate(searchReference(decode(r["data"]), r), t.data, t.format, t.query, lang, t.distant)
	if reason != "" || lang != "any" && match.row["language"] != lang {
		return nil, forbidden
	}
	direct := t.direct && (!yes(match.row["review"]) || t.confirm)
	route := a.access(ctx, u.ID)
	if !route.matches(r) {
		return nil, staleRoute
	}
	opts, e := route.sourceOptions(t.data, !direct)
	if e != nil {
		return nil, e
	}
	if t.distant {
		opts["distant"] = true
	}
	if t.confirm {
		opts["readerConfirmed"] = true
	}
	if direct {
		opts["readerAuto"] = true
	}
	status := "pending"
	cfg := route.config("prowlarr")
	e = a.write(ctx, func(tx *sql.Tx) error {
		var raw string
		if err := tx.QueryRow("SELECT rules FROM policies WHERE user_id=?", u.ID).Scan(&raw); err != nil {
			return forbidden
		}
		rules := decode(raw)
		if !canLaunch(u, rules, requestKind(r)) || t.distant && !showDistant(u, rules, cfg) || t.confirm && rules["distantResults"] != "confirm" {
			return forbidden
		}
		if err := allowTransfer(tx, r, opts, direct); err != nil {
			return err
		}
		var payload any
		if direct {
			status = "queued"
			payload = encoded(opts)
		} else {
			if _, err := tx.Exec("INSERT OR REPLACE INTO proposals VALUES(?,?,?,?)", id, opts["chosenLabel"], encoded(opts), now()+day); err != nil {
				return err
			}
		}
		res, err := tx.Exec(`UPDATE requests SET status=?,source=?,options=?,updated=?,error=NULL WHERE id=? AND user_id=? AND status='waiting' AND updated=? AND EXISTS(SELECT 1 FROM autoselect WHERE request_id=requests.id AND phase='review')`, status, opts["source"], payload, now(), id, u.ID, r["updated"])
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return conflict("La demande a changé. Actualisez la page.")
		}
		_, err = tx.Exec("DELETE FROM autoselect WHERE request_id=?", id)
		return err
	})
	if e == nil {
		a.event(ctx, id, status)
	}
	return M{"direct": direct}, e
}
func allowTransfer(tx *sql.Tx, r, o M, auto bool) error {
	route := loadAccess(context.Background(), tx, number(r["user_id"]))
	if !route.matches(r) || o != nil && str(o, "binding") != route.key() {
		return staleRoute
	}
	if err := limits(tx, route, r, number(o["size"]), false); err != nil {
		return err
	}
	var active, owned bool
	var raw string
	if err := tx.QueryRow("SELECT u.enabled,coalesce(p.rules,'{}') FROM users u LEFT JOIN policies p ON p.user_id=u.id WHERE u.id=?", r["user_id"]).Scan(&active, &raw); err != nil {
		return err
	}
	rules := decode(raw)
	f := str(r, "format")
	source := str(o, "source")
	if yes(o["readerConfirmed"]) && yes(o["readerAuto"]) && rules["distantResults"] != "confirm" {
		return forbidden
	}
	if !active || rules[source] == "deny" || permission(rules, requestKind(r)) == "deny" {
		return forbidden
	}
	if err := authorizeKind(tx, r, o, rules, auto || yes(o["readerAuto"])); err != nil {
		return err
	}
	if err := tx.QueryRow(ownedSQL, r["book_id"], f, "personal:"+str(r, "user_id")).Scan(&owned); err != nil {
		return err
	}
	heldVolume, _, err := volumeState(tx, str(r, "book_id"), f, "personal:"+str(r, "user_id"))
	if err != nil {
		return err
	}
	if owned || heldVolume {
		return conflict("Ce format est déjà dans la bibliothèque.")
	}
	return nil
}
func (a *App) changeRequest(ctx context.Context, u user, id int64, action string, b M) error {
	return a.processChange(ctx, u, id, action, b, false)
}
func (a *App) processChange(ctx context.Context, u user, id int64, action string, b M, scopedReview bool) error {
	if action == "delete" {
		return a.removeRequest(ctx, u, id, b)
	}
	r, e := a.requestRow(ctx, id)
	if e != nil {
		return e
	}
	state := str(r, "status")
	owner := number(r["user_id"]) == u.ID
	readerCancellation := owner && action == "cancel" && (state == "pending" || state == "waiting" && r["phase"] != nil)
	if !canHandle(u, r) && !scopedReview && !readerCancellation || scopedReview && number(r["responsible"]) != u.ID {
		return forbidden
	}
	route := a.access(ctx, number(r["user_id"]))
	if !among(action, "reject", "cancel") && !route.matches(r) {
		return staleRoute
	}
	if number(r["responsible"]) != 0 && among(action, "complete", "classify") {
		return forbidden
	}
	changed := conflict("La demande a changé. Actualisez la page.")
	status, reason := "", ""
	var opts M
	switch action {
	case "classify":
		return a.resolveCategory(ctx, r, b)
	case "recover":
		if state != "failed" || r["source"] != "torrent" || number(b["updated"]) != number(r["updated"]) {
			return changed
		}
		return a.resumeTorrent(ctx, r)
	case "reselect":
		if route.requestOnly && route.manager == 0 || state != "waiting" || r["phase"] != "review" || permission(obj(a.policy(number(r["user_id"]))["rules"]), requestKind(r)) != "auto" {
			return changed
		}
		return a.exec(ctx, "UPDATE autoselect SET phase='searching',label=NULL WHERE request_id=? AND phase='review'", id)
	case "reject":
		if state != "pending" {
			return changed
		}
		status = "rejected"
		reason = limit(b["reason"], 500)
	case "cancel":
		if !among(state, "pending", "waiting", "queued", "failed") && (state != "running" || !localTransfer(str(r, "source"))) {
			return conflict("Arrêtez ce transfert depuis son client.")
		}
		status = "cancelled"
	case "complete":
		if !among(state, "pending", "waiting", "failed") {
			return changed
		}
		return a.finish(ctx, r, transfer{})
	case "retry", "start", "approve":
		if action == "retry" && state != "failed" || action == "start" && !among(state, "waiting", "failed") || action == "approve" && state != "pending" {
			return changed
		}
		data := b
		if route.manager != 0 && action != "retry" && str(b, "ticket") == "" && !yes(b["proposal"]) && (action != "approve" || str(b, "source") != "") {
			return forbidden
		}
		if key := str(b, "ticket"); key != "" {
			t, e := a.consume(key, u.ID, id)
			if e != nil {
				return e
			}
			lang := first(str(r, "language"), "any")
			if t.distant && (!canHandle(u, r) || !yes(b["acknowledge"])) {
				return forbidden
			}
			match, reason := manualCandidate(searchReference(decode(r["data"]), r), t.data, t.format, t.query, lang, t.distant)
			if reason != "" || t.format != r["format"] || t.book != r["book_id"] || lang != "any" && match.row["language"] != lang {
				return conflict("Le fichier ne correspond plus à la demande. Relancez la recherche.")
			}
			data = t.data
		} else if action == "retry" {
			if r["source"] == "torrent" {
				if _, err := a.findTorrent(ctx, r); err == nil {
					return conflict("Ce torrent existe déjà dans le client. Choisissez « Reprendre le suivi ».")
				} else if err != errNoTorrent {
					return err
				}
			}
			data = decode(r["options"])
		} else if yes(b["proposal"]) {
			entry, err := a.one(ctx, "SELECT data FROM proposals WHERE request_id=? AND expires>?", id, now())
			if err != nil {
				return bad("Cette proposition a expiré. Relancez la recherche.")
			}
			data = decode(entry["data"])
			if yes(data["distant"]) && !yes(b["acknowledge"]) {
				return bad("Vérifiez la correspondance du fichier avant de l’approuver.")
			}
		}
		if action == "approve" && str(data, "source") == "" {
			status = "waiting"
		} else {
			if route.manager != 0 && data["binding"] == nil {
				return forbidden
			}
			opts, e = route.sourceOptions(data, false)
			if e != nil {
				return e
			}
			status = "queued"
		}
	default:
		return invalid
	}
	e = a.write(ctx, func(tx *sql.Tx) error {
		if opts != nil || status == "waiting" {
			if err := allowTransfer(tx, r, opts, false); err != nil {
				return err
			}
		}
		var res sql.Result
		var err error
		if opts != nil {
			res, err = tx.Exec("UPDATE requests SET status=?,source=?,options=?,updated=?,remote=NULL,progress=0,bytes=0,error=NULL WHERE id=? AND status=?", status, opts["source"], encoded(opts), now(), id, state)
		} else {
			res, err = tx.Exec("UPDATE requests SET status=?,reason=?,updated=?,error=NULL WHERE id=? AND status=?", status, reason, now(), id, state)
		}
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return changed
		}
		if status == "waiting" && route.manager > 0 {
			if _, err = tx.Exec("INSERT OR REPLACE INTO autoselect(request_id,phase) VALUES(?,'searching')", id); err != nil {
				return err
			}
		}
		if status != "waiting" {
			_, err = tx.Exec("DELETE FROM proposals WHERE request_id=?", id)
		}
		return err
	})
	if e == nil {
		if action == "cancel" {
			a.lock.Lock()
			if cancel := a.active["download:"+text(id)]; cancel != nil {
				cancel()
			}
			a.lock.Unlock()
		}
		a.event(ctx, id, status)
	}
	return e
}
func (a *App) tick(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	settings := a.cfg.Defaults.scheduler(a.config("scheduler"))
	if !yes(settings["paused"]) {
		list, _ := a.query(ctx, requestSQL+" WHERE r.status='waiting' AND a.phase='searching' ORDER BY r.id LIMIT 2")
		for _, row := range list {
			a.job("select:"+str(row, "id"), func(ctx context.Context) { a.autoSelect(ctx, row) })
		}
	}
	jobs, _ := a.query(ctx, requestSQL+` WHERE r.status IN ('queued','running')
 ORDER BY r.status DESC, row_number() OVER (PARTITION BY r.status,r.responsible ORDER BY r.id),
 coalesce((SELECT max(q.updated) FROM requests q WHERE q.responsible=r.responsible AND q.status IN ('done','running','failed')),0), r.id LIMIT 512`)
	free := number(settings["parallel"])
	busy := map[int64]bool{}
	for _, r := range jobs {
		group := number(r["responsible"])
		if r["status"] == "running" {
			free--
			busy[group] = true
			if str(r, "remote") == "" {
				continue
			}
		} else if yes(settings["paused"]) || free <= 0 || busy[group] && (group > 0 || a.ownerID > 0) {
			continue
		} else {
			busy[group] = true
			free--
		}
		a.job("download:"+str(r, "id"), func(ctx context.Context) { a.process(ctx, r) })
	}
	if items, _ := a.query(ctx, `WITH next AS (
 SELECT request_id,file_override FROM imports WHERE status='queued' ORDER BY updated LIMIT 1)
 SELECT i.* FROM imports i JOIN next n ON i.request_id=n.request_id AND i.file_override IS n.file_override
 WHERE i.status='queued' ORDER BY i.updated`); len(items) > 0 {
		a.job("delivery", func(ctx context.Context) { a.deliverBatch(ctx, items) })
	}
	if events, _ := a.query(ctx, "SELECT * FROM outbox WHERE after<=? ORDER BY id LIMIT 1", now()); len(events) > 0 {
		a.job("webhook", func(ctx context.Context) { a.push(ctx, events[0]) })
	}
}

type transfer struct {
	torrentHash, media                       string
	filename, checksum, clientPath, savePath string
	external, done, terminal                 bool
	progress, bytes                          int64
}

func (a *App) process(ctx context.Context, r M) {
	id := number(r["id"])
	source := str(r, "source")
	opts := decode(r["options"])
	route := a.access(ctx, number(r["user_id"]))
	client := route.clientFor(r)
	state := str(r, "status")
	var e error
	if !route.matches(r) {
		e = staleRoute
	} else if state == "queued" {
		if yes(opts["readerAuto"]) && a.tryPack(ctx, r) {
			return
		}
		if _, e = route.sourceOptions(opts, false); e == nil && yes(opts["automatic"]) && !route.on(str(opts, "provider")) {
			e = bad("Source de recherche désactivée.")
		}
		if e == nil {
			e = a.write(ctx, func(tx *sql.Tx) error {
				if err := allowTransfer(tx, r, opts, yes(opts["automatic"])); err != nil {
					return err
				}
				if a.ownerID > 0 {
					var busy bool
					if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM requests WHERE responsible=? AND status='running')", number(r["responsible"])).Scan(&busy); err != nil {
						return err
					}
					if busy {
						return errBusyGroup
					}
				}
				payload := r["options"]
				if source == "torrent" {
					// Bind the client and claim the request in the same transaction.
					bound, err := claimTorrent(tx, r)
					if err != nil {
						return err
					}
					if encoded(bound) != encoded(client) {
						return staleRoute
					}
					opts["torrentClient"] = torrentClient(client)
					if str(client, "url") != "" {
						opts["clientKey"] = clientIdentity(client)
					}
					payload = encoded(opts)
				}
				res, err := tx.Exec("UPDATE requests SET status='running',options=?,updated=? WHERE id=? AND status='queued' AND updated=?", payload, now(), id, r["updated"])
				if err != nil {
					return err
				}
				if n, _ := res.RowsAffected(); n != 1 {
					return conflict("Demande modifiée.")
				}
				return nil
			})
		}
		if e == nil {
			r["status"] = "running"
			state = "running"
			a.event(ctx, id, state)
			a.notify("activity")
			if localTransfer(source) {
				var file transfer
				file, e = a.receive(ctx, r, opts, client)
				if e == nil {
					e = a.finish(ctx, r, file)
				}
			} else {
				var remote string
				remote, e = a.dispatch(ctx, client, opts)
				if e == nil {
					e = a.exec(ctx, "UPDATE requests SET remote=?,updated=? WHERE id=? AND status='running'", remote, now(), id)
				}
			}
		}
	} else {
		if !route.on(source) || source == "torrent" && !yes(client["enabled"]) {
			return
		}
		var result transfer
		remote := str(r, "remote")
		if source == "torrent" && strings.HasPrefix(remote, qbWaiting) {
			var resolved string
			resolved, e = a.resolvePending(ctx, client, opts, remote)
			switch e {
			case nil:
				var changed sql.Result
				changed, e = a.writer.ExecContext(ctx, `UPDATE requests SET remote=? WHERE id=? AND status='running' AND remote=? AND NOT EXISTS(SELECT 1 FROM requests WHERE id<>? AND remote=? AND responsible=? AND resource_revision=?)`, resolved, id, remote, id, resolved, number(r["responsible"]), number(r["resource_revision"]))
				if e == nil {
					if n, _ := changed.RowsAffected(); n != 1 {
						e = conflict("Demande modifiée ou torrent déjà associé à une autre demande.")
						result.terminal = true
					} else {
						remote = resolved
						r["remote"] = remote
					}
				}
			case errNoTorrent:
				e = bad("Torrent introuvable dans qBittorrent. Vérifiez le nom du fichier et le client avant de réessayer.")
			}
		}
		if e == nil {
			result, e = a.inspect(ctx, client, opts, remote)
		}
		if e != nil && !result.terminal && now()-number(r["updated"]) < 60000 {
			_ = a.exec(ctx, "UPDATE requests SET error='En attente du client…' WHERE id=? AND status='running'", id)
			a.notify("activity")
			return
		}
		if e == nil {
			if result.done {
				if route.manager > 0 {
					e = a.keepManaged(ctx, r, result)
				} else {
					result.external = true
					e = a.finish(ctx, r, result)
				}
			} else {
				_ = a.exec(ctx, "UPDATE requests SET progress=?,bytes=?,error=NULL,updated=? WHERE id=? AND status='running'", min(99, max(0, result.progress)), max(0, result.bytes), now(), id)
				a.notify("activity")
			}
		}
	}
	if e != nil && e != errBusyGroup && ctx.Err() == nil {
		res, err := a.writer.ExecContext(ctx, "UPDATE requests SET status='failed',error=?,updated=? WHERE id=? AND status=?", safeError(e), now(), id, state)
		if err == nil {
			if n, _ := res.RowsAffected(); n > 0 {
				a.event(ctx, id, "failed")
				a.notify("refresh")
			}
		}
	}
}
func (a *App) finish(ctx context.Context, r M, result transfer) error {
	id := number(r["id"])
	kind, reason := a.finishedKind(ctx, r, result)
	err := a.write(ctx, func(tx *sql.Tx) error {
		if number(r["responsible"]) > 0 {
			if err := allowTransfer(tx, r, combine(decode(r["options"]), M{"size": result.bytes}), false); err != nil {
				return err
			}
			if kind != requestKind(r) || kind == "review" {
				return conflict("Vérifiez la fiche avant publication.")
			}
		}
		res, e := tx.Exec("UPDATE requests SET status='done',error=NULL,progress=100,filename=NULLIF(?,''),bytes=?,updated=?,category=?,classified_by=? WHERE id=? AND status=?", result.filename, result.bytes, now(), kind, reason, id, r["status"])
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return conflict("Demande déjà traitée.")
		}
		if result.checksum != "" {
			if _, e = tx.Exec("INSERT OR REPLACE INTO checksums VALUES(?,?)", id, result.checksum); e != nil {
				return e
			}
		}
		if result.external {
			if _, e = tx.Exec("INSERT OR REPLACE INTO outputs VALUES(?,?)", id, result.clientPath); e != nil {
				return e
			}
		}
		// Finishing an external transfer proves only that the client has it.
		// Local files and explicit manual marks are the only local holdings.
		if result.external && result.filename == "" {
			return nil
		}
		_, e = tx.Exec("INSERT OR IGNORE INTO library(origin,book_id,format) VALUES('local',?,?)", r["book_id"], r["format"])
		return e
	})
	if err == nil {
		a.event(ctx, id, "done")
		if result.external || result.filename != "" {
			err = a.enqueueAutomatic(ctx, id)
		}
		a.notify("refresh")
		a.wake()
	}
	return err
}
func (a *App) configureWebhook(ctx context.Context, b M) error {
	old := a.config("webhook")
	target := first(str(b, "url"), str(old, "url"))
	key := str(b, "token")
	if target != "" {
		if _, e := webURL(target); e != nil {
			return e
		}
	}
	if target == str(old, "url") && key == "" && !yes(b["clearToken"]) {
		key = str(old, "token")
	}
	events := stringsOf(b["events"])
	if yes(b["enabled"]) && (target == "" || len(events) == 0) {
		return invalid
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		if _, e := tx.Exec("DELETE FROM outbox"); e != nil {
			return e
		}
		_, e := tx.Exec("INSERT OR REPLACE INTO services(id,config) VALUES('webhook',?)", encoded(M{"enabled": yes(b["enabled"]), "url": target, "token": key, "events": events}))
		return e
	})
}
func (a *App) event(ctx context.Context, id int64, event string) {
	c := a.config("webhook")
	if !yes(c["enabled"]) || !slices.Contains(stringsOf(c["events"]), event) {
		return
	}
	r, e := a.requestRow(ctx, id)
	if e != nil {
		return
	}
	if number(r["responsible"]) != 0 {
		return
	}
	b := decode(r["data"])
	payload := M{"event": event, "id": id, "title": b["title"], "author": b["author"], "format": r["format"], "user": r["name"], "source": r["source"], "time": time.Now().UTC().Format(time.RFC3339)}
	_ = a.exec(ctx, "INSERT INTO outbox(payload) SELECT ? WHERE EXISTS (SELECT 1 FROM services WHERE id='webhook' AND config=?) AND EXISTS (SELECT 1 FROM requests WHERE id=?)", encoded(payload), encoded(c), id)
}
func (a *App) push(ctx context.Context, row M) {
	c := a.config("webhook")
	if !yes(c["enabled"]) {
		return
	}
	if _, err := a.one(ctx, "SELECT 1 FROM outbox WHERE id=? AND payload=?", row["id"], row["payload"]); err != nil {
		return
	}
	h := headers{"Content-Type": "application/json"}
	if token := str(c, "token"); token != "" {
		h["Authorization"] = "Bearer " + token
	}
	_, _, err := request(ctx, a.client, str(c, "url"), h, strings.NewReader(str(row, "payload")))
	if ctx.Err() != nil {
		return
	}
	if err == nil || number(row["attempts"]) >= 4 {
		_ = a.exec(ctx, "DELETE FROM outbox WHERE id=? AND payload=?", row["id"], row["payload"])
	} else {
		_ = a.exec(ctx, "UPDATE outbox SET attempts=attempts+1,after=? WHERE id=? AND payload=?", now()+(15000<<number(row["attempts"])), row["id"], row["payload"])
	}
	var problem any
	if err != nil {
		problem = safeError(err)
	}
	_ = a.exec(ctx, "UPDATE services SET synced=?,problem=? WHERE id='webhook' AND config=?", now(), problem, encoded(c))
	a.notify("refresh")
}
