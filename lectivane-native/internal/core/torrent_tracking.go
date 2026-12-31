package core

import (
	"context"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"
)

const qbPrefix = "qbittorrent:"
const qbWaiting = "qb-pending:"

func qbHash(remote string) string {
	h, ok := strings.CutPrefix(remote, qbPrefix)
	if !ok || !torrentHashRE.MatchString(h) {
		return ""
	}
	return strings.ToLower(h)
}
func qbTracked(remote string) bool { return qbHash(remote) != "" || lectivaneTag.MatchString(remote) }

func magnetID(link string) string {
	v1, v2 := magnetHashes(link)
	// qBittorrent uses libtorrent’s 20-byte torrent ID, preferring v2 for hybrids.
	if v2 != "" {
		return v2[:40]
	}
	return v1
}

func magnetHashes(link string) (v1, v2 string) {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "magnet" {
		return "", ""
	}
	for _, xt := range u.Query()["xt"] {
		xt = strings.ToLower(xt)
		if h, ok := strings.CutPrefix(xt, "urn:btih:"); ok {
			if len(h) == 40 && torrentHashRE.MatchString(h) {
				v1 = h
			}
			if len(h) == 32 {
				if raw, err := base32.StdEncoding.DecodeString(strings.ToUpper(h)); err == nil {
					v1 = hex.EncodeToString(raw)
				}
			}
		}
		if h, ok := strings.CutPrefix(xt, "urn:btmh:1220"); ok && len(h) == 64 && torrentHashRE.MatchString(h) {
			v2 = h
		}
	}
	return v1, v2
}

// Have the client resolve HTTP sources in its own network. Recent versions
// reuse this metadata on add. No tracker URL is fetched by Lectivane.
func (call qbCall) metadataID(ctx context.Context, link string) (string, error) {
	if magnet.MatchString(link) {
		return magnetID(link), nil
	}
	for attempt := range 10 {
		data, e := call("torrents/fetchMetadata", M{"source": url.PathEscape(link)})
		if e != nil {
			if among(safeError(e), "HTTP 404", "HTTP 405") {
				return "", nil
			}
			return "", e
		}
		var meta M
		if json.Unmarshal(data, &meta) != nil || meta == nil {
			return "", nil
		}
		for _, k := range []string{"hash", "torrent_id", "infohash_v2", "infohash_v1"} {
			if h := str(meta, k); torrentHashRE.MatchString(h) && strings.Trim(h, "0") != "" {
				if k == "infohash_v2" {
					h = h[:40]
				}
				return strings.ToLower(h), nil
			}
		}
		if len(meta) > 0 {
			return "", nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Duration(min(1000, 250*(attempt+1))) * time.Millisecond):
		}
	}
	return "", bad("qBittorrent n’a pas encore reçu les métadonnées. Réessayez dans quelques instants.")
}

func (a *App) qbRows(ctx context.Context, c M, filter string) ([]M, error) {
	call, err := a.qbSession(ctx, c)
	if err != nil {
		return nil, err
	}
	return call.rows(filter)
}
func (call qbCall) rows(filter string) ([]M, error) {
	raw, err := call("torrents/info?"+filter, nil)
	if err != nil {
		return nil, err
	}
	var rows []M
	if json.Unmarshal(raw, &rows) != nil || rows == nil {
		return nil, bad("Impossible de vérifier les transferts qBittorrent.")
	}
	return rows, nil
}
func hasTorrentTag(row M, want string) bool {
	for v := range strings.SplitSeq(str(row, "tags"), ",") {
		if strings.TrimSpace(v) == want {
			return true
		}
	}
	return false
}

// Older Web APIs only return "Ok." for a URL. Persist the pre-add snapshot
// so a restart or a second transfer with the same tag cannot select an old
// file. Only a new, unambiguous exact release match may become a binding.
type qbPending struct {
	Since         int64
	Tag, Category string
	Previous      []string
}

