package core

import (
	"context"
	"database/sql"
	"os"
	"time"
)

// Only the requester's binding can select a download service. Library and
// bibliographic connectors live outside this scope. Never clone the App locks.
type downloadScope struct {
	*App
	manager, revision     int64
	indexer, clientConfig M
	active, requestOnly   bool
	grant                 string
	mayDelegate           bool
}

type accessReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func loadAccess(ctx context.Context, db accessReader, uid int64) downloadScope {
	var p downloadScope
	var indexer, client string
	err := db.QueryRowContext(ctx, `SELECT a.responsible,coalesce(m.revision,0),coalesce(m.prowlarr,'{}'),
 coalesce(m.torrent,'{}'),a.responsible=0 OR coalesce(m.state='active',false),
 a.owner IS NOT NULL AND a.uid<>a.owner AND a.uid<>a.responsible,coalesce(x.grant_key,''),coalesce(m.reader_auto,0)
 FROM acquisition_access a LEFT JOIN manager_resources m ON m.manager=a.responsible
 LEFT JOIN reader_automation x ON x.user_id=a.uid AND x.manager=m.manager AND x.revision=m.revision AND m.reader_auto=1 AND m.state='active'
 WHERE a.uid=?`, uid).Scan(&p.manager, &p.revision, &indexer, &client, &p.active, &p.requestOnly, &p.grant, &p.mayDelegate)
	if err != nil {
		return downloadScope{manager: -1, requestOnly: true}
	}
	if p.manager > 0 && p.active {
		p.indexer, p.clientConfig = decode(indexer), decode(client)
		p.clientConfig["incomingEnv"] = incomingEnv(p.manager)
	}
	return p
}
func incomingEnv(id int64) string { return "LECTIVANE_MANAGER_" + text(id) + "_INCOMING_DIR" }
func (a *App) access(ctx context.Context, uid int64) downloadScope {
	if a.ownerID.Load() == 0 {
		return downloadScope{App: a, active: true}
	}
	p := loadAccess(ctx, a.db, uid)
	p.App = a
	return p
}
func (p downloadScope) matches(r M) bool {
	return p.active && (r["responsible"] == nil || p.manager == number(r["responsible"]) && p.revision == number(r["resource_revision"]))
}
func (p downloadScope) config(key string) M {
	if p.manager == 0 {
		return p.App.config(key)
	}
	switch key {
	case "prowlarr":
		return p.indexer
	case "torrent":
		return p.clientConfig
	}
	return nil
}
func (p downloadScope) on(key string) bool {
	if !p.active {
		return false
	}
	if p.manager == 0 {
		return p.App.on(key)
	}
	return (key == "prowlarr" || key == "torrent") && yes(p.config(key)["enabled"])
}
func (p downloadScope) key() string {
	if p.manager == 0 {
		return ""
	}
	return text(p.manager) + "/" + text(p.revision)
}

var staleRoute = conflict("La prise en charge a changé. Relancez la recherche avec le responsable actuel.")

