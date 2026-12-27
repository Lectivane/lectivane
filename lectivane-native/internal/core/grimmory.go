package core

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// Manual refresh remains available on NAS mounts which miss file events.
func (a *App) scanGrimmory(ctx context.Context, c M) error {
	return a.indexGrimmory(ctx, c, false)
}

func (a *App) indexGrimmory(ctx context.Context, c M, automatic bool) error {
	id := str(c, "libraryId")
	if c["mode"] != "upload" || !numeric.MatchString(id) {
		return invalid
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	h, err := a.importAuth(ctx, "grimmory", c)
	if err != nil {
		if strings.Contains(safeError(err), "HTTP 404") {
			return bad("Fichier accepté. Actualisation impossible (HTTP 404). Vérifiez l’adresse d’import puis relancez uniquement l’actualisation.")
		}
		return bad("Connexion à Grimmory impossible pour actualiser la bibliothèque. Vérifiez le compte d’import.")
	}
	if automatic {
		// A forced scan races Grimmory's own watcher and can start two
		// memory-intensive PDF decoders on the same book. Only force a
		// scan if this exact destination explicitly has no watcher.
		var list any
		_, err = a.fetch(ctx, str(c, "url")+"/api/v1/libraries", h, nil, &list)
		if err == nil {
			if nested := obj(list)["data"]; nested != nil {
				list = nested
			}
			for _, entry := range asList(list) {
				row := obj(entry)
				if str(row, "id") != id {
					continue
				}
				if watch, known := row["watch"].(bool); known {
					if watch {
						return nil
					}
					return a.refreshGrimmoryLibrary(ctx, c, h)
				}
			}
		}
		return bad("Fichier accepté. Surveillance du dossier inconnue. Si le titre reste absent, lancez une actualisation de Grimmory.")
	}
	return a.refreshGrimmoryLibrary(ctx, c, h)
}

func (a *App) refreshGrimmoryLibrary(ctx context.Context, c M, h headers) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, str(c, "url")+"/api/v1/libraries/"+str(c, "libraryId")+"/refresh", nil)
	if err != nil {
		return invalid
	}
	for k, v := range h {
		req.Header.Set(k, v)
	}
	cl := &http.Client{Transport: a.client.Transport, CheckRedirect: noRedirect}
	res, err := cl.Do(req)
	if err != nil {
		return bad("Grimmory ne répond pas à la demande d’actualisation.")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNoContent:
		return nil
	case http.StatusForbidden:
		return bad("Grimmory refuse l’actualisation (403). Lancez une analyse dans Grimmory ou vérifiez les droits de gestion des bibliothèques du compte d’import.")
	case http.StatusUnauthorized:
		return bad("Grimmory a refusé la connexion. Vérifiez le compte d’import.")
	}
	return bad("Actualisation non confirmée par Grimmory (HTTP " + text(res.StatusCode) + "). Vérifiez la bibliothèque dans Grimmory.")
}

// Only allow refreshing the original destination, never a library supplied by
// the browser. The accepted state prevents retries from creating duplicates.
func (a *App) refreshGrimmory(ctx context.Context, id int64) error {
	return a.refreshGrimmoryAt(ctx, id, "grimmory")
}
func (a *App) refreshGrimmoryAt(ctx context.Context, id int64, target string) error {
	return a.indexGrimmoryAt(ctx, id, target, false)
}