func (p qbPending) filter() string {
	q := url.Values{"tag": {p.Tag}, "sort": {"added_on"}, "reverse": {"true"}, "limit": {"100"}}
	if p.Category != "" {
		q.Set("category", p.Category)
	}
	return q.Encode()
}
func (a *App) resolvePending(ctx context.Context, c, o M, remote string) (string, error) {
	var p qbPending
	if json.Unmarshal([]byte(strings.TrimPrefix(remote, qbWaiting)), &p) != nil || p.Since <= 0 || p.Tag == "" {
		return "", invalid
	}
	rows, e := a.qbRows(ctx, c, p.filter())
	if e != nil {
		return "", e
	}
	title := str(o, "releaseTitle")
	if title == "" {
		title = str(o, "chosenLabel")
		if _, suffix, ok := strings.Cut(title, " · "); ok {
			title = suffix
		}
	}
	title = canonical(title)
	// On older clients an indexer ID can identify a renamed release, but
	// only among new torrents in the snapshot window, never on its own.
	expected := str(o, "infoHash")
	var found string
	for _, r := range rows {
		h := strings.ToLower(str(r, "hash"))
		t := number(r["added_on"])
		if !torrentHashRE.MatchString(h) || slices.Contains(p.Previous, h) || !hasTorrentTag(r, p.Tag) ||
			p.Category != "" && str(r, "category") != p.Category || t < p.Since-5 || t > p.Since+120 {
			continue
		}
		if expected != "" {
			if !strings.EqualFold(expected, h) && !strings.EqualFold(expected, str(r, "infohash_v1")) && !strings.EqualFold(expected, str(r, "infohash_v2")) {
				continue
			}
		} else if title == "" || canonical(str(r, "name")) != title {
			continue
		}
		if found != "" {
			return "", conflict("Plusieurs torrents correspondent. Vérifiez-les dans qBittorrent.")
		}
		found = qbPrefix + h
	}
	if found == "" {
		return "", errNoTorrent
	}
	return found, nil
}

func (a *App) addQB(ctx context.Context, c, o M) (string, error) {
	link := str(o, "url")
	if link == "" || strings.ContainsAny(link, "\r\n") {
		return "", invalid
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	unlock, err := a.qbAdds.lock(ctx, str(c, "url"))
	if err != nil {
		return "", err
	}
	defer unlock()
	call, err := a.qbSession(ctx, c)
	if err != nil {
		return "", err
	}
	h, err := call.metadataID(ctx, link)
	if err != nil {
		return "", err
	}
	p := qbPending{Tag: torrentLabel(c), Category: str(c, "category")}
	filter := p.filter()
	if h != "" {
		filter = "hashes=" + h
	}
	rows, err := call.rows(filter)
	if err != nil {
		return "", err
	}
	if h != "" && len(rows) > 0 {
		return "", conflict("Ce torrent existe déjà dans qBittorrent. Vérifiez le transfert existant avant de choisir une autre source.")
	}
	if len(rows) > 100 {
		return "", bad("Impossible de vérifier les transferts qBittorrent.")
	}
	for _, row := range rows {
		if id := str(row, "hash"); torrentHashRE.MatchString(id) {
			p.Previous = append(p.Previous, strings.ToLower(id))
		}
	}
	p.Since = now() / 1000
	data, e := call("torrents/add", M{"urls": link, "tags": p.Tag, "category": p.Category})
	if e != nil {
		switch safeError(e) {
		case "HTTP 409":
			return "", conflict("qBittorrent signale un conflit. Vérifiez si ce torrent est déjà présent.")
		case "HTTP 415":
			return "", bad("Fichier torrent non valide. Essayez une autre source.")
		case "HTTP 400":
			return "", bad("qBittorrent a rejeté le lien ou les paramètres d’ajout.")
		}
		return "", e
	}
	if err = checkTorrentResponse(data); err != nil {
		return "", err
	}
	var result struct {
		IDs []string `json:"added_torrent_ids"`
	}
	if json.Unmarshal(data, &result) == nil && len(result.IDs) > 0 {
		v := strings.ToLower(result.IDs[0])
		if len(result.IDs) != 1 || !torrentHashRE.MatchString(v) || slices.Contains(p.Previous, v) || h != "" && h != v {
			return "", conflict("Identifiant de transfert qBittorrent inattendu. Vérifiez le client avant de réessayer.")
		}
		h = v
	}
	if h != "" {
		return qbPrefix + h, nil
	}
	return qbWaiting + encoded(p), nil
}
