package core

import (
	"context"
	"database/sql"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

func libraryID(id string) bool               { return slices.Contains(defs.Libraries, connector(id)) }
func among(s string, choices ...string) bool { return slices.Contains(choices, s) }
func webURL(value string) (*url.URL, error) {
	u, e := url.Parse(value)
	if e != nil || u.Hostname() == "" || u.User != nil || !among(u.Scheme, "https", "http") || u.Fragment != "" {
		return nil, bad("Adresse HTTP(S) invalide ou contenant un identifiant.")
	}
	return u, nil
}
func baseURL(value string, auto bool) (string, error) {
	value = strings.TrimSpace(value)
	if auto && !strings.Contains(value, "://") {
		v, err := webURL("https://" + value)
		if err != nil {
			return "", err
		}
		host := strings.ToLower(v.Hostname())
		ip := net.ParseIP(host)
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".lan") {
			v.Scheme = "http"
		}
		value = v.String()
	}
	v, err := webURL(value)
	if err != nil || v.RawQuery != "" || v.ForceQuery {
		return "", bad("Indiquez une adresse HTTP(S) sans paramètres ni identifiants.")
	}
	return strings.TrimRight(v.String(), "/"), nil
}
func unchanged(m, n M, keys ...string) bool {
	for _, k := range keys {
		if str(m, k) != str(n, k) {
			return false
		}
	}
	return true
}
func secret(c, b, old M, k string, keys ...string) string {
	if v := str(b, k); v != "" {
		return v
	}
	if unchanged(c, old, keys...) {
		return str(old, k)
	}
	return ""
}

var opdsSuffix = regexp.MustCompile(`(?i)(?:/api/v1)?/opds(?:/(?:catalog|new))?$`)
var komgaSuffix = regexp.MustCompile(`(?i)/(?:api/v1|opds/v1\.2)$`)
var qbtKey = regexp.MustCompile(`^qbt_[A-Za-z0-9]{28}$`)
var ircField = regexp.MustCompile(`^[\w.-]+$`)

