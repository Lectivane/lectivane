package core

import (
	"context"
	"database/sql"
	"strings"
)

// Old profiles only have a qBittorrent category. Never repurpose that
// category as a label or use the label as a transfer identifier.
func torrentLabel(c M) string { return first(strings.TrimSpace(str(c, "tag")), "lectivane") }

// The torrent source and its reader permissions are independent of the client.
// Existing configurations and jobs without a client key belong to qBittorrent.
func torrentClient(c M) string { return first(str(c, "client"), "qbittorrent") }

func torrentOwner(r M) string {
	if strings.HasPrefix(str(r, "remote"), transmissionPrefix) {
		return "transmission"
	}
	return first(str(decode(r["options"]), "torrentClient"), "qbittorrent")
}

// Switching clients keeps the previous profile for tracking and later deliveries.
// Never reuse the other client's credentials, even when both URLs are identical.
func (a *App) torrentProfile(client string) M {
	for _, key := range []string{"torrent", "torrent_alt"} {
		if c := a.config(key); len(c) > 0 && torrentClient(c) == client {
			return c
		}
	}
	return M{"client": client}
}

func (a *App) transferConfig(r M) M {
	return a.access(context.Background(), number(r["user_id"])).clientFor(r)
}

func keepTorrentProfile(tx *sql.Tx, c M) error {
	_, err := tx.Exec(`INSERT INTO services(id,config)
        SELECT 'torrent_alt',config FROM services
        WHERE id='torrent' AND coalesce(json_extract(config,'$.client'),'qbittorrent') <> ?
        ON CONFLICT(id) DO UPDATE SET config=excluded.config`, torrentClient(c))
	return err
}

func (a *App) findTorrent(ctx context.Context, r M) (string, error) {
	p := a.access(ctx, number(r["user_id"]))
	if !p.matches(r) || !p.on("torrent") {
		return "", bad("Activez le client torrent dans Connexions.")
	}
	c := p.clientFor(r)
	if torrentClient(c) != "transmission" {
		return a.findQBTorrent(ctx, c, r)
	}
	remote := str(r, "remote")
	if remote == "" {
		return "", errNoTorrent
	}
	if !yes(c["enabled"]) {
		return "", bad("Vérifiez la configuration de Transmission.")
	}
	if _, err := a.transmissionStatus(ctx, c, remote); err != nil {
		return "", err
	}
	return remote, nil
}
