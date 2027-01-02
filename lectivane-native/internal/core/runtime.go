package core

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type runtimeState struct {
	ctx            context.Context
	cancel         context.CancelFunc
	wg             sync.WaitGroup
	handler        http.Handler
	lock           sync.Mutex
	synchronizing  sync.Map
	subscribers    map[chan string]int64
	signal         chan struct{}
	syncChanged    chan struct{}
	active         map[string]context.CancelFunc
	tickets        map[string]ticket
	artResults     map[string]artResult
	directories    map[int64]directoryPreview
	editionLookups map[string]editionPreview
	artClient      *http.Client
	verseGate      sync.Mutex
	jacketLocks    keyedLocks
	qbAdds         keyedLocks
	jacketSlots    chan struct{}
	jelly          [64]jellyCache
	covers         *libraryCovers
	comicVine      *comicVineAPI
	plexFlows      map[string]plexFlow
	flows          map[string]flow
	client         *http.Client
	transmission   transmissionSession
	searchWindows  map[string][]int64
	searchSlots    chan struct{}
	seriesGate     chan struct{}
	fileSlots      chan struct{}
	nextSeriesCall time.Time
	mangaNext      map[string]time.Time
	batchProgress  M
}

func newRuntime() *runtimeState {
	return &runtimeState{
		directories:    make(map[int64]directoryPreview),
		editionLookups: make(map[string]editionPreview),
		jacketLocks:    newKeyedLocks(),
		qbAdds:         newKeyedLocks(),
		jacketSlots:    make(chan struct{}, 3),
		covers:         newLibraryCovers(), comicVine: newComicVineAPI(),
		artResults: make(map[string]artResult), artClient: publicArtClient(),
		seriesGate:  make(chan struct{}, 1),
		fileSlots:   make(chan struct{}, 4),
		subscribers: make(map[chan string]int64), active: make(map[string]context.CancelFunc),
		signal: make(chan struct{}, 1), syncChanged: make(chan struct{}, 1),
		tickets: make(map[string]ticket), flows: make(map[string]flow), searchSlots: make(chan struct{}, 12),
		client: &http.Client{Timeout: 24 * time.Second, CheckRedirect: noRedirect},
	}
}
func Start(parent context.Context, s *Store, cfg Config, ui fs.FS) (*App, error) {
	// Only the database pools need connection credentials.
	cfg.Defaults.databaseURL = ""
	if err := s.saveBooks(parent, defs.Catalogue); err != nil {
		return nil, err
	}
	if err := s.exec(parent, `UPDATE requests SET status='failed',error='Transfert interrompu. Vérifiez le client avant de réessayer.' WHERE status='running' AND remote IS NULL;
 UPDATE imports SET status='failed',error='Envoi interrompu. Vérifiez la destination avant de réessayer.' WHERE status='running'`); err != nil {
		return nil, err
	}
	a := &App{Store: s, cfg: cfg, runtimeState: newRuntime(), hashSlots: make(chan struct{}, 2), recoverySlots: make(chan struct{}, 4), limits: make(map[string]limitBucket)}
	if err := a.initCommunity(parent); err != nil {
		return nil, err
	}
	a.ctx, a.cancel = context.WithCancel(parent)
	a.handler = a.routes(ui)
	if !cfg.Offline {
		a.wg.Go(a.watchLibraries)
	}
	a.wg.Go(func() { a.run(cfg.Offline) })
	return a, nil
}
func (a *App) Close()                                           { a.cancel(); a.wg.Wait(); a.client.CloseIdleConnections() }
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.handler.ServeHTTP(w, r) }
func (a *App) notify(kind string)                               { a.sendEvent(kind, 0) }

// Notify all devices of this account without causing every other stream to
// recheck its session and reload its catalogue. Never broadcast a missing ID.
func (a *App) refreshAccount(uid int64) {
	if uid > 0 {
		a.sendEvent("refresh", uid)
	}
}