func (a *App) serviceConfig(id string, b M) (M, error) {
	key := id
	id = connector(id)
	def, ok := definitionsByID[id]
	if !ok {
		return nil, invalid
	}
	old := a.config(key)
	if id == "torrent" {
		client := torrentClient(b)
		if !among(client, "qbittorrent", "transmission") {
			return nil, invalid
		}
		old = a.torrentProfile(client)
	}
	on := yes(b["enabled"])
	c := M{"enabled": on}
	return validateService(key, id, b, old, def, on, c)
}
func validateService(key, id string, b, old, def M, on bool, c M) (M, error) {
	if id == "prowlarr" {
		c["distantResults"] = yes(old["distantResults"])
		if value, ok := b["distantResults"]; ok {
			flag, valid := value.(bool)
			if !valid {
				return nil, invalid
			}
			c["distantResults"] = flag
		}
	}
	for _, f := range asList(def["fields"]) {
		p := stringsOf(f)
		k := p[0]
		c[k] = limit(b[k], 500)
		if len(p) < 3 {
			continue
		}
		switch p[2] {
		case "password":
			delete(c, k)
		case "url":
			if str(c, k) != "" {
				v, e := baseURL(str(c, k), libraryID(id))
				if e != nil {
					return nil, e
				}
				c[k] = v
			}
		}
	}
	if libraryID(id) {
		c["onlyImported"] = yes(old["onlyImported"]) || (namedServer(key) || among(id, "jellyfin", "audiobookshelf")) && old["onlyImported"] == nil
		if value, provided := b["onlyImported"]; provided {
			if _, ok := value.(bool); !ok {
				return nil, invalid
			}
			c["onlyImported"] = yes(value)
		}
		c["allowLogin"] = yes(old["allowLogin"])
		if flag, ok := b["allowLogin"]; ok {
			c["allowLogin"] = yes(flag)
		}
		c["loginURL"] = str(old, "loginURL")
		if v, ok := b["loginURL"]; ok {
			c["loginURL"] = limit(v, 500)
			if str(c, "loginURL") != "" {
				base, err := baseURL(str(c, "loginURL"), true)
				if err != nil {
					return nil, err
				}
				c["loginURL"] = base
			}
		}
		if !supportsLogin(id) {
			c["allowLogin"] = false
		}
		if !on && yes(c["allowLogin"]) && yes(b["accountsOnly"]) {
			c["accountsOnly"] = true
		}
		if (on || yes(c["accountsOnly"])) && yes(c["allowLogin"]) && loginServer(c) == "" {
			return nil, bad("Pour vérifier les mots de passe des lecteurs, indiquez l’adresse HTTPS du site de la bibliothèque ou désactivez la connexion avec ce compte.")
		}
		c["shareFiles"] = yes(old["shareFiles"])
		if err := configureShelves(id, c, old, b); err != nil {
			return nil, err
		}
		if among(id, "grimmory", "bookorbit", "komga", "kavita", "jellyfin") {
			c["detectShelves"] = old["detectShelves"] != false
			if v, ok := b["detectShelves"]; ok {
				c["detectShelves"] = yes(v)
			}
		}
		if v, ok := b["shareFiles"]; ok {
			c["shareFiles"] = yes(v)
		}
	}
	if id == "hardcover" {
		c["series"] = old["series"] != false
		if v, ok := b["series"]; ok {
			c["series"] = yes(v)
		}
	}
	if id == "jellyfin" {
		c["assetAuth"] = id
		if k := str(c, "libraryId"); k != "" && jellyKey(k) == "" {
			return nil, invalid
		}
	} else if id == "audiobookshelf" {
		c["assetAuth"] = id
		c["url"] = strings.TrimSuffix(str(c, "url"), "/api")
		if k := str(c, "libraryId"); k != "" && !komgaKey.MatchString(k) {
			return nil, invalid
		}
	} else if id == "komga" {
		c["url"] = komgaSuffix.ReplaceAllString(str(c, "url"), "")
	} else if libraryID(id) && id != "opds" {
		c["url"] = opdsSuffix.ReplaceAllString(str(c, "url"), "")
	}
	if id == "calibreserver" && on && str(c, "username") != "" && !strings.HasPrefix(str(c, "url"), "https://") {
		return nil, bad("Utilisez HTTPS pour transmettre les identifiants du serveur de contenu Calibre.")
	}
	for _, f := range asList(def["fields"]) {
		p := stringsOf(f)
		k := p[0]
		if len(p) > 2 && p[2] == "password" {
			c[k] = secret(c, b, old, k, "url", "username")
		}
		if on && among(k, "url", "key", "host", "channel", "bot") && str(c, k) == "" {
			return nil, bad(p[1] + " requis pour ce serveur.")
		}
	}
	if id == "lectivane" {
		if str(c, "url") != "" && !peerAddress(str(c, "url")) {
			return nil, bad("Utilisez HTTPS pour joindre une instance Lectivane publique.")
		}
		if (on || str(c, "key") != "") && !peerKey.MatchString(str(c, "key")) {
			return nil, bad("Utilisez la clé de partage créée sur l’autre instance Lectivane.")
		}
	}
	if id == "torrent" {
		c["client"] = torrentClient(b)
		c["tag"] = torrentLabel(old)
		if supplied, ok := b["tag"]; ok {
			raw, ok := supplied.(string)
			if !ok || len([]rune(raw)) > 64 || strings.Contains(raw, ",") || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
				return nil, bad("Saisissez une seule étiquette de 64 caractères maximum, sans virgule.")
			}
			c["tag"] = torrentLabel(b)
		}
		if c["client"] == "transmission" {
			delete(c, "category")
			delete(c, "token")
			c["retrieval"] = "folder"
			mode := str(b, "auth")
			if mode == "" {
				mode = "none"
				if str(c, "username") != "" {
					mode = "password"
				}
			}
			switch mode {
			case "none":
				c["username"], c["password"] = "", ""
			case "password":
				if strings.Contains(str(c, "username"), ":") || on && (str(c, "username") == "" || str(c, "password") == "") {
					return nil, bad("Identifiant et mot de passe Transmission requis.")
				}
			default:
				return nil, invalid
			}
			c["auth"] = mode
			return c, nil
		}
		retrieval := first(str(b, "retrieval"), str(old, "retrieval"), "auto")
		if !among(retrieval, "auto", "api", "folder") {
			return nil, invalid
		}
		c["retrieval"] = retrieval
		mode := str(b, "auth")
		if mode == "" {
			switch {
			case str(b, "token") != "":
				mode = "token"
			case str(b, "username") != "":
				mode = "password"
			default:
				mode = first(str(old, "auth"), "none")
			}
		}
		if !among(mode, "token", "password", "none") {
			return nil, invalid
		}
		c["auth"] = mode
		if mode != "password" {
			c["username"] = ""
			c["password"] = ""
		} else if on && (str(c, "username") == "" || str(c, "password") == "") {
			return nil, bad("Identifiants qBittorrent requis.")
		}
		if mode != "token" {
			c["token"] = ""
		} else {
			v := strings.TrimSpace(str(c, "token"))
			if strings.HasPrefix(strings.ToLower(v), "bearer ") {
				v = strings.TrimSpace(v[7:])
			}
			if (v != "" || on) && !qbtKey.MatchString(v) {
				return nil, bad("Copiez la clé API qbt_ complète de 32 caractères.")
			}
			c["token"] = v
		}
	}
	if id == "irc" && on && (!ircField.MatchString(str(c, "host")) || !strings.HasPrefix(str(c, "channel"), "#") || !ircField.MatchString(strings.TrimPrefix(str(c, "channel"), "#")) || !regexp.MustCompile(`^[\w\[\]{}|.-]+$`).MatchString(str(c, "bot")) || str(c, "port") != "" && (number(c["port"]) < 1 || number(c["port"]) > 65535)) {
		return nil, bad("Paramètres IRC invalides.")
	}
	if lid := str(c, "libraryId"); lid != "" && (id == "komga" && !komgaKey.MatchString(lid) || id == "kavita" && !numeric.MatchString(lid)) {
		return nil, bad("Identifiant de bibliothèque invalide.")
	}
	if id == "jellyfin" && on && (str(c, "username") == "" || str(c, "password") == "") {
		return nil, bad("Utilisez un compte Jellyfin dédié au catalogue.")
	}
	if libraryID(id) && on && (strings.Contains(str(c, "username"), ":") || (str(c, "username") == "") != (str(c, "password") == "")) {
		return nil, bad("Renseignez le compte OPDS et son mot de passe pour ce serveur.")
	}
	if namedServer(key) {
		c["serverLabel"] = b["serverLabel"]
		c["askFiles"] = on && !yes(c["shareFiles"]) && yes(b["askFiles"])
		c["shareMail"] = (yes(c["shareFiles"]) || yes(c["askFiles"])) && yes(b["shareMail"])
	}
	return c, nil
}
func (a *App) service(ctx context.Context, id string, b M) error {
	c, e := a.serviceConfig(id, b)
	if e != nil {
		return e
	}
	old := a.config(id)
	var interval any
	if value, ok := b["syncMinutes"]; libraryID(id) && ok {
		interval, e = syncMinutes(value)
		if e != nil {
			return e
		}
	}
	e = a.write(ctx, func(tx *sql.Tx) error {
		if libraryID(id) && !namedServer(id) && str(c, "url") != "" && a.ownerID.Load() != 0 {
			var used bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM community_servers WHERE retired=0 AND lower(url)=lower(?))", c["url"]).Scan(&used); err != nil {
				return err
			}
			if used {
				return conflict("Cette adresse est déjà utilisée dans Communauté.")
			}
		}
		if id == "torrent" {
			if err := keepTorrentProfile(tx, c); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`INSERT INTO services(id,config,sync_minutes) VALUES(?,?,coalesce(?,?))
			ON CONFLICT(id) DO UPDATE SET config=excluded.config, sync_minutes=coalesce(?,services.sync_minutes)`,
			id, encoded(c), interval, a.cfg.Defaults.initialSyncMinutes(), interval); err != nil {
			return err
		}
		if namedServer(id) && !yes(c["askFiles"]) {
			if _, err := tx.Exec("DELETE FROM community_file_requests WHERE origin=?", id); err != nil {
				return err
			}
		}
		if libraryID(id) && (!libraryProvider(id, c) || loginServer(c) != loginServer(old)) {
			if _, err := tx.Exec("DELETE FROM sessions WHERE user_id IN (SELECT user_id FROM library_accounts WHERE provider=?)", id); err != nil {
				return err
			}
		}
		if libraryID(id) && (!enabled(c, id) || !unchanged(c, old, "url", "username", "key", "libraryId")) {
			if _, err := tx.Exec("UPDATE imports SET status='failed',updated=?,error='Connexion modifiée. Vérifiez la destination avant de relancer.' WHERE target=? AND status='deferred'", now(), id); err != nil {
				return err
			}
			if _, err := tx.Exec("UPDATE services SET synced=NULL,problem=NULL,sync_failed=NULL WHERE id=?", id); err != nil {
				return err
			}
			if _, err := tx.Exec("DELETE FROM native_sync WHERE id=?", id); err != nil {
				return err
			}
			_, err := tx.Exec("DELETE FROM library WHERE origin=?", id)
			return err
		}
		return nil
	})
	if e == nil && libraryID(id) {
		if enabled(c, id) && yes(b["syncNow"]) && (interval == nil || encoded(old) != encoded(c)) {
			a.scheduleSync(id)
		}
		a.replanSync()
	}
	if e == nil && enabled(c, id) {
		if among(id, "applebooks", "openlibrary", "hardcover") && !a.cfg.Offline {
			a.refresh(false)
		}
	}
	return e
}
func validApprovals(rules M) bool {
	for _, k := range []string{"book", "audio", "manga", "bd"} {
		if !among(permission(rules, k), "auto", "request", "deny") {
			return false
		}
	}
	return true
}

