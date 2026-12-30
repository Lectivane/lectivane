package core

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

var missing = fail{404, "Ressource introuvable."}
var slowDown = fail{429, "Trop de tentatives. Réessayez dans deux minutes."}

func (a *App) extra(w http.ResponseWriter, r *http.Request) {
	u, e := a.identity(r)
	if e != nil {
		problem(w, e)
		return
	}
	op := strings.TrimPrefix(r.URL.Path, "/api/")
	p := strings.Split(op, "/")
	post := r.Method == "POST"
	if !post && r.Method != "GET" {
		problem(w, missing)
		return
	}
	public := post && among(op, "oidc/start", "plex/start", "plex/finish") || !post && among(op, "forms/discovery", "search", "books/jacket", "books/cover", "oidc/callback")
	if u.ID == 0 && !public {
		problem(w, unauthorized)
		return
	}
	ctx := r.Context()
	if op == "account-import/preview" && post && (u.Admin == 1 || u.Role == "manager") && !a.rate(r, op+":"+text(u.ID), 6, 2*time.Minute) {
		problem(w, slowDown)
		return
	}
	if post && p[0] == "issues" && !a.rate(r, "issues:"+text(u.ID), 25, time.Minute) {
		problem(w, fail{429, "Trop de messages. Réessayez dans une minute."})
		return
	}
	if p[0] == "reset-by-mail" && !a.rate(r, "reset-by-mail:"+text(u.ID), 5, time.Minute) {
		problem(w, fail{429, "Trop d’envois. Patientez une minute."})
		return
	}
	if (op == "smtp/sample" || op == "grimmory/refresh" || op == "library/mail") && !a.rate(r, op+":"+text(u.ID), 4, time.Minute) {
		problem(w, slowDown)
		return
	}
	if op == "search" && !a.rate(r, "search:"+limit(r.URL.Query().Get("provider"), 24), 35, time.Minute) ||
		(among(op, "suggestions", "offers", "mail", "discovery/refresh", "availability", "community/link") || strings.HasSuffix(op, "/releases")) && !a.rate(r, p[len(p)-1]+":"+text(u.ID), 15, time.Minute) {
		problem(w, fail{429, "Trop de requêtes. Réessayez dans une minute."})
		return
	}
	var res any
	if !post {
		switch {
		case op == "kobo":
			if !a.rate(r, "kobo:"+text(u.ID), 30, time.Minute) {
				e = slowDown
				break
			}
			query := r.URL.Query()
			res, e = a.koboList(ctx, u, query.Get("view") == "shelf", number(query.Get("page")))
		case op == "forms/deposits":
			res, e = a.depositForm(ctx, u)
		case op == "deposits":
			res, e = a.listDeposits(ctx, u)
		case len(p) == 3 && p[0] == "forms" && p[1] == "directory":
			res, e = a.directoryForm(ctx, u, p[2])
		case op == "forms/peer":
			w.Header().Set("Cache-Control", "private, no-store")
			res, e = a.peerGrants(ctx, u, nil)
		case op == "mcp/setup":
			res, e = a.mcpSetup(ctx, u)
		case len(p) == 3 && p[0] == "forms" && p[1] == "self":
			res, e = a.selfForm(ctx, u, p[2])
		case op == "forms/archives":
			res, e = a.archiveForm(ctx, u)
		case op == "forms/artwork":
			res, e = a.artworkForm(ctx, u, r.URL.Query().Get("id"))
		case op == "forms/references":
			res, e = a.referenceForm(ctx, u, r.URL.Query())
		case op == "forms/volumes":
			res, e = a.seriesRequestForm(ctx, u, r.URL.Query())
		case op == "forms/series":
			res, e = a.seriesForm(ctx, u, r.URL.Query())
		case op == "forms/discovery":
			if e = a.canBrowse(ctx, u); e == nil {
				res, e = a.discoveryForm(ctx, u, false)
			}
		case op == "forms/home":
			if r.URL.Query().Get("view") == "layout" {
				res, e = a.discoveryForm(ctx, u, true)
			} else {
				res, e = a.homeForm(ctx, u)
			}
		case op == "forms/kobo":
			res, e = a.koboForm(ctx, u)
		case op == "forms/imports":
			w.Header().Set("Cache-Control", "private, no-store")
			res, e = a.importPage(ctx, u, r.URL.Query())
		case op == "forms/users":
			w.Header().Set("Cache-Control", "private, no-store")
			res, e = a.usersForm(ctx, u, r.URL.Query().Get("version"))
		case op == "forms/account/new":
			res, e = a.newAccountForm(ctx, u)
		case len(p) == 4 && p[0] == "forms" && p[1] == "request":
			res, e = a.requestForm(ctx, u, p[2], number(p[3]))
		case len(p) == 4 && p[0] == "forms" && p[1] == "role":
			res, e = a.roleForm(ctx, u, p[2], p[3])
		case len(p) == 3 && p[0] == "forms" && p[1] == "account":
			id := number(p[2])
			var fields M
			fields, e = a.accountForm(ctx, u, id)
			if e == nil && r.URL.Query().Get("view") == "center" {
				res = accountCenter(a.interfaceLanguage(ctx, u), id, a.canManageInstance(u), fields)
			} else {
				res = fields
			}
		case len(p) == 4 && p[0] == "forms" && p[1] == "space":
			res, e = a.spaceForm(ctx, u, p[2], p[3])
		case len(p) == 3 && p[0] == "forms" && p[1] == "destination":
			res, e = a.routingForm(ctx, u, p[1], p[2])
		case len(p) == 2 && p[0] == "forms" && among(p[1], "classification", "simulate"):
			res, e = a.routingForm(ctx, u, p[1], "")
		case len(p) == 2 && p[0] == "forms":
			res, e = a.adminSetup(ctx, u, p[1])
		case op == "torrent/setup":
			res, e = a.torrentSetup(ctx, u)
		case op == "mcp/inbox":
			res, e = a.reviewInbox(ctx, u)
		case op == "library/space":
			if r.URL.Query().Get("view") == "form" {
				res, e = a.storageForm(ctx, u)
			} else {
				res, e = a.spaceItems(ctx, u, 0)
			}
		case len(p) == 2 && p[0] == "mail-link":
			if !a.rate(r, "mail-link:"+text(u.ID), 20, time.Minute) {
				e = slowDown
				break
			}
			file := r.URL.Query().Get("file") == "1"
			res, e = a.mailLink(w, r, u, p[1], file)
			if file && e == nil {
				return
			}
		case op == "art/preview" && u.Admin == 1:
			if !a.rate(r, op+":"+text(u.ID), 120, time.Minute) {
				e = slowDown
				break
			}
			e = a.artPreview(ctx, w, r, u.ID)
			if e == nil {
				return
			}
		case op == "books/jacket" || op == "books/cover":
			if e = a.canBrowse(ctx, u); e != nil {
				break
			}
			if !a.rate(r, op+":"+text(u.ID), map[string]int{"books/cover": 600, "books/jacket": 80}[op], time.Minute) {
				e = slowDown
				break
			}
			if op == "books/cover" {
				e = a.metadataCover(ctx, w, r, u)
			} else {
				e = a.jacket(ctx, w, r, u)
			}
			if e == nil {
				return
			}
		case op == "books/summary":
			if !a.rate(r, op+":"+text(u.ID), 40, time.Minute) {
				e = slowDown
				break
			}
			res, e = a.bookSummary(ctx, u, r.URL.Query().Get("id"))
		case op == "torrent/files":
			if !a.handles(ctx, u, number(r.URL.Query().Get("request"))) {
				e = forbidden
				break
			}
			res, e = a.torrentChoices(ctx, u, number(r.URL.Query().Get("request")), r.URL.Query().Get("view"))
		case op == "reading/recent":
			if !a.rate(r, op+":"+text(u.ID), 30, time.Minute) {
				e = slowDown
				break
			}
			res, e = a.recentReadings(ctx, u)
		case op == "library/files":
			q := r.URL.Query()
			res, e = a.libraryOptions(ctx, u, q.Get("origin"), q.Get("id"), q.Get("format"), a.copyDestinations(ctx, u))
		case op == "library/file-size":
			if !a.rate(r, op+":"+text(u.ID), 45, time.Minute) {
				e = slowDown
				break
			}
			q := r.URL.Query()
			res, e = a.libraryFileSize(ctx, u, M{"origin": q.Get("origin"), "id": q.Get("id"), "format": q.Get("format"), "ref": q.Get("ref")})
		case op == "library/file":
			if !a.rate(r, op+":"+text(u.ID), 20, time.Minute) {
				e = slowDown
				break
			}
			q := r.URL.Query()
			_, e = a.sendLibraryFile(ctx, w, r, u, M{"origin": q.Get("origin"), "id": q.Get("id"), "format": q.Get("format"), "ref": q.Get("ref")}, false)
			if e == nil {
				return
			}
		case op == "series":
			if q := r.URL.Query(); among(q.Get("view"), "index", "volumes") {
				res, e = a.seriesBrowser(ctx, u, q)
			} else {
				res, e = a.seriesPage(ctx, u)
			}
		case op == "series/batch" && u.Admin == 1:
			res = a.batchStatus()
		case op == "issues" && r.URL.Query().Get("view") == "list":
			res, e = a.issuePage(ctx, u, r.URL.Query())
		case len(p) == 2 && p[0] == "issues" && numeric.MatchString(p[1]) && r.URL.Query().Get("view") == "archive":
			res, e = a.issueDialog(ctx, u, number(p[1]), r.URL.Query(), true)
		case len(p) == 2 && p[0] == "issues" && numeric.MatchString(p[1]):
			id := number(p[1])
			var thread M
			thread, e = a.issueThread(ctx, u, id)
			if q := r.URL.Query(); e == nil && q.Get("view") == "thread" {
				out := renderIssueThread(id, u, a.interfaceLanguage(ctx, u), thread, number(q.Get("seen")), q.Get("cursor"))
				if q.Get("form") == "open" {
					out["dialog"], e = a.issueDialog(ctx, u, id, q, false)
				}
				res = out
			} else {
				res = thread
			}
		case op == "oidc/callback":
			result := a.loginOIDC(w, r, u)
			w.Header().Set("Cache-Control", "no-store")
			if result == "mfa" {
				http.Redirect(w, r, "/connexion?mfa=1", http.StatusSeeOther)
				return
			}
			http.Redirect(w, r, "/?oidc="+result, http.StatusSeeOther)
			return
		case op == "activity" && r.URL.Query().Has("feed"):
			res, e = a.activityPage(ctx, u, r.URL.Query())
		case op == "activity":
			var list []M
			var seen int64
			query := r.URL.Query()
			if query.Get("tasks") == "brief" {
				list, e = a.requestIndex(ctx, u, nil)
			} else {
				list, e = a.requests(ctx, u)
			}
			if e == nil {
				e = a.db.QueryRowContext(ctx, "SELECT coalesce((SELECT seen FROM profiles WHERE user_id=?),0)", u.ID).Scan(&seen)
				lang := r.URL.Query().Get("lang")
				if !validInterfaceLanguage(lang) {
					lang = a.interfaceLanguage(ctx, u)
				}
				data := M{"requests": list, "requestTotals": requestTotals(list, u.Admin == 1), "requestActivity": requestActivity(list, seen)}
				if e == nil {
					if query.Get("tasks") == "" {
						data["deliveryLabels"] = deliveryLabels(list, lang)
					}
					e = a.taskPage(ctx, u, query, lang, data)
				}
				res = data
			}
		case op == "events":
			a.events(w, r, u)
			return
		case op == "search":
			if e = a.canBrowse(ctx, u); e == nil {
				res, e = a.search(ctx, u, r.URL.Query())
			}
		case len(p) == 2 && p[0] == "avatars":
			e = a.serveAvatar(ctx, w, u, p[1])
			if e == nil {
				return
			}
		case len(p) == 2 && p[0] == "covers":
			e = a.libraryCover(ctx, w, p[1], r.Header.Get("If-None-Match"))
			if e == nil {
				return
			}
		case len(p) == 3 && p[0] == "requests" && p[2] == "file":
			e = a.serveDownload(w, r, u, number(p[1]))
			if e == nil {
				return
			}
		default:
			e = missing
		}
		if e == nil && (p[0] == "forms" || op == "torrent/setup") && r.URL.Query().Get("guides") == "inline" {
			if form, ok := res.(M); ok {
				e = a.attachGuide(ctx, u, p, form)
			}
		}
	} else {
		maxBody := int64(24000)
		if op == "archive-labels" && u.Admin == 1 {
			// Up to 2,000 individually classified archives, with a 64-byte ID each.
			maxBody = 160000
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		var b M
		if err != nil || json.Unmarshal(raw, &b) != nil || b == nil {
			problem(w, invalid)
			return
		}
		if among(op, "password", "account/delete", "oidc/start", "oidc/unlink", "mail") || p[0] == "users" {
			if !a.allow(r) {
				problem(w, slowDown)
				return
			}
			select {
			case a.hashSlots <- struct{}{}:
				defer func() { <-a.hashSlots }()
			default:
				problem(w, slowDown)
				return
			}
		}
		switch op {
		case "reading/open", "reading/save", "reading/remove":
			if !a.rate(r, op+":"+text(u.ID), 150, time.Minute) {
				e = slowDown
				break
			}
			res, e = a.readingAction(ctx, u, op, b)
		case "kobo/pair", "kobo/revoke", "kobo/add", "kobo/remove", "kobo/progress":
			if !a.rate(r, op+":"+text(u.ID), map[string]int{"kobo/pair": 5, "kobo/revoke": 10, "kobo/add": 30, "kobo/remove": 60, "kobo/progress": 12}[op], time.Minute) {
				e = slowDown
				break
			}
			res, e = a.koboAction(ctx, u, op, b)
		case "account-rights":
			e = a.updateAccountRights(ctx, u, b)
		case "reader-group":
			res, e = a.readerGroup(ctx, u, b)
		case "deposits/grant":
			e = a.grantDeposits(ctx, u, b)
		case "deposits/confirm":
			res, e = a.confirmDeposit(ctx, u, b)
		case "deposits/discard":
			e = a.discardDeposit(ctx, u, str(b, "token"))
		case "deposits/lookup":
			if !a.rate(r, op+":"+text(u.ID), 45, time.Minute) {
				e = slowDown
				break
			}
			res, e = a.lookupDeposit(ctx, u, b)
		case "torrent/keep":
			if !a.handles(ctx, u, number(b["request"])) {
				e = forbidden
				break
			}
			e = a.keepTorrentFile(ctx, number(b["request"]), str(b, "ref"))
		case "community/request-file":
			e = a.requestFile(ctx, u, b)
		case "community/follow":
			e = a.followRequest(ctx, u, b)
		case "community/resources", "community/sponsor", "community/space", "community/link", "community/reception", "community/grant", "community/local", "community/server", "community/access", "community/connection", "community/role", "community/reader", "community/receive", "community/decision", "community/decisions", "community/review", "community/sync":
			res, e = a.communityAction(ctx, u, op, b)
		case "account-import/preview":
			res, e = a.previewDirectory(ctx, u, b)
		case "account-import/confirm":
			res, e = a.importDirectory(ctx, u, b)
		case "peer/grants":
			w.Header().Set("Cache-Control", "private, no-store")
			res, e = a.peerGrants(ctx, u, b)
		case "shelf":
			e = a.setShelf(ctx, u, b)
		case "notifications":
			e = a.configureNotifications(ctx, u, b)
		case "forms/users":
			res, e = a.usersPage(ctx, u, b)
		case "availability":
			e = a.watchAvailability(ctx, u, b)
		case "highlights/ranking":
			if u.Admin != 1 {
				e = forbidden
				break
			}
			if yes(b["refresh"]) && !a.rate(r, op+":"+text(u.ID), 5, time.Minute) {
				e = slowDown
				break
			}
			res, e = a.previewRanking(ctx, u, b)
		case "art/search":
			if u.Admin != 1 {
				e = forbidden
				break
			}
			if !a.rate(r, op+":"+text(u.ID), 12, time.Minute) {
				e = slowDown
				break
			}
			res, e = a.searchArt(ctx, u.ID, b)
		case "mcp/inbox":
			if !a.rate(r, op+":"+text(u.ID), 180, time.Minute) {
				e = slowDown
				break
			}
			res, e = a.reviewPage(ctx, u, b)
		case "library/files":
			if !a.rate(r, op+":"+text(u.ID), 120, time.Minute) {
				e = slowDown
				break
			}
			res, e = a.fileOptions(ctx, u, b)
		case "library/import":
			if !a.rate(r, op+":"+text(u.ID), 10, time.Minute) {
				e = slowDown
			} else {
				res, e = a.copyToLibrary(ctx, u, b)
			}
		case "library/mail":
			var linked bool
			linked, e = a.sendLibraryFile(ctx, w, r, u, b, true)
			res = M{"ok": e == nil, "linked": linked}
		case "library/edition":
			e = a.correctEdition(ctx, u, b)
		case "library/editions", "series/references":
			if !a.rate(r, "series/references:"+text(u.ID), 12, time.Minute) {
				e = slowDown
				break
			}
			if op == "library/editions" {
				res, e = a.findEditions(ctx, u, b)
			} else {
				res, e = a.seriesReferences(ctx, u, b)
			}
			if e == nil && yes(b["render"]) {
				p := panel{lang: a.interfaceLanguage(ctx, u)}
				res = p.referenceChoices(obj(res), op == "library/editions", u.Admin == 1, str(b, "format"))
			}
		case "series/enrich":
			if !a.rate(r, "series:"+text(u.ID), 20, time.Minute) {
				e = slowDown
				break
			}
			res, e = a.enrichSeries(ctx, u, b)
		case "series/batch":
			if u.Admin != 1 {
				e = forbidden
				break
			}
			res, e = a.startSeriesBatch(ctx, u, b)
		case "series/merge":
			res, e = a.mergeSeries(ctx, u, b)
		case "series/request":
			res, e = a.requestVolumes(ctx, u, b)
		case "issues":
			res, e = a.reportIssue(ctx, u, b)
		case "plex/start", "plex/finish":
			if !a.allow(r) {
				e = slowDown
				break
			}
			w.Header().Set("Cache-Control", "no-store")
			if op == "plex/start" {
				res, e = a.plexStart(w, r, u, b)
			} else {
				res, e = a.plexFinish(w, r, u, b)
			}
		case "plex/invite":
			w.Header().Set("Cache-Control", "private, no-store")
			res, e = a.plexInvite(ctx, u, b)
		case "plex/manage":
			e = a.plexManage(r, u, b)
		case "oidc/start":
			res, e = a.startOIDC(w, r, u, b)
		case "oidc/unlink":
			e = a.unlink(ctx, u, str(b, "password"))
		case "account/delete":
			e = a.deleteAccount(ctx, u, b, token(r))
			if e == nil {
				a.session(w, "", false)
			}
		case "password":
			e = a.editAccount(ctx, u, u.ID, b, true, token(r))
		case "discovery/preferences":
			e = a.preferencesLayout(ctx, u.ID, b)
		case "mail":
			e = a.enqueue(ctx, number(b["id"]), "email", u, b)
		case "suggestions", "offers":
			res, e = a.offers(ctx, u, b, 0, op == "suggestions")
		case "select":
			res, e = a.selectOffer(ctx, u, b)
		default:
			if len(p) == 2 && p[0] == "issues" && numeric.MatchString(p[1]) {
				e = a.updateIssue(ctx, u, number(p[1]), b)
			} else if len(p) == 3 && p[0] == "requests" && numeric.MatchString(p[1]) {
				id := number(p[1])
				if p[2] == "releases" {
					res, e = a.offers(ctx, u, b, id, false)
				} else if p[2] == "choose" && u.Admin != 1 {
					res, e = a.chooseWaiting(ctx, u, id, b)
				} else {
					e = a.changeRequest(ctx, u, id, p[2], b)
				}
			} else if u.Admin != 1 {
				e = forbidden
			} else {
				res, e = a.admin(ctx, op, p, u, b)
			}
		}
		if e == nil && p[0] != "kobo" && !yes(b["test"]) && !among(op, "reading/open", "forms/users", "cover-cache", "deposits/discard", "deposits/lookup", "routing/preview", "account-import/preview", "highlights/ranking", "art/search", "offers", "suggestions", "plex/start", "plex/finish", "plex/invite", "oidc/start", "smtp/preview", "smtp/sample", "series/enrich", "series/references", "series/batch", "library/mail", "library/editions", "library/files", "mcp/inbox") && !strings.HasPrefix(op, "test/") && !strings.HasSuffix(op, "/releases") {
			if among(op, "shelf", "availability", "reading/save", "reading/remove") {
				a.refreshAccount(u.ID)
			} else {
				a.notify("refresh")
				if p[0] != "mcp" && op != "library/space" {
					a.wake()
				}
			}
		}
	}
	if e != nil {
		problem(w, e)
		return
	}
	if res == nil {
		res = M{"ok": true}
	}
	send(w, 200, res)
}
func (a *App) admin(ctx context.Context, op string, p []string, u user, b M) (any, error) {
	switch op {
	case "library/space":
		return a.releaseSpace(ctx, u, b)
	case "mcp/access":
		return a.mcpAccess(ctx, u, b)
	case "mcp/analyze":
		return a.analyzeLibrary(ctx, u, b)
	case "mcp/task":
		return a.reviewTask(ctx, u, b)
	case "mcp/review":
		return nil, a.mcpReview(ctx, u, b)
	case "interface/default":
		if !a.canManageInstance(u) {
			return nil, forbidden
		}
		lang, ok := b["language"].(string)
		if lang == "deployment" {
			return nil, a.put(ctx, "interface", M{})
		}
		if !ok || !validInterfaceLanguage(lang) {
			return nil, invalid
		}
		return nil, a.put(ctx, "interface", M{"language": lang})

	case "routing/preview":
		preview, err := a.previewRouting(ctx, b)
		if err != nil || !yes(b["render"]) {
			return preview, err
		}
		view := panel{lang: a.interfaceLanguage(ctx, u)}
		view.simulationResult(preview, number(b["user"]), b["draft"] != nil)
		return M{"html": view.String()}, nil
	case "series":
		return a.saveSeries(ctx, b)
	case "cover-cache":
		return a.coverControls(ctx, u, b)
	case "oidc":
		return a.configureOIDC(ctx, b)
	case "discovery/defaults":
		return nil, a.preferencesLayout(ctx, 0, b)
	case "discovery/refresh":
		a.refresh(true)
		return nil, nil
	case "smtp":
		return a.configureMail(ctx, b, 0)
	case "smtp/sample":
		return a.configureMail(ctx, b, u.ID)
	case "smtp/preview":
		return previewMail(b)
	case "grimmory/refresh":
		err := a.refreshGrimmory(ctx, number(b["request"]))
		// The NAS may have detected the file or an administrator may already
		// have scanned the folder, even when this user can't trigger a scan.
		if a.on("grimmory") {
			a.scheduleSync("grimmory")
		}
		if err != nil {
			return nil, err
		}
		a.checkDeliveries("grimmory")
		return M{"message": "Analyse demandée à Grimmory. Aucun fichier renvoyé."}, nil
	case "smtp/template":
		fields, err := mailText(b)
		if err != nil {
			return nil, err
		}
		return nil, a.put(ctx, "mailTemplate", fields)
	case "archive-labels":
		return nil, a.saveArchiveLabels(ctx, u, b)
	case "classification":
		c, err := checkedClassification(b)
		if err != nil {
			return nil, err
		}
		return nil, a.put(ctx, "classification", c)
	case "scheduler":
		n := number(b["parallel"])
		if n < 1 || n > 8 {
			return nil, bad("Choisissez entre 1 et 8 transferts simultanés.")
		}
		return nil, a.put(ctx, "scheduler", M{"paused": yes(b["paused"]), "parallel": n})
	case "test/comicvine":
		c, err := a.serviceConfig("comicvine", combine(b, M{"enabled": true}))
		if err != nil {
			return nil, err
		}
		return a.testComicVine(ctx, c)
	case "test/torrent":
		c, e := a.serviceConfig("torrent", combine(b, M{"enabled": true}))
		if e != nil {
			return nil, e
		}
		if torrentClient(c) == "transmission" {
			return a.testTransmission(ctx, c)
		}
		return a.qbit(ctx, c)
	case "webhook":
		if !a.canManageInstance(u) {
			return nil, forbidden
		}
		b["events"] = slices.DeleteFunc(stringsOf(b["events"]), func(k string) bool { return among(k, "clearToken", "enabled") })
		return nil, a.configureNotifications(ctx, u, M{"webhook": b})
	}
	if len(p) == 3 && p[0] == "test" && p[1] == "library" && slices.Contains(defs.Libraries, p[2]) {
		if yes(b["saved"]) {
			c := a.config(p[2])
			if !enabled(c, p[2]) || !unchanged(c, b, "url", "username", "libraryId") {
				return nil, conflict("La bibliothèque a changé. Rouvrez les réglages de classement.")
			}
			_, res, err := a.inventory(ctx, p[2], c, true)
			return res, err
		}
		c, e := a.serviceConfig(p[2], combine(b, M{"enabled": true}))
		if e != nil {
			return nil, e
		}
		_, res, e := a.inventory(ctx, p[2], c, true)
		return res, e
	}
	if len(p) != 2 {
		return nil, missing
	}
	id := p[1]
	switch p[0] {
	case "services":
		if namedServer(id) {
			return nil, forbidden
		}
		return nil, a.service(ctx, id, b)
	case "sync":
		if !slices.Contains(defs.Libraries, id) || !a.on(id) {
			return nil, invalid
		}
		n, e := a.syncInventory(ctx, id)
		return M{"count": n}, e
	case "imports":
		if !slices.Contains(defs.Targets, id) {
			return nil, invalid
		}
		if number(b["request"]) > 0 {
			if yes(b["afterSync"]) || yes(b["cancelAfterSync"]) {
				return nil, a.deferImport(ctx, number(b["request"]), id, yes(b["cancelAfterSync"]))
			}
			return nil, a.enqueue(ctx, number(b["request"]), id, u, b)
		}
		return a.configureImport(ctx, id, b)
	}
	if !numeric.MatchString(id) {
		return nil, missing
	}
	uid := number(id)
	if _, e := a.one(ctx, "SELECT id FROM users WHERE id=?", uid); e != nil {
		return nil, e
	}
	switch p[0] {
	case "policies":
		return nil, a.savePolicy(ctx, uid, b)
	case "users":
		return nil, a.editAccount(ctx, u, uid, b, false, "")
	case "reset-by-mail":
		return nil, a.sendPasswordReset(ctx, u, uid, str(b, "mailAddress"))
	case "recipients":
		var managed bool
		if err := a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM library_accounts l JOIN community_servers s ON s.id=l.provider WHERE l.user_id=? AND s.manager<>?)", uid, u.ID).Scan(&managed); err != nil {
			return nil, err
		}
		if managed {
			return nil, forbidden
		}
		return nil, a.saveRecipient(ctx, uid, b)
	}
	return nil, missing
}
