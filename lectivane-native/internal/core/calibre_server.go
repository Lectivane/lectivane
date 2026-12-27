package core

import (
	"context"
	"encoding/hex"
	"encoding/xml"
	"net/url"
	"strings"
)

// The desktop Content server advertises its full book feeds under /opds.
// Calibre-Web instead has /opds/new and its own account and upload APIs.
// Match Calibre's Onewest / Otitle navigation keys, independent of UI locale.
// Keep any library selector supplied by the feed, never forward credentials
// to another origin or traverse author/tag branches.
func (a *App) calibreCatalogue(ctx context.Context, c M) (string, error) {
	root := str(c, "url") + "/opds"
	raw, _, err := request(ctx, a.client, root, credentials(c), nil)
	if err != nil {
		return "", err
	}
	var feed atomFeed
	if err := xml.Unmarshal(raw, &feed); err != nil {
		return "", bad("Catalogue OPDS attendu. Vérifiez le chemin et les identifiants.")
	}
	base, err := url.Parse(root)
	if err != nil {
		return "", invalid
	}
	prefix := base.Path + "/navcatalog/"
	var byTitle string
	for _, entry := range feed.Entries {
		for _, link := range entry.Links {
			href := sameOrigin(root, link.Href)
			if href == "" {
				continue
			}
			u, e := url.Parse(href)
			if e != nil || !strings.HasPrefix(u.Path, prefix) {
				continue
			}
			key, e := hex.DecodeString(strings.TrimPrefix(u.Path, prefix))
			if e != nil {
				continue
			}
			switch string(key) {
			case "Onewest":
				return href, nil
			case "Otitle":
				byTitle = href
			}
		}
	}
	if byTitle != "" {
		return byTitle, nil
	}
	return "", bad("Catalogue Calibre introuvable. Vérifiez que le serveur de contenu est démarré et que ce compte peut lire la bibliothèque.")
}