func (a *App) savePolicy(ctx context.Context, id int64, b M) error {
	return a.write(ctx, func(tx *sql.Tx) error { return a.savePolicyTx(tx, id, b, false) })
}
func (a *App) savePolicyTx(tx *sql.Tx, id int64, b M, partial bool) error {
	var raw string
	var daily int64
	if err := tx.QueryRow("SELECT rules,daily FROM policies WHERE user_id=?", id).Scan(&raw, &daily); err != nil && err != sql.ErrNoRows {
		return err
	}
	prev := decode(raw)
	rules := combine(M{"language": "fr", "delivery": "all"}, prev)
	if err := updateSharedRules(rules, b); err != nil {
		return err
	}
	var d any = daily
	// Older accounts inherited both illustrated categories from book. Keep
	// their effective permissions when only the book rule is being changed.
	if partial && str(b, "book") != "" && str(b, "book") != permission(prev, "book") {
		for _, k := range []string{"manga", "bd"} {
			rules[k] = permission(prev, k)
		}
	}
	if value, provided := b["shelf"]; provided {
		if _, ok := value.(bool); !ok {
			return invalid
		}
		rules["shelf"] = value
	}
	if b["daily"] != nil {
		d = b["daily"]
	}
	if text(d) != text(number(d)) || number(d) < 0 || number(d) > 500 {
		return bad("Limite quotidienne invalide.")
	}
	for _, f := range []string{"language", "delivery", "book", "audio"} {
		rules[f] = first(str(b, f), str(rules, f), "request")
	}
	if value, ok := b["distantResults"]; ok {
		if !among(text(value), "inherit", "allow", "confirm", "deny") {
			return invalid
		}
		rules["distantResults"] = text(value)
	}
	for _, k := range []string{"manga", "bd"} {
		if value, provided := b[k]; provided {
			if !among(text(value), "request", "auto", "deny") {
				return invalid
			}
			rules[k] = text(value)
		}
	}
	if !among(str(rules, "language"), "fr", "en", "de", "es", "it", "pt", "nl", "any") {
		return invalid
	}
	dest := str(rules, "delivery")
	if !among(dest, "all", "none") && !slices.Contains(defs.Targets, dest) {
		if !namedServer(dest) || a.ownerID.Load() == 0 {
			return invalid
		}
		if dest != str(prev, "delivery") {
			var found bool
			if e := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM community_servers WHERE id=? AND approved=1 AND retired=0 AND receive=1)", dest).Scan(&found); e != nil || !found {
				return invalid
			}
		}
	}
	if !validApprovals(rules) {
		return invalid
	}
	for k := range defs.SourceNames {
		v := first(str(b, k), str(rules, k), "request")
		if !among(v, "direct", "request", "deny") {
			return invalid
		}
		rules[k] = v
	}
	if rules["torrent"] == "deny" {
		if _, err := tx.Exec("DELETE FROM reader_automation WHERE user_id=?", id); err != nil {
			return err
		}
	}
	_, err := tx.Exec("INSERT OR REPLACE INTO policies(user_id,rules,daily) VALUES(?,?,?)", id, encoded(rules), number(d))
	return err
}
func (a *App) localProof(ctx context.Context, u user, value string) error {
	if u.ID == 0 || u.Proxy || u.OIDC != 0 || u.Managed != nil && *u.Managed == 1 {
		return forbidden
	}
	var pw string
	if a.db.QueryRowContext(ctx, "SELECT password FROM users WHERE id=?", u.ID).Scan(&pw) != nil || !verify(value, pw) {
		return fail{403, "Mot de passe actuel incorrect."}
	}
	return nil
}
func (a *App) editAccount(ctx context.Context, u user, id int64, b M, own bool, t string) error {
	if own {
		if e := a.localProof(ctx, u, str(b, "current")); e != nil {
			return e
		}
	} else if u.Admin != 1 || id == u.ID {
		return forbidden
	}
	var hash string
	if own || str(b, "password") != "" {
		var e error
		hash, e = password(str(b, "password"), random())
		if e != nil {
			return e
		}
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		var managed bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM oidc_identities WHERE user_id=?1 AND managed=1) OR EXISTS(SELECT 1 FROM library_accounts WHERE user_id=?1)", id).Scan(&managed); err != nil {
			return err
		}
		if hash != "" {
			if !own && protectedManager(tx, id) {
				return forbidden
			}
			if managed {
				return bad("Ce mot de passe est géré par le fournisseur de connexion.")
			}
			if _, err := tx.Exec("UPDATE users SET password=? WHERE id=?", hash, id); err != nil {
				return err
			}
		}
		if own {
			_, err := tx.Exec("DELETE FROM sessions WHERE user_id=? AND token<>?", id, t)
			return err
		}
		if v, ok := b["enabled"].(bool); ok {
			return a.setEnabledTx(tx, u, id, v)
		}
		_, err := tx.Exec("DELETE FROM sessions WHERE user_id=?", id)
		return err
	})
}

func (a *App) setEnabledTx(tx *sql.Tx, u user, id int64, v bool) error {
	if !v {
		if _, err := tx.Exec("DELETE FROM sessions WHERE user_id IN(SELECT l.user_id FROM library_accounts l JOIN community_servers s ON s.id=l.provider WHERE s.manager=?)", id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("UPDATE users SET enabled=? WHERE id=?", v, id); err != nil {
		return err
	}
	if a.ownerID.Load() != 0 {
		if _, err := tx.Exec("DELETE FROM password_resets WHERE user_id=?", id); err != nil {
			return err
		}
		action := "Compte suspendu"
		if v {
			action = "Compte activé ou mis à jour"
		}
		if err := logEvent(tx, u.ID, action, text(id)); err != nil {
			return err
		}
	}
	_, err := tx.Exec("DELETE FROM sessions WHERE user_id=?", id)
	return err
}