func (a *App) indexGrimmoryAt(ctx context.Context, id int64, target string, automatic bool) error {
	key := "scan:" + target + ":" + text(id)
	if _, busy := a.synchronizing.LoadOrStore(key, true); busy {
		return conflict("Actualisation de cette demande déjà en cours.")
	}
	defer a.synchronizing.Delete(key)
	j, e := a.one(ctx, "SELECT destination FROM imports WHERE request_id=? AND target=? AND status='accepted'", id, target)
	if e != nil {
		return conflict("Aucun envoi à vérifier dans Grimmory pour cette demande.")
	}
	r, e := a.requestRow(ctx, id)
	if e != nil {
		return e
	}
	c, route, e := a.route(ctx, r, target, strings.HasPrefix(str(j, "destination"), "auto:"))
	if e != nil || route != j["destination"] || c["mode"] != "upload" {
		return conflict("La destination ou les droits ont changé. Vérifiez le dossier dans Grimmory.")
	}
	err := a.indexGrimmory(ctx, c, automatic)
	var warning any
	if err != nil {
		warning = safeError(err)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	e = a.exec(ctx, "UPDATE imports SET error=?,updated=? WHERE request_id=? AND target=? AND status='accepted' AND destination=?", warning, now(), id, target, route)
	a.notify("refresh")
	if e != nil {
		return e
	}
	return err
}

// The import URL may be reachable while the public OPDS feed is down.
// Check only a bounded page of new files and only after a successful upload.
// Never infer a missing book (or re-upload it) from an incomplete page.
func (a *App) confirmGrimmoryUploads(ctx context.Context, target string) {
	rows, e := a.query(ctx, `SELECT i.request_id,i.destination FROM imports i WHERE target=? AND status='accepted' AND updated>=? ORDER BY updated DESC LIMIT 50`, target, now()-600000)
	if e != nil || len(rows) == 0 {
		return
	}
	base := a.config("send" + target)
	if base["mode"] != "upload" || !yes(base["enabled"]) {
		return
	}
	pages := map[string][]any{}
	var h headers
	for _, pending := range rows {
		id := number(pending["request_id"])
		r, err := a.requestRow(ctx, id)
		if err != nil || number(r["bytes"]) <= 0 || str(r, "filename") == "" {
			continue
		}
		c, key, err := a.routeWithConfig(ctx, r, target, strings.HasPrefix(str(pending, "destination"), "auto:"), base)
		library := str(c, "libraryId")
		if err != nil || key != pending["destination"] || c["mode"] != "upload" || !numeric.MatchString(library) {
			continue
		}
		if h == nil {
			h, err = a.importAuth(ctx, "grimmory", c)
			if err != nil {
				return
			}
		}
		if _, seen := pages[library]; !seen {
			var page struct {
				Content []any `json:"content"`
			}
			uri := str(c, "url") + "/api/v1/books/page?facet=library:" + library + "&size=24&sort=-addedOn"
			if _, err = a.fetch(ctx, uri, h, nil, &page); err != nil {
				return
			}
			pages[library] = page.Content
		}
		if !grimmoryFileListed(pages[library], library, id, str(r, "filename"), number(r["bytes"])) {
			continue
		}
		if _, current, err := a.route(ctx, r, target, strings.HasPrefix(key, "auto:")); err != nil || current != key {
			continue
		}
		if err = a.exec(ctx, "UPDATE imports SET status='confirmed',updated=?,error=NULL WHERE target=? AND request_id=? AND destination=? AND status='accepted'", now(), target, id, key); err == nil {
			a.notify("refresh")
		}
	}
}

func grimmoryFileListed(items []any, library string, id int64, filename string, size int64) bool {
	for _, item := range items {
		row := obj(item)
		f := obj(row["primaryFile"])
		name := str(f, "fileName")
		kb := number(f["fileSizeKb"])
		if str(row, "libraryId") == library && number(row["id"]) > 0 && kb > 0 && (kb == size/1024 || kb == (size+1023)/1024) &&
			extension(filename) != "" && extension(name) == extension(filename) && strings.Contains(name, " [LV-"+text(id)+"]") {
			return true
		}
	}
	return false
}

// Coalesce OPDS checks for grouped deliveries. A busy scan may need more
// than one pass before the new title is visible.
func (a *App) checkDeliveries(target string) {
	grim := connector(target) == "grimmory"
	if !a.on(target) && !grim {
		return
	}
	a.job("confirm:"+target, func(ctx context.Context) {
		for _, delay := range []time.Duration{30 * time.Second, 2 * time.Minute} {
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
			if !a.on(target) && !grim {
				return
			}
			pending, err := a.one(ctx, "SELECT 1 FROM imports WHERE target=? AND status IN ('accepted','delivered') AND updated>=? LIMIT 1", target, now()-int64(10*time.Minute/time.Millisecond))
			if err != nil || pending == nil {
				return
			}
			if a.on(target) {
				_, _ = a.syncInventory(ctx, target)
			}
			if grim {
				a.confirmGrimmoryUploads(ctx, target)
			}
		}
	})
}