func (p downloadScope) sourceOptions(data M, proposal bool) (M, error) {
	if !p.active || str(data, "binding") != p.key() || p.manager != 0 && str(data, "source") != "torrent" {
		return nil, staleRoute
	}
	o, err := p.parseOptions(data, proposal)
	if err != nil {
		return nil, err
	}
	if p.manager != 0 {
		o["binding"] = p.key()
		o["size"] = max(0, number(data["size"]))
	}
	if o["source"] == "torrent" {
		c := p.config("torrent")
		if str(c, "url") != "" {
			key := clientIdentity(c)
			if old := str(data, "clientKey"); old != "" && old != key {
				return nil, staleRoute
			}
			o["clientKey"] = key
		}
	}
	return o, nil
}
func clientIdentity(c M) string {
	return digest(torrentClient(c) + "|" + str(c, "url") + "|" + str(c, "username"))
}
func (p downloadScope) clientFor(r M) M {
	if !p.matches(r) {
		return M{"incomingEnv": "disabled", "retrieval": "api", "enabled": false}
	}
	if p.manager > 0 {
		return p.clientConfig
	}
	if r["source"] == "torrent" && r["status"] != "queued" {
		c := p.torrentProfile(torrentOwner(r))
		if key := str(decode(r["options"]), "clientKey"); key != "" && key != clientIdentity(c) {
			return M{"enabled": false, "incomingEnv": "disabled", "retrieval": "api"}
		}
		return c
	}
	return p.config(str(r, "source"))
}
func claimTorrent(tx *sql.Tx, r M) (M, error) {
	p := loadAccess(context.Background(), tx, number(r["user_id"]))
	if !p.matches(r) {
		return nil, staleRoute
	}
	c := p.clientConfig
	if p.manager == 0 {
		var raw string
		if e := tx.QueryRow("SELECT config FROM services WHERE id='torrent'").Scan(&raw); e != nil {
			return nil, e
		}
		c = decode(raw)
	}
	if !yes(c["enabled"]) {
		return nil, bad("Activez le client torrent dans Connexions.")
	}
	if p.manager > 0 && c["retrieval"] == "folder" && os.Getenv(incomingEnv(p.manager)) == "" {
		return nil, bad("Le dossier de réception dédié reste à monter.")
	}
	return c, nil
}

// Reserve the announced size until the real file size is known.
const chargedBytes = `CASE WHEN status='done' THEN coalesce(bytes,0) ELSE max(coalesce(bytes,0),coalesce(json_extract(options,'$.size'),0),0) END`

func limits(tx *sql.Tx, p downloadScope, r M, size int64, creating bool) error {
	if p.manager <= 0 {
		return nil
	}
	var capCount, capMB, readerMB, count, used, personal int64
	if err := tx.QueryRow(`SELECT min(daily,max_daily),min(volume_mb,max_mb),reader_mb FROM manager_resources WHERE manager=?`, p.manager).Scan(&capCount, &capMB, &readerMB); err != nil {
		if err == sql.ErrNoRows && !p.active {
			return nil
		}
		return err
	}
	if err := tx.QueryRow(`SELECT count(*),coalesce(sum(`+chargedBytes+`),0),coalesce(sum(`+chargedBytes+`) FILTER (WHERE user_id=?),0)
 FROM requests WHERE responsible=? AND created>? AND id<>? AND status NOT IN('cancelled','rejected')`, r["user_id"], p.manager, time.Now().Add(-24*time.Hour).UnixMilli(), number(r["id"])).Scan(&count, &used, &personal); err != nil {
		return err
	}
	if size > 0 && size > (readerMB<<20)-personal {
		return fail{429, "Limite de téléchargement du lecteur atteinte sur 24 h."}
	}
	if creating && count >= capCount || size > 0 && size > (capMB<<20)-used {
		return fail{429, "Limite de téléchargement du responsable atteinte sur 24 h."}
	}
	return nil
}
func (p downloadScope) allowSearch(uid int64) bool {
	if p.manager <= 0 {
		return p.active
	}
	p.lock.Lock()
	defer p.lock.Unlock()
	if p.searchWindows == nil {
		p.searchWindows = map[string][]int64{}
	}
	cut := now() - 60000
	reader, group := "r"+text(uid), "g"+text(p.manager)
	for key, window := range p.searchWindows {
		for len(window) > 0 && window[0] <= cut {
			window = window[1:]
		}
		if len(window) == 0 {
			delete(p.searchWindows, key)
		} else {
			p.searchWindows[key] = window
		}
	}
	if len(p.searchWindows[reader]) >= 10 || len(p.searchWindows[group]) >= 30 {
		return false
	}
	for _, key := range []string{reader, group} {
		p.searchWindows[key] = append(p.searchWindows[key], now())
	}
	return true
}
