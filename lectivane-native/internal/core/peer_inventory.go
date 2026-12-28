package core

import (
	"context"
	"encoding/json"
	"net"
	"net/url"
	"strings"
	"time"
)

// A public address must use TLS. Allow local labs and private Docker networks.
func peerAddress(raw string) bool {
	u, err := webURL(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	ip := net.ParseIP(host)
	return u.Scheme == "https" || ip.IsLoopback() || ip.IsPrivate() || host == "localhost" || ip == nil && !strings.ContainsAny(host, ".:")
}

func peerMetadata(item peerBook, base string, files bool) (M, error) {
	if !peerRef.MatchString(item.Ref) || !among(item.Format, "book", "audio") || strings.TrimSpace(item.Fields["title"]) == "" {
		return nil, bad("Fiche Lectivane invalide.")
	}
	b := M{"id": "lectivane:" + item.Ref, "provider": "Lectivane", "formats": []string{item.Format}}
	for _, k := range peerFields {
		if v := limit(item.Fields[k], 2400); v != "" {
			b[k] = v
		}
	}
	if item.Format == "book" && among(item.Category, "manga", "bd", "book") {
		b["archiveShelf"] = item.Category
	}
	// URLs are always constructed locally. The peer cannot specify an asset host or path.
	if item.Cover {
		b["opdsCover"] = base + "cover/" + item.Ref
	}
	if files {
		if item.Ext == "zip" || !compatible(item.Format, item.Ext) || item.Size <= 0 {
			return nil, bad("Fichier Lectivane invalide.")
		}
		b["opdsFiles"] = []M{{"url": base + "file/" + item.Ref, "ext": item.Ext, "format": item.Format, "bytes": item.Size}}
	}
	return shape(b), nil
}

func (a *App) peerInventory(ctx context.Context, c M, test bool) ([]M, M, error) {
	if !peerAddress(str(c, "url")) || !peerKey.MatchString(str(c, "key")) {
		return nil, nil, invalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	base := str(c, "url") + peerPath
	var books []M
	var after, source string
	var files bool
	remaining := 64 << 20 // Aggregate limit across pages, after decompression.
	for page := range 1000 {
		var data peerPage
		body, _, err := request(ctx, a.client, base+"catalog?after="+url.QueryEscape(after), credentials(c), nil)
		if err != nil {
			return nil, nil, err
		}
		remaining -= len(body)
		if remaining < 0 {
			return nil, nil, bad("Catalogue Lectivane trop volumineux.")
		}
		if json.Unmarshal(body, &data) != nil {
			return nil, nil, bad("Réponse JSON invalide. Vérifiez l’adresse de l’API.")
		}
		if data.Source == digest("peer:"+a.instance) {
			return nil, nil, bad("Choisissez une autre instance de Lectivane.")
		}
		if page == 0 {
			source = data.Source
			files = data.Files
		}
		if !peerRef.MatchString(data.Source) || source != data.Source || files != data.Files || data.Items == nil || len(data.Items) > peerLimit {
			return nil, nil, bad("Catalogue Lectivane incomplet ou modifié. Relancez la synchronisation.")
		}
		previous := after
		for _, item := range data.Items {
			if item.Ref <= previous {
				return nil, nil, bad("Ordre du catalogue Lectivane invalide.")
			}
			b, err := peerMetadata(item, base, files)
			if err != nil {
				return nil, nil, err
			}
			books = append(books, b)
			previous = item.Ref
		}
		if data.Next != "" && (!peerRef.MatchString(data.Next) || data.Next <= after || data.Next < previous) {
			return nil, nil, bad("Pagination Lectivane invalide.")
		}
		if test || data.Next == "" {
			msg := "Connexion à Lectivane réussie · fiches uniquement."
			if files {
				msg = "Connexion à Lectivane réussie · fiches et fichiers."
			}
			return books, M{"message": msg}, nil
		}
		after = data.Next
	}
	return nil, nil, bad("Catalogue Lectivane trop volumineux.")
}