func (a *App) sendEvent(kind string, uid int64) {
	a.lock.Lock()
	defer a.lock.Unlock()
	for ch, account := range a.subscribers {
		if uid != 0 && uid != account {
			continue
		}
		select {
		case ch <- kind:
		default:
			if kind == "refresh" {
				select {
				case <-ch:
				default:
				}
				ch <- kind
			}
		}
	}
}
func (a *App) wake() {
	select {
	case a.signal <- struct{}{}:
	default:
	}
}
func (a *App) events(w http.ResponseWriter, r *http.Request, u user) {
	ch := make(chan string, 1)
	a.lock.Lock()
	a.subscribers[ch] = u.ID
	a.lock.Unlock()
	defer func() { a.lock.Lock(); delete(a.subscribers, ch); a.lock.Unlock() }()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	control := http.NewResponseController(w)
	if _, err := fmt.Fprint(w, "retry: 3000\n: connected\n\n"); err != nil {
		return
	}
	for control.Flush() == nil {
		var kind string
		select {
		case <-a.ctx.Done():
			return
		case <-r.Context().Done():
			return
		case <-ticker.C:
		case kind = <-ch:
		}
		current, err := a.identity(r)
		if err != nil || current.ID != u.ID {
			if _, err := fmt.Fprint(w, "event: logout\ndata: {}\n\n"); err == nil {
				_ = control.Flush()
			}
			return
		}
		if kind != "" {
			_, err = fmt.Fprintf(w, "event: %s\ndata: {}\n\n", kind)
		} else {
			_, err = fmt.Fprint(w, ": ping\n\n")
		}
		if err != nil {
			return
		}
	}
}
func (a *App) busy(k string) bool { a.lock.Lock(); defer a.lock.Unlock(); return a.active[k] != nil }
func (a *App) job(k string, fn func(context.Context)) bool {
	a.lock.Lock()
	defer a.lock.Unlock()
	if a.active[k] != nil || a.ctx.Err() != nil {
		return false
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.active[k] = cancel
	a.wg.Go(func() {
		defer func() {
			cancel()
			a.lock.Lock()
			delete(a.active, k)
			a.lock.Unlock()
			if k == "discovery" || k == "highlight-feed" {
				a.notify("refresh")
			}
			if k == "delivery" || strings.HasPrefix(k, "select:") {
				a.wake()
			}
		}()
		fn(ctx)
	})
	return true
}
func (a *App) run(offline bool) {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	var next int64
	var sweep int64
	for {
		if now() >= next {
			next = now() + 60000
			_ = a.exec(a.ctx, "DELETE FROM sessions WHERE expires<?", now())
			_ = a.purgeIssues(a.ctx, now())
			a.job("deposits", a.maintainDeposits)
			_ = a.exec(a.ctx, "DELETE FROM password_resets WHERE expires<=?", now())
			_ = a.exec(a.ctx, "DELETE FROM mfa_setup WHERE expires<=?", now())
			_ = a.exec(a.ctx, "DELETE FROM mfa_webauthn WHERE expires<=?", now())
			_ = a.exec(a.ctx, "DELETE FROM mail_links WHERE expires<=?", now())
			_ = a.exec(a.ctx, "DELETE FROM proposals WHERE expires<?", now())
			_ = a.exec(a.ctx, "DELETE FROM book_summaries WHERE expires<?", now())
			_ = a.exec(a.ctx, "DELETE FROM removed_request_times WHERE created<=?", now()-day)
			a.lock.Lock()
			for uid, v := range a.directories {
				if v.until <= now() {
					delete(a.directories, uid)
				}
			}
			for k, art := range a.artResults {
				if art.until <= now() {
					delete(a.artResults, k)
				}
			}
			for k, t := range a.tickets {
				if t.until < now() {
					delete(a.tickets, k)
				}
			}
			for k, f := range a.plexFlows {
				if f.expires <= now() {
					delete(a.plexFlows, k)
				}
			}
			for k, t := range a.flows {
				if t.until < now() {
					delete(a.flows, k)
				}
			}
			a.lock.Unlock()
			if !offline {
				a.refresh(false)
				a.job("availability", a.sendAvailability)
				if now() >= sweep {
					sweep = now() + 3600000
					_ = a.exec(a.ctx, "DELETE FROM availability_watches WHERE sent IS NOT NULL AND sent<?", now()-30*day)
					a.thumbs.sweep(a.ctx)
					_ = a.exec(a.ctx, "DELETE FROM plex_requests WHERE expires<=?", now())
					_ = a.exec(a.ctx, "DELETE FROM plex_invitations WHERE expires<=?", now())
					_ = a.exec(a.ctx, `DELETE FROM books WHERE updated<? AND id LIKE '%:%' AND id NOT IN (SELECT book_id FROM favorites UNION SELECT book_id FROM reader_shelf UNION SELECT book_id FROM availability_watches UNION SELECT book_id FROM library UNION SELECT book_id FROM requests UNION SELECT book_id FROM book_issues UNION SELECT book_id FROM series_links UNION SELECT book_id FROM highlight_art UNION SELECT book_id FROM highlight_captions UNION SELECT value FROM highlight_feed,json_each(highlight_feed.frozen_ids) UNION SELECT value FROM discovery_feeds,json_each(discovery_feeds.ids))`, now()-7*day)
				}
			}
		}
		a.tick(a.ctx)
		select {
		case <-a.ctx.Done():
			return
		case <-tick.C:
		case <-a.signal:
		}
	}
}
func folder(id string) string {
	return os.Getenv(strings.ReplaceAll(strings.ToUpper(id), "-", "_") + "_DROP_DIR")
}
func (a *App) requestList(ctx context.Context, u user, configs map[string]M, id int64) ([]M, error) {
	scope, args := requestScope(u)
	if id > 0 {
		scope += " AND r.id=?"
		args = append(args, id)
	}
	return a.requestDetails(ctx, u, configs, scope, args)
}

func (a *App) requestDeliveries(ctx context.Context, scope string, args []any) (map[int64][]M, error) {
	deliveries, err := a.query(ctx, `SELECT i.request_id,i.target,i.status,i.error,i.updated FROM imports i JOIN requests r ON i.request_id=r.id`+scope+" ORDER BY i.target", args...)
	if err != nil {
		return nil, err
	}
	byID := map[int64][]M{}
	for _, d := range deliveries {
		id := number(d["request_id"])
		if d["status"] == "accepted" && d["error"] != nil {
			d["warning"] = d["error"]
			delete(d, "error")
		}
		delete(d, "request_id")
		byID[id] = append(byID[id], d)
	}
	return byID, nil
}

func (a *App) requestDetails(ctx context.Context, u user, configs map[string]M, scope string, args []any) ([]M, error) {
	byID, err := a.requestDeliveries(ctx, scope, args)
	if err != nil {
		return nil, err
	}
	controls := a.requestControls(ctx, u, configs)
	list, err := a.query(ctx, `SELECT r.id,r.responsible,r.resource_revision,r.remote,p.rules AS requestRules,u.enabled AS readerEnabled,
 CASE WHEN r.status='done' THEN rec.address END AS recipientAddress,
 CASE WHEN r.status='done' THEN rec.device END AS recipientDevice,
 CASE WHEN r.status='done' AND ?>0 THEN (
  EXISTS(SELECT 1 FROM community_managers WHERE user_id=u.id)
  OR EXISTS(SELECT 1 FROM library_accounts la JOIN community_servers cs ON cs.id=la.provider WHERE la.user_id=u.id AND cs.manager<>?)
 ) END AS privateRecipient,
 (coalesce(rec.address,'')<>'' OR (r.format='book' AND coalesce(rec.device,'')<>'')) AS hasRecipient,
 EXISTS(SELECT 1 FROM manager_resources WHERE manager=r.responsible AND state='active') AS activeGroup,u.name,r.user_id,r.format,r.category,r.classified_by AS classifiedBy,r.status,r.note,r.reason,r.source,r.progress,r.bytes,r.error,
 CASE WHEN r.source='torrent' AND r.status IN ('running','done','failed') THEN coalesce(json_extract(r.options,'$.torrentClient'),'qbittorrent') END AS torrentClient,
 CASE WHEN r.source='torrent' AND r.remote IS NOT NULL THEN 1 ELSE 0 END AS tracked,
 (SELECT wanted FROM request_mail WHERE request_id=r.id) AS mailWanted,
 r.released_at AS releasedAt,EXISTS(SELECT 1 FROM outputs WHERE request_id=r.id) AS external,a.phase AS selection,a.label AS selectionLabel,json_extract(r.options,'$.chosenLabel') AS chosenLabel,
 (SELECT label FROM proposals WHERE request_id=r.id AND r.status IN ('pending','waiting') AND expires>?) AS proposal,
 (SELECT json_extract(data,'$.distant') FROM proposals WHERE request_id=r.id) AS distantProposal,
 (SELECT language FROM request_languages WHERE request_id=r.id) AS language,r.filename,r.created,r.updated,b.data,d.data AS edition,d.revision AS edition_revision FROM requests r JOIN users u ON u.id=r.user_id JOIN books b ON b.id=r.book_id
 LEFT JOIN policies p ON p.user_id=u.id LEFT JOIN recipients rec ON rec.user_id=u.id
 LEFT JOIN library_editions d ON d.origin='local' AND d.book_id=b.id AND d.format=r.format AND r.status='done' AND r.filename<>''
 LEFT JOIN autoselect a ON a.request_id=r.id`+scope+` ORDER BY r.updated DESC,r.id DESC`, append([]any{a.ownerID.Load(), u.ID, now()}, args...)...)
	if err != nil {
		return nil, err
	}
	for _, r := range list {
		r["managerReview"] = u.Role == "manager" && number(r["responsible"]) == u.ID
		r["unassigned"] = number(r["responsible"]) < 0 || r["status"] == "pending" && number(r["responsible"]) > 0 && !yes(r["activeGroup"])
		delete(r, "activeGroup")
		if u.ID == a.ownerID.Load() && number(r["user_id"]) != u.ID && strings.Contains(str(r, "name"), "@") {
			r["name"] = maskedAddress(str(r, "name"))
		}
		book := visible(decode(r["data"]))
		if r["status"] == "done" && among(str(r, "category"), "manga", "bd") {
			book["copyCategory"] = r["category"]
		}
		if r["edition"] != nil {
			applyEdition(book, decode(r["edition"]), str(r, "format"), str(r, "edition_revision"))
		}
		delete(r, "edition")
		delete(r, "edition_revision")
		r["book"] = book
		if r["status"] == "failed" && r["source"] == "torrent" && r["error"] == "Torrent refusé par qBittorrent." {
			r["error"] = "L’ancienne version n’a pas reconnu la réponse de qBittorrent. Reprenez le suivi avant tout nouvel envoi."
		}
		delete(r, "data")
		r["imports"] = append([]M{}, byID[number(r["id"])]...)
		if r["selectionLabel"] == packReview {
			r["packReview"] = true
		}
		progress := controls.apply(r, decode(r["requestRules"]), byID[number(r["id"])], yes(r["readerEnabled"]), yes(r["hasRecipient"]))
		controls.mailOptions(r)
		delete(r, "readerEnabled")
		delete(r, "requestRules")
		delete(r, "hasRecipient")
		delete(r, "responsible")
		delete(r, "resource_revision")
		delete(r, "remote")
		if r["torrentClient"] == "qbittorrent" && controls.review.direct {
			for _, d := range byID[number(r["id"])] {
				if d["status"] == "failed" && strings.HasPrefix(str(d, "error"), "Dossier de réception non configuré.") {
					d["error"] = "Échec précédent sans dossier partagé. Avec qBittorrent 5.3 ou ultérieur, relancez cette livraison pour utiliser l’API."
				}
			}
		}
		if a.ownerID.Load() > 0 && u.ID != a.ownerID.Load() && !yes(r["managerReview"]) {
			for _, k := range []string{"proposal", "distantProposal", "chosenLabel", "selectionLabel", "packReview", "torrentClient", "canChoose", "tracked", "source"} {
				delete(r, k)
			}
		}
		if proposal := str(r, "proposal"); proposal != "" {
			if author := missingOfferAuthor(book, str(r, "format"), proposal); author != "" {
				r["proposalAuthor"] = author
			}
		}
		progress.project(r, u.Admin == 1)
		planRequestActions(u, r)
	}
	markBookNotices(list)
	return list, nil
}
func redact(m M, keys ...string) M {
	c := combine(m)
	for _, k := range keys {
		c[k] = str(m, k) != ""
	}
	return c
}

const seriesLinksSQL = "SELECT l.book_id AS bookId,l.series_id AS id,l.position AS number,c.name,c.total FROM series_links l JOIN series_catalog c ON c.id=l.series_id"

func (a *App) snapshot(ctx context.Context, u user, lang string, lazyDirectory bool, activeAccount int64, briefImports, briefIssues bool, tasks string, pendingVersion *string) (M, error) {
	var setup bool
	if u.ID == 0 {
		if err := a.db.QueryRowContext(ctx, "SELECT NOT EXISTS(SELECT 1 FROM users)").Scan(&setup); err != nil {
			return nil, err
		}
	}
	all, err := a.query(ctx, "SELECT s.id,s.config,s.synced,s.problem,t.skipped,s.sync_minutes,s.sync_failed,s.refresh_series FROM services s LEFT JOIN native_sync t ON s.id=t.id")
	if err != nil {
		return nil, err
	}
	configs := map[string]M{}
	meta := map[string]M{}
	for _, c := range all {
		id := str(c, "id")
		configs[id] = decode(c["config"])
		if !libraryID(id) {
			delete(c, "sync_minutes")
			delete(c, "sync_failed")
		}
		delete(c, "config")
		meta[id] = c
	}
	oidc := combine(defs.OIDC, configs["oidc"])
	m := M{"user": nil, "version": a.cfg.Version, "setup": setup, "tokenRequired": a.cfg.Setup != "", "oidc": M{"enabled": oidc["enabled"], "label": oidc["label"]}, "catalogue": publicCatalogue(), "providers": providers(u, configs)}
	favorites := []M{}
	if !setup {
		m["loginProviders"] = a.loginChoices(configs)
	}
	var reader readerOverview
	if u.ID != 0 {
		reader, err = a.readerOverview(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		lang = reader.language
		list, e := a.query(ctx, "SELECT b.data FROM favorites f JOIN books b ON f.book_id=b.id WHERE f.user_id=? ORDER BY f.rowid DESC", u.ID)
		if e != nil {
			return nil, e
		}
		for _, f := range list {
			favorites = append(favorites, visible(decode(f["data"])))
		}
	}
	if !setup && u.ID == 0 {
		m["plex"] = a.plexAvailable(ctx)
	}
	m["discovery"] = a.discover(ctx, u, lang, favorites, configs)
	h := a.highlights(ctx, u)
	if str(h, "provider") != "" && (yes(h["enabled"]) || u.Admin == 1) {
		a.addHighlightRanking(ctx, h, lang)
	}
	if str(h, "source") == "auto" || u.Admin == 1 {
		h["rotation"] = dailyCarousel(obj(m["discovery"]), defs.Catalogue, now()/day)
	}
	m["highlights"] = h
	m["summaryLanguage"] = a.summaryLanguage(ctx)
	m["defaultInterfaceLanguage"] = a.cfg.Defaults.interfaceDefault(configs["interface"])
	m["canSetInterfaceDefault"] = a.canManageInstance(u)
	if a.canManageInstance(u) {
		m["deploymentLanguage"] = a.cfg.Defaults.interfaceDefault(nil)
		m["usesDeploymentLanguage"] = !validInterfaceLanguage(str(configs["interface"], "language"))
	}
	if u.ID == 0 {
		return m, nil
	}
	links := []M{}
	inventories := M{}
	for _, id := range libraryKeys(configs) {
		if c := configs[id]; enabled(c, id) {
			status := a.syncStatus(id, meta[id], c)
			status["last"] = meta[id]["synced"]
			status["failed"] = !yes(status["syncing"]) && str(meta[id], "problem") != ""
			inventories[id] = status
		}
		if c := configs[id]; enabled(c, id) && str(c, "public") != "" {
			links = append(links, M{"id": id, "name": libraryName(id, c), "url": c["public"]})
		}
	}
	m["links"] = links
	if a.ownerID.Load() != 0 {
		if err := a.communityState(ctx, u, m, configs, meta, briefImports, tasks != ""); err != nil {
			return nil, err
		}
	}
	m["inventories"] = inventories
	m["user"] = u
	m["favorites"] = favorites
	var requests []M
	if tasks == "brief" {
		requests, err = a.requestIndex(ctx, u, configs)
	} else {
		requests, err = a.requestList(ctx, u, configs, 0)
	}
	if err != nil {
		return nil, err
	}
	m["requests"] = requests
	m["requestTotals"] = requestTotals(requests, u.Admin == 1)
	var issues []M
	if briefIssues {
		issues, err = a.issueReferences(ctx, u)
	} else {
		issues, err = a.issues(ctx, u)
	}
	if err != nil {
		return nil, err
	}
	m["issues"] = issues
	community, _ := m["community"].(M)
	m["navigationTotals"] = navigationTotals(u, issues, community)
	if err = a.pendingCatalogue(ctx, u.ID, m, pendingVersion); err != nil {
		return nil, err
	}
	policy := reader.policy
	rules := obj(policy["rules"])
	m["policy"] = policy
	if err = a.depositState(ctx, u, m); err != nil {
		return nil, err
	}
	if err = a.readerState(ctx, u, reader, m); err != nil {
		return nil, err
	}
	m["classification"] = classificationSettings(configs["classification"])
	m["archiveLabels"] = configs["archiveLabels"]
	if err = a.mcpState(ctx, u, m); err != nil {
		return nil, err
	}
	m["seriesProvider"] = !a.cfg.Offline && hcSeriesEnabled(configs["hardcover"])
	if m["seriesLinks"], err = a.query(ctx, seriesLinksSQL); err != nil {
		return nil, err
	}
	scope := a.access(ctx, u.ID)
	m["acquisitionReady"] = scope.active
	m["requestOnly"] = scope.requestOnly
	if scope.requestOnly {
		display := combine(rules)
		for _, kind := range []string{"book", "audio", "manga", "bd"} {
			if permission(rules, kind) != "deny" {
				display[kind] = "request"
			}
		}
		m["policy"] = combine(policy, M{"rules": display})
	}
	m["prowlarr"] = !scope.requestOnly && scope.on("prowlarr") && (rules["torrent"] != "deny" || scope.manager == 0 && rules["usenet"] != "deny")
	scheduler := a.cfg.Defaults.scheduler(configs["scheduler"])
	m["paused"] = scheduler["paused"]
	mail := combine(a.cfg.Defaults.mailForm(configs["smtp"]), reader.recipient)
	mail["links"] = str(mail, "linkBase") != ""
	m["mail"] = M{"enabled": mail["enabled"], "maxMB": mail["maxMB"], "formats": mail["formats"], "address": mail["address"], "automatic": mail["automatic"]}
	obj(m["mail"])["links"] = mail["links"]
	obj(m["mail"])["device"] = mail["device"]
	if yes(mail["enabled"]) {
		obj(m["mail"])["sender"] = mail["from"]
	}
	if u.Admin != 1 {
		mailCapabilities(obj(m["mail"]), str(mail, "linkBase"))
		return m, nil
	}
	if m["requireLogin"], err = a.loginRequired(ctx); err != nil {
		return nil, err
	}
	if a.depositOwner(u) {
		m["coverCache"] = true
	}
	m["oidc"] = redact(oidc, "secret")
	m["mail"] = redact(mail, "password")
	mailCapabilities(obj(m["mail"]), str(mail, "linkBase"))
	m["mailTemplate"] = M{"values": combine(defaultMailText, configs["mailTemplate"]), "defaults": defaultMailText}
	m["incomingConfigured"] = os.Getenv("INCOMING_DIR") != ""
	m["sourceNames"] = defs.SourceNames
	m["scheduler"] = scheduler
	hook := redact(combine(defs.Webhook, configs["webhook"], meta["webhook"]), "token")
	hook["configured"] = str(hook, "url") != ""
	delete(hook, "url")
	m["webhook"] = hook
	if row, e := a.one(ctx, "SELECT json_extract(config,'$.enabled') AS enabled,problem,synced FROM notification_channels WHERE user_id=? AND channel='email'", u.ID); e == nil {
		m["notificationEmail"] = row
	}
	// The owner needs a count and, only while editing, one current identity.
	// Legacy standalone administrators also depend on the full list for
	// last-admin protection. Keep their removal check unchanged.
	var users []M
	var accounts int
	compactOwner := lazyDirectory && u.ID == a.ownerID.Load() && u.Role == "owner"
	if compactOwner {
		if err := a.db.QueryRowContext(ctx, "SELECT count(*) FROM users WHERE id>0 AND enabled=1").Scan(&accounts); err != nil {
			return nil, err
		}
		if activeAccount > 0 {
			users, err = a.query(ctx, directoryUsers+" AND u.id=?", u.ID, activeAccount)
		}
	} else {
		users, err = a.query(ctx, directoryUsers+" ORDER BY u.id", u.ID)
	}
	if err != nil {
		return nil, err
	}
	for _, v := range users {
		if !compactOwner && yes(v["enabled"]) {
			accounts++
		}
		v["rules"] = decode(v["rules"])
		v["automatic"] = yes(v["automatic"])
		if u.ID == a.ownerID.Load() && yes(v["privateMail"]) {
			hidePrivateMail(v)
		} else {
			mailCapabilities(v, str(mail, "linkBase"))
		}
	}
	m["users"] = users
	dest := []M{}
	for _, d := range defs.Destinations {
		id := str(d, "id")
		dest = append(dest, redact(combine(d, configs["send"+id], M{"folder": folder(id)}), "password"))
	}
	m["destinations"] = dest
	counts, err := a.inventoryCounts(ctx)
	if err != nil {
		return nil, err
	}
	services := []M{}
	for _, d := range defs.Services {
		id := str(d, "id")
		c := redact(configs[id], "password", "token", "key")
		c["enabled"] = enabled(c, id)
		srv := combine(d, meta[id], M{"config": c})
		if id == "torrent" {
			c["client"] = torrentClient(c)
			if other := configs["torrent_alt"]; len(other) > 0 && torrentClient(other) != torrentClient(c) {
				srv["alternative"] = redact(other, "password", "token", "key")
			}
		}
		if libraryID(id) {
			if !a.cfg.Offline && libraryProvider(id, c) {
				srv["directoryServer"] = loginServer(c)
			}
			srv = combine(srv, a.syncStatus(id, meta[id], c))
			srv["failedAt"] = srv["sync_failed"]
			delete(srv, "sync_minutes")
			delete(srv, "sync_failed")
			srv["inventory"] = counts[id]
		}
		services = append(services, srv)
	}
	m["services"] = services
	dashboard := adminOverview(services, accounts, dest)
	dashboard["database"] = "SQLite"
	if a.pgSchema != "" {
		dashboard["database"] = "PostgreSQL"
	}
	m["dashboard"] = dashboard
	return m, nil
}

// Fixed-size lock stripes coalesce identical work without keeping an
// unbounded registry of book IDs or client-controlled URLs.
type keyedLocks [128]chan struct{}

func newKeyedLocks() keyedLocks {
	var l keyedLocks
	for i := range l {
		l[i] = make(chan struct{}, 1)
	}
	return l
}
func (l *keyedLocks) lock(ctx context.Context, key string) (func(), error) {
	v := digest(key)
	c := l[(int(v[0])*31+int(v[1]))%len(l)]
	select {
	case c <- struct{}{}:
		return func() { <-c }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
