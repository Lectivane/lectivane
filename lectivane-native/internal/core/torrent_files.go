package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Web API 5.3: downloadFile streams the actual file. export returns metadata.
var oldTorrentAPI = bad("La lecture directe nécessite qBittorrent 5.3 ou ultérieur. Mettez à jour le client ou choisissez le dossier partagé.")
var torrentHashRE = regexp.MustCompile(`(?i)^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

type torrentPart struct {
	Index    *int    `json:"index"`
	Name     string  `json:"name"`
	Size     int64   `json:"size"`
	Progress float64 `json:"progress"`
	Priority *int    `json:"priority"`
}

func preferTorrentFolder(c M, clientPath string) bool {
	switch str(c, "retrieval") {
	case "api":
		return false
	case "folder":
		return true
	}
	if os.Getenv("INCOMING_DIR") == "" {
		return false
	}
	return incomingPath(c, M{"client_path": clientPath}, "") != ""
}

func (a *App) torrentInventory(ctx context.Context, c M, hash string) ([]torrentPart, error) {
	if !torrentHashRE.MatchString(hash) {
		return nil, bad("Impossible d’identifier le torrent de cette demande. Vérifiez son étiquette dans qBittorrent.")
	}
	data, err := a.qb(ctx, c, "torrents/files?hash="+url.QueryEscape(hash), nil)
	if err != nil {
		return nil, err
	}
	var raw []torrentPart
	if json.Unmarshal(data, &raw) != nil || len(raw) == 0 {
		return nil, bad("Liste des fichiers qBittorrent indisponible.")
	}
	return raw, nil
}

func (a *App) torrentFiles(ctx context.Context, c M, hash, format string) ([]torrentPart, error) {
	raw, err := a.torrentInventory(ctx, c, hash)
	if err != nil {
		return nil, err
	}
	var parts []torrentPart
	seen := map[int]bool{}
	remaining := maxBytes()
	for _, p := range raw {
		if p.Priority != nil && *p.Priority == 0 {
			continue
		}
		ext := extension(p.Name)
		if !compatible(format, ext) {
			continue
		}
		if p.Index == nil || *p.Index < 0 || seen[*p.Index] || p.Size <= 0 || p.Progress != 1 {
			return nil, bad("Fichier qBittorrent incomplet ou non identifiable. Vérifiez le contenu du torrent.")
		}
		seen[*p.Index] = true
		if len(parts) > 0 && format == "book" {
			return nil, bad("Plusieurs livres dans ce torrent. Choisissez le fichier du tome dans Téléchargements.")
		}
		if p.Size > remaining || len(parts) >= 500 {
			return nil, bad("Le torrent dépasse la taille ou le nombre de fichiers autorisé.")
		}
		remaining -= p.Size
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return nil, bad("Aucun fichier compatible avec le format demandé dans le torrent terminé.")
	}
	if len(parts) > 1 {
		for _, p := range parts {
			if format != "audio" || extension(p.Name) != "mp3" || filepath.Dir(strings.ReplaceAll(p.Name, "\\", "/")) != filepath.Dir(strings.ReplaceAll(parts[0].Name, "\\", "/")) {
				return nil, bad("Plusieurs fichiers sont possibles. Sélectionnez uniquement le livre voulu dans qBittorrent avant de relancer la livraison.")
			}
		}
		sort.SliceStable(parts, func(i, j int) bool { return natural(parts[i].Name) < natural(parts[j].Name) })
	}
	return parts, nil
}

// The index always comes from the authenticated files list. Do not follow a
// redirect, accept a filename from the client or buffer the entire response.
func (a *App) readTorrentPart(ctx context.Context, c M, hash string, p torrentPart, out io.Writer) error {
	h, err := a.qbHeaders(ctx, c)
	if err != nil {
		return err
	}
	h["Accept-Encoding"] = "identity"
	if out == nil {
		h["Range"] = "bytes=0-7"
	}
	endpoint := str(c, "url") + "/api/v2/torrents/downloadFile?" + url.Values{"hash": {hash}, "file": {text(*p.Index)}}.Encode()
	client := &http.Client{Transport: a.client.Transport, Timeout: 30 * time.Minute, CheckRedirect: noRedirect}
	res, err := httpRequest(ctx, client, http.MethodGet, endpoint, h, nil)
	if err != nil {
		switch safeError(err) {
		case "HTTP 404", "HTTP 405":
			return oldTorrentAPI
		case "HTTP 401", "HTTP 403":
			return bad("Lecture du fichier refusée par qBittorrent. Vérifiez l’authentification et le proxy.")
		case "HTTP 409":
			return bad("Ce fichier n’est pas encore disponible dans qBittorrent.")
		}
		return err
	}
	defer res.Body.Close()
	media := strings.ToLower(strings.Split(res.Header.Get("Content-Type"), ";")[0])
	if among(media, "text/html", "application/json", "application/x-bittorrent") {
		return bad("qBittorrent a renvoyé une page ou des métadonnées à la place du fichier.")
	}
	if out == nil {
		// An HTTP proxy may ignore Range. Never consume a whole book to test access.
		if res.StatusCode != 200 && res.StatusCode != 206 {
			return invalid
		}
		head := make([]byte, min(int64(8), p.Size))
		if _, err := io.ReadFull(res.Body, head); err != nil {
			return bad("Lecture du fichier de test impossible.")
		}
		return validateFile(extension(p.Name), head)
	}
	if res.StatusCode != 200 || res.ContentLength >= 0 && res.ContentLength != p.Size {
		return bad("La taille du fichier ne correspond pas à celle annoncée par qBittorrent.")
	}
	n, err := io.Copy(out, io.LimitReader(res.Body, p.Size+1))
	if err != nil || n != p.Size {
		return bad("Lecture directe incomplète. Vérifiez le réseau et l’espace disponible avant de relancer la livraison.")
	}
	return nil
}

func (a *App) prepareTorrent(ctx context.Context, r M, tmp string) (*os.File, error) {
	c := a.transferConfig(r)
	if torrentClient(c) == "transmission" {
		return incoming(ctx, incomingPath(c, r, ""), str(r, "format"), tmp, c)
	}
	if preferTorrentFolder(c, str(r, "client_path")) {
		f, err := incoming(ctx, incomingPath(c, r, ""), str(r, "format"), tmp, c)
		if err == nil || c["retrieval"] == "folder" {
			return f, err
		}
	}
	if !yes(c["enabled"]) {
		return nil, bad("Activez qBittorrent pour lire le fichier directement.")
	}
	tag := str(r, "remote")
	if !qbTracked(tag) {
		return nil, bad("Cette demande ne possède pas d’identifiant qBittorrent vérifiable.")
	}
	state, err := a.inspect(ctx, c, M{"source": "torrent"}, tag)
	if err != nil {
		return nil, err
	}
	if !state.done {
		return nil, bad("Le transfert qBittorrent n’est pas terminé.")
	}
	parts, err := a.torrentFiles(ctx, c, state.torrentHash, str(r, "format"))
	if err != nil {
		return nil, err
	}
	// torrentFiles guarantees a single file or a set of MP3 tracks.
	if err := checkTorrentPayload(r, extension(parts[0].Name)); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(parts))
	for i, p := range parts {
		name := fmt.Sprintf("torrent-%05d.%s", i, extension(p.Name))
		f, err := os.OpenFile(filepath.Join(tmp, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		err = a.readTorrentPart(ctx, c, state.torrentHash, p, f)
		closeErr := f.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		names = append(names, name)
	}
	if len(names) == 1 {
		return os.Open(filepath.Join(tmp, names[0]))
	}
	root, err := os.OpenRoot(tmp)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return joinMP3(ctx, root, names, tmp)
}
