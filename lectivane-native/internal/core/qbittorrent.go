package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// qBittorrent 5.3 returns counters, including HTTP 202 for a URL whose
// metadata is still pending. Acceptance only starts polling, never delivery.
func checkTorrentResponse(raw []byte) error {
	switch strings.TrimSpace(string(raw)) {
	case "Ok.":
		return nil
	case "Fails.":
		return bad("Ajout refusé par qBittorrent. Vérifiez le lien, la catégorie et les doublons.")
	}
	var result struct {
		Success int      `json:"success_count"`
		Pending int      `json:"pending_count"`
		Failed  int      `json:"failure_count"`
		IDs     []string `json:"added_torrent_ids"`
		Added   any      `json:"added"`
	}
	if json.Unmarshal(raw, &result) == nil {
		if result.Failed > 0 {
			return bad("qBittorrent a signalé un échec lors de l’ajout. Consultez le journal du client.")
		}
		if result.Success > 0 || result.Pending > 0 || len(result.IDs) > 0 || result.Added == true || number(result.Added) > 0 || len(asList(result.Added)) > 0 {
			return nil
		}
	}
	return bad("Réponse d’ajout de qBittorrent non reconnue. Vérifiez le suivi avant tout nouvel envoi.")
}

var lectivaneTag = regexp.MustCompile(`^lectivane-[a-f0-9]{28}$`)
var errNoTorrent = conflict("Aucun transfert correspondant dans le client torrent.")

// The admin check uses only an existing, identified Lectivane torrent.
// It must not save settings or requeue anything.
func (a *App) lastCompletedTorrent(ctx context.Context, c M) (transfer, bool) {
	old := a.torrentProfile("qbittorrent")
	if !yes(old["enabled"]) || old["url"] != c["url"] || str(old, "category") != str(c, "category") {
		return transfer{}, false
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	r, err := a.one(ctx, requestSQL+` WHERE r.source='torrent' AND r.status IN ('failed','done') AND r.options IS NOT NULL AND coalesce(json_extract(r.options,'$.torrentClient'),'qbittorrent')='qbittorrent' ORDER BY r.updated DESC LIMIT 1`)
	if err != nil {
		return transfer{}, false
	}
	tag, err := a.findQBTorrent(ctx, c, r)
	if err != nil {
		return transfer{}, false
	}
	result, err := a.inspect(ctx, c, M{"source": "torrent"}, tag)
	result.media = str(r, "format")
	return result, err == nil && result.done && (result.torrentHash != "" || result.clientPath != "")
}

// Older clients lost the random tag after treating a successful 202 as a failure.
// Without a stored tag require a unique Lectivane job close to the failed attempt,
// in the configured category and matching the requested book.
func (a *App) findQBTorrent(ctx context.Context, c, r M) (string, error) {
	if !yes(c["enabled"]) {
		return "", bad("Activez la connexion à qBittorrent.")
	}
	endpoint := "torrents/info?"
	stored := str(r, "remote")
	if strings.HasPrefix(stored, qbWaiting) {
		return a.resolvePending(ctx, c, decode(r["options"]), stored)
	}
	if h := qbHash(stored); h != "" {
		rows, e := a.qbRows(ctx, c, "hashes="+h)
		if e != nil {
			return "", e
		}
		if len(rows) == 0 {
			return "", errNoTorrent
		}
		if len(rows) != 1 || !strings.EqualFold(str(rows[0], "hash"), h) {
			return "", conflict("Le torrent renvoyé ne correspond pas à cette demande.")
		}
		return stored, nil
	}
	if stored != "" {
		if !lectivaneTag.MatchString(stored) {
			return "", invalid
		}
		endpoint += "tag=" + url.QueryEscape(stored)
	} else {
		endpoint += "sort=added_on&reverse=true&limit=1000&category=" + url.QueryEscape(str(c, "category"))
	}
	data, err := a.qb(ctx, c, endpoint, nil)
	if err != nil {
		return "", err
	}
	var list []M
	if json.Unmarshal(data, &list) != nil || list == nil {
		return "", bad("Impossible de vérifier les transferts qBittorrent.")
	}
	book := decode(r["data"])
	title, author, _ := identifiedTitle(book, str(r, "format"))
	label := str(decode(r["options"]), "chosenLabel")
	if _, name, ok := strings.Cut(label, " · "); ok {
		label = name
	}
	var matched string
	for _, row := range list {
		if stored == "" {
			delta := number(row["added_on"]) - number(r["updated"])/1000
			if delta < -900 || delta > 120 || str(c, "category") != "" && c["category"] != row["category"] {
				continue
			}
			name := canonical(str(row, "name"))
			if name == "" {
				continue
			}
			_, authorOK := withoutAuthor(name, author)
			phrase := titleInLabel(name, title, book, str(r, "format"))
			if name != canonical(label) && (!authorOK || !hasWords(name, phrase)) {
				continue
			}
		}
		for raw := range strings.SplitSeq(str(row, "tags"), ",") {
			tag := strings.TrimSpace(raw)
			if !lectivaneTag.MatchString(tag) || stored != "" && stored != tag {
				continue
			}
			if matched != "" {
				return "", conflict("Plusieurs torrents correspondent. Vérifiez-les dans qBittorrent.")
			}
			matched = tag
		}
	}
	if matched == "" {
		return "", errNoTorrent
	}
	return matched, nil
}

func (a *App) resumeTorrent(ctx context.Context, r M) error {
	tag, err := a.findTorrent(ctx, r)
	if err != nil {
		return err
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		if err := allowTransfer(tx, r, M{"source": "torrent"}, false); err != nil {
			return err
		}
		res, err := tx.Exec(`UPDATE requests SET status='running',remote=?,updated=?,error=NULL WHERE id=? AND source='torrent' AND status='failed' AND updated=? AND NOT EXISTS(SELECT 1 FROM requests WHERE remote=? AND id<>? AND responsible=? AND resource_revision=?)`, tag, now(), r["id"], r["updated"], tag, r["id"], number(r["responsible"]), number(r["resource_revision"]))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return conflict("Demande modifiée ou torrent déjà associé à une autre demande.")
		}
		return nil
	})
}
