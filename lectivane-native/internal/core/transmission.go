package core

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
)

const transmissionPrefix = "transmission:"
const transmissionSessionHeader = "X-Transmission-Session-Id"

// Keep only the most recent RPC session. The CSRF header is bound to the exact
// endpoint. Authentication is reconstructed from the selected profile on every call.
type transmissionSession struct {
	mu   sync.Mutex
	peer transmissionPeer
}
type transmissionPeer struct {
	endpoint, session string
	legacy            bool
}

func transmissionURL(base string) string {
	base = strings.TrimRight(base, "/")
	if strings.HasSuffix(base, "/rpc") {
		return base
	}
	base = strings.TrimSuffix(base, "/transmission/web")
	return strings.TrimSuffix(base, "/transmission") + "/transmission/rpc"
}

func (a *App) transmissionRPC(ctx context.Context, c M, p *transmissionPeer, method string, params M) (M, error) {
	body := encoded(M{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if p.legacy {
		body = encoded(M{"method": strings.ReplaceAll(method, "_", "-"), "arguments": params})
	}
	for range 2 {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, strings.NewReader(body))
		if err != nil {
			return nil, invalid
		}
		req.Header.Set("Content-Type", "application/json")
		if c["auth"] == "password" {
			req.SetBasicAuth(str(c, "username"), str(c, "password"))
		}
		if p.session != "" {
			req.Header.Set(transmissionSessionHeader, p.session)
		}
		res, err := a.client.Do(req)
		if err != nil {
			return nil, connectionFailure(err)
		}
		if res.StatusCode != http.StatusOK {
			_ = res.Body.Close()
			switch res.StatusCode {
			case http.StatusConflict:
				// The only safe retry for torrent_add is an explicit CSRF rejection.
				id := res.Header.Get(transmissionSessionHeader)
				if id != "" && len(id) <= 512 && id != p.session {
					p.session = id
					continue
				}
				return nil, bad("Transmission refuse la session. Vérifiez que le proxy transmet l’en-tête X-Transmission-Session-Id.")
			case http.StatusUnauthorized:
				return nil, bad("Identifiant ou mot de passe refusé par Transmission.")
			case http.StatusForbidden, http.StatusMisdirectedRequest:
				return nil, bad("Transmission refuse l’accès. Vérifiez les adresses et les noms d’hôtes autorisés pour le RPC.")
			default:
				return nil, bad("Interface RPC de Transmission inaccessible. Vérifiez l’adresse et le port.")
			}
		}
		raw, err := readLimited(res.Body, 1<<20)
		_ = res.Body.Close()
		if err != nil {
			return nil, err
		}
		var response M
		if json.Unmarshal(raw, &response) != nil || response == nil {
			return nil, bad("Réponse Transmission illisible. Indiquez l’adresse du serveur ou de son interface RPC.")
		}
		if p.legacy {
			if args, ok := response["arguments"].(M); ok && response["result"] == "success" {
				return args, nil
			}
		} else {
			// Pre-4.1 servers answer a read-only JSON-RPC probe in the older dialect.
			if _, ok := response["result"].(string); ok && method == "session_get" && response["jsonrpc"] == nil {
				p.legacy = true
				return a.transmissionRPC(ctx, c, p, method, M{"fields": []string{"version", "download-dir"}})
			}
			if result, ok := response["result"].(M); ok && response["jsonrpc"] == "2.0" && response["id"] == float64(1) && response["error"] == nil {
				return result, nil
			}
		}
		// Never expose arbitrary tracker URLs, passkeys, or server error strings.
		if method == "torrent_add" {
			return nil, bad("Ajout non confirmé par Transmission. Vérifiez le lien, l’accès à l’indexeur et les transferts existants avant de réessayer.")
		}
		return nil, bad("Commande RPC refusée par Transmission. Vérifiez la version et l’adresse du serveur.")
	}
	return nil, bad("Impossible d’ouvrir une session Transmission. Vérifiez votre proxy.")
}

func (a *App) transmissionCall(ctx context.Context, c M, method string, params M) (M, error) {
	endpoint := transmissionURL(str(c, "url"))
	if _, err := webURL(endpoint); err != nil {
		return nil, err
	}
	a.transmission.mu.Lock()
	peer := a.transmission.peer
	a.transmission.mu.Unlock()
	probe := method == "session_get"
	if peer.endpoint != endpoint || probe {
		peer = transmissionPeer{endpoint: endpoint}
		info, err := a.transmissionRPC(ctx, c, &peer, "session_get", M{"fields": []string{"version", "download_dir"}})
		if err != nil {
			return nil, err
		}
		parts := strings.Fields(str(info, "version"))
		if len(parts) == 0 || !versionNumber.MatchString(parts[0]) {
			return nil, bad("Version de Transmission non reconnue. Vérifiez l’adresse RPC.")
		}
		if probe {
			return info, nil
		}
	}
	if method == "torrent_get" {
		fields := []string{"hash_string", "name", "status", "error", "percent_done", "metadata_percent_complete", "left_until_done", "total_size", "have_valid", "download_dir"}
		if peer.legacy {
			fields = []string{"hashString", "name", "status", "error", "percentDone", "metadataPercentComplete", "leftUntilDone", "totalSize", "haveValid", "downloadDir"}
		}
		params["fields"] = fields
	}
	result, err := a.transmissionRPC(ctx, c, &peer, method, params)
	if err == nil {
		a.transmission.mu.Lock()
		a.transmission.peer = peer
		a.transmission.mu.Unlock()
	}
	return result, err
}

func (a *App) testTransmission(ctx context.Context, c M) (M, error) {
	info, err := a.transmissionCall(ctx, c, "session_get", nil)
	if err != nil {
		return nil, err
	}
	out := M{}
	dir := first(str(info, "download_dir"), str(info, "download-dir"))
	if str(c, "prefix") == "" && dir != "" && len(dir) <= 500 && !strings.ContainsAny(dir, "\r\n") {
		out["suggestedPrefix"] = dir
		c = combine(c, M{"prefix": dir})
	}
	out["message"] = "Connexion réussie à Transmission " + strings.Fields(str(info, "version"))[0] + "."
	out["folderCheck"], out["folderReady"] = incomingFolderStatus(c)
	return out, nil
}

func (a *App) addTransmission(ctx context.Context, c M, link string) (string, error) {
	result, err := a.transmissionCall(ctx, c, "torrent_add", M{"filename": link, "paused": false, "labels": []string{torrentLabel(c)}})
	if err != nil {
		return "", err
	}
	// An existing torrent might be unrelated to Lectivane. Do not claim or deliver it.
	if result["torrent_duplicate"] != nil || result["torrent-duplicate"] != nil {
		return "", conflict("Ce torrent existe déjà dans Transmission. Vérifiez le transfert existant avant de choisir une autre source.")
	}
	hash := first(str(obj(result["torrent_added"]), "hash_string"), str(obj(result["torrent-added"]), "hashString"))
	if !torrentHashRE.MatchString(hash) {
		return "", bad("Transmission n’a pas confirmé l’identifiant du torrent. Vérifiez le client avant de réessayer.")
	}
	return transmissionPrefix + strings.ToLower(hash), nil
}

func (a *App) transmissionStatus(ctx context.Context, c M, remote string) (transfer, error) {
	failed := transfer{terminal: true}
	hash, ok := strings.CutPrefix(remote, transmissionPrefix)
	if !ok || !torrentHashRE.MatchString(hash) {
		return failed, bad("Identifiant de suivi Transmission invalide.")
	}
	data, err := a.transmissionCall(ctx, c, "torrent_get", M{"ids": []string{hash}})
	if err != nil {
		return transfer{}, err
	}
	rows, ok := data["torrents"].([]any)
	if ok && len(rows) == 0 {
		return transfer{}, errNoTorrent
	}
	if len(rows) != 1 {
		return transfer{}, bad("Réponse de suivi Transmission inattendue.")
	}
	row := obj(rows[0])
	get := func(key, legacy string) any {
		if v, ok := row[key]; ok {
			return v
		}
		return row[legacy]
	}
	if !strings.EqualFold(text(get("hash_string", "hashString")), hash) {
		return failed, conflict("Transmission a renvoyé un autre torrent.")
	}
	status, code := number(row["status"]), number(row["error"])
	if code == 3 {
		return failed, bad("Transmission signale une erreur locale. Vérifiez le disque, les fichiers et les droits d’écriture dans le client.")
	}
	progress := get("percent_done", "percentDone")
	meta := get("metadata_percent_complete", "metadataPercentComplete")
	left := get("left_until_done", "leftUntilDone")
	size, valid := get("total_size", "totalSize"), get("have_valid", "haveValid")
	for _, v := range []any{row["status"], row["error"], progress, meta, left, size, valid} {
		if _, ok := v.(float64); !ok {
			return transfer{}, bad("État du torrent incomplet dans Transmission.")
		}
	}
	if status < 0 || status > 6 || code < 0 || code > 3 || float(progress) < 0 || float(progress) > 1 {
		return transfer{}, bad("État du torrent inconnu dans Transmission.")
	}
	result := transfer{progress: min(99, int64(float(progress)*100)), bytes: number(valid)}
	if status == 1 || status == 2 || float(meta) < 1 || float(progress) < 1 || number(left) != 0 || number(size) <= 0 {
		if status == 0 && code == 2 {
			return failed, bad("Transfert arrêté après une erreur de suivi dans Transmission. Vérifiez le client.")
		}
		return result, nil
	}
	if number(valid) < number(size) {
		return failed, bad("Le torrent est partiellement téléchargé. Vérifiez les fichiers sélectionnés dans Transmission.")
	}
	dir, name := text(get("download_dir", "downloadDir")), str(row, "name")
	if dir == "" || strings.ContainsAny(dir, "\r\n") || among(name, "", ".", "..") || strings.ContainsAny(name, "/\\\r\n") {
		return failed, bad("Chemin du téléchargement Transmission invalide.")
	}
	result.done, result.progress = true, 100
	result.savePath = dir
	result.clientPath = strings.TrimRight(dir, "/\\") + "/" + name
	return result, nil
}
