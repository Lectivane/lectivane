package core

import (
	"bytes"
	"context"
	"maps"
	"mime/multipart"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

func float(v any) float64 { n, _ := strconv.ParseFloat(text(v), 64); return n }

var versionNumber = regexp.MustCompile(`^v?(\d+)\.(\d+)(?:\.\d+)*[-\w.]*$`)

func (a *App) qbHeaders(ctx context.Context, c M) (headers, error) {
	base := str(c, "url")
	v, e := webURL(base)
	if e != nil {
		return nil, e
	}
	h := headers{"Referer": base + "/", "Origin": v.Scheme + "://" + v.Host}
	base += "/api/v2/"
	switch str(c, "auth") {
	case "token":
		h["Authorization"] = "Bearer " + str(c, "token")
	case "password":
		response, hdr, e := request(ctx, a.client, base+"auth/login", h, url.Values{"username": {str(c, "username")}, "password": {str(c, "password")}})
		if e != nil {
			return nil, e
		}
		cookie, _, _ := strings.Cut(hdr.Get("Set-Cookie"), ";")
		if strings.TrimSpace(string(response)) != "Ok." || cookie == "" {
			return nil, bad("Connexion à qBittorrent refusée.")
		}
		h["Cookie"] = cookie
	}
	return h, nil
}

func (a *App) qb(ctx context.Context, c M, endpoint string, form M) ([]byte, error) {
	req, e := a.qbSession(ctx, c)
	if e != nil {
		return nil, e
	}
	return req(endpoint, form)
}

// A multi-step add shares one login only for its duration and its client.
type qbCall func(string, M) ([]byte, error)

func (a *App) qbSession(ctx context.Context, c M) (qbCall, error) {
	auth, e := a.qbHeaders(ctx, c)
	if e != nil {
		return nil, e
	}
	base := str(c, "url") + "/api/v2/"
	return func(endpoint string, form M) ([]byte, error) {
		h := maps.Clone(auth)
		var payload any
		if form != nil {
			buf := new(bytes.Buffer)
			writer := multipart.NewWriter(buf)
			for k, v := range form {
				if text(v) != "" {
					if e := writer.WriteField(k, text(v)); e != nil {
						return nil, e
					}
				}
			}
			if e := writer.Close(); e != nil {
				return nil, e
			}
			payload = buf
			h["Content-Type"] = writer.FormDataContentType()
		}
		data, _, e := request(ctx, a.client, base+endpoint, h, payload)
		if e != nil && c["auth"] == "token" && among(safeError(e), "HTTP 401", "HTTP 403") {
			return nil, fail{422, "Clé API refusée par qBittorrent. Vérifiez la clé, la version et le proxy."}
		}
		return data, e
	}, nil
}
func (a *App) qbit(ctx context.Context, c M) (any, error) {
	data, e := a.qb(ctx, c, "app/version", nil)
	if e != nil {
		return nil, e
	}
	version := strings.TrimSpace(string(data))
	match := versionNumber.FindStringSubmatch(version)
	if len(match) == 0 {
		return nil, bad("Réponse qBittorrent inattendue. Vérifiez l’adresse de l’interface Web.")
	}
	if c["auth"] == "token" && (number(match[1]) < 5 || number(match[1]) == 5 && number(match[2]) < 2) {
		return nil, bad("Cette version de qBittorrent ne prend pas en charge les clés API.")
	}
	result := M{}
	sample, ok := a.lastCompletedTorrent(ctx, c)
	supported := number(match[1]) > 5 || number(match[1]) == 5 && number(match[2]) >= 3
	if str(c, "retrieval") == "api" || (str(c, "retrieval") != "folder" && supported && !preferTorrentFolder(c, sample.clientPath)) {
		if !supported {
			return nil, oldTorrentAPI
		}
		check := "La récupération directe est disponible. Aucun livre terminé de Lectivane à tester."
		if ok {
			parts, err := a.torrentFiles(ctx, c, sample.torrentHash, sample.media)
			if err != nil {
				return nil, err
			}
			if err = a.readTorrentPart(ctx, c, sample.torrentHash, parts[0], nil); err != nil {
				return nil, err
			}
			check = "Lecture directe vérifiée sur un fichier terminé. Aucun dossier partagé nécessaire."
		}
		return M{"message": "Connexion réussie à qBittorrent " + version + ". " + check}, nil
	}
	check := incomingCheck(c)
	if ok {
		if str(c, "prefix") == "" && sample.savePath != "" && len(sample.savePath) <= 500 && !strings.ContainsAny(sample.savePath, "\r\n") {
			c = combine(c, M{"prefix": sample.savePath})
			result["suggestedPrefix"] = sample.savePath
			check = incomingCheck(c)
		}
		if root, err := incomingRoot(); err == nil {
			defer root.Close()
			check = checkClientPath(root, c, sample.clientPath)
		}
	}
	result["message"] = "Connexion réussie à qBittorrent " + version + ". " + check
	return result, nil
}
func (a *App) sab(ctx context.Context, c M, mode string, p url.Values) (M, error) {
	p.Set("mode", mode)
	p.Set("apikey", str(c, "key"))
	p.Set("output", "json")
	var data M
	_, e := a.fetch(ctx, str(c, "url")+"/api?"+p.Encode(), nil, nil, &data)
	return data, e
}
func slsk(c, opts M) string {
	return str(c, "url") + "/api/v0/transfers/downloads/" + url.PathEscape(str(opts, "username"))
}
func (a *App) dispatch(ctx context.Context, c, o M) (string, error) {
	switch o["source"] {
	case "torrent":
		if torrentClient(c) == "transmission" {
			return a.addTransmission(ctx, c, str(o, "url"))
		}
		return a.addQB(ctx, c, o)
	case "usenet":
		res, e := a.sab(ctx, c, "addurl", url.Values{"name": {str(o, "url")}, "cat": {first(str(c, "category"), "*")}})
		if e != nil {
			return "", e
		}
		id := head(res["nzo_ids"])
		if id == "" {
			return "", bad("Fichier NZB refusé par SABnzbd.")
		}
		return id, nil
	case "soulseek":
		_, err := a.fetch(ctx, slsk(c, o), credentials(c), []M{{"filename": o["filename"], "size": o["size"]}}, nil)
		return str(o, "filename"), err
	}
	return "", invalid
}

var slskFailed = regexp.MustCompile(`(?i)errored|rejected|cancelled|failed|timedout|aborted`)

func (a *App) inspect(ctx context.Context, c, o M, remote string) (transfer, error) {
	failed := transfer{terminal: true}
	switch o["source"] {
	case "torrent":
		if torrentClient(c) == "transmission" {
			return a.transmissionStatus(ctx, c, remote)
		}
		if strings.HasPrefix(remote, transmissionPrefix) {
			return failed, bad("Le client de ce transfert est Transmission.")
		}
		h := qbHash(remote)
		filter := "tag=" + url.QueryEscape(remote)
		if h != "" {
			filter = "hashes=" + h
		} else if !lectivaneTag.MatchString(remote) {
			return failed, bad("Identifiant de suivi qBittorrent invalide.")
		}
		list, e := a.qbRows(ctx, c, filter)
		if e != nil {
			return transfer{}, e
		}
		if len(list) > 1 {
			return failed, conflict("Plusieurs torrents correspondent. Vérifiez-les dans qBittorrent.")
		}
		if len(list) == 1 {
			r := list[0]
			if h != "" && !strings.EqualFold(str(r, "hash"), h) || h == "" && !hasTorrentTag(r, remote) {
				return failed, conflict("Le torrent renvoyé ne correspond pas à cette demande.")
			}
			switch str(r, "state") {
			case "moving", "checkingUP", "checkingDL", "checkingResumeData":
				// qBittorrent may report 100% while it is still verifying or moving files.
				return transfer{progress: min(99, int64(float(r["progress"])*100)), bytes: number(r["completed"])}, nil
			case "error":
				return failed, bad("qBittorrent signale une erreur. Consultez le journal du client et vérifiez le dossier de destination.")
			case "missingFiles":
				return failed, bad("qBittorrent ne trouve plus les fichiers de ce torrent.")
			}
			p := float(r["progress"])
			result := transfer{done: p >= 1, progress: int64(p * 100), bytes: number(r["completed"]), clientPath: str(r, "content_path"), savePath: str(r, "save_path")}
			result.torrentHash = str(r, "hash")
			return result, nil
		}
		return transfer{}, bad("Torrent introuvable dans qBittorrent. Vérifiez son journal, l’accès à l’indexeur et les doublons.")
	case "usenet":
		for _, mode := range []string{"queue", "history"} {
			data, e := a.sab(ctx, c, mode, url.Values{"nzo_ids": {remote}})
			if e != nil {
				return transfer{}, e
			}
			for _, v := range asList(obj(data[mode])["slots"]) {
				r := obj(v)
				if r["nzo_id"] != remote {
					continue
				}
				if mode == "queue" {
					return transfer{progress: int64(float(r["percentage"])), bytes: int64((float(r["mb"]) - float(r["mbleft"])) * 1048576)}, nil
				}
				if r["status"] == "Failed" {
					return failed, bad("Échec signalé par SABnzbd.")
				}
				return transfer{done: r["status"] == "Completed", progress: 99, bytes: number(r["bytes"]), clientPath: str(r, "storage")}, nil
			}
		}
	case "soulseek":
		var data M
		if _, e := a.fetch(ctx, slsk(c, o), credentials(c), nil, &data); e != nil {
			return transfer{}, e
		}
		for _, d := range asList(data["directories"]) {
			for _, v := range asList(obj(d)["files"]) {
				r := obj(v)
				if r["filename"] != remote {
					continue
				}
				if slskFailed.MatchString(str(r, "state")) {
					return failed, bad("Échec signalé par slskd.")
				}
				return transfer{progress: int64(float(r["percentComplete"])), bytes: number(r["bytesTransferred"]), done: strings.Contains(str(r, "state"), "Succeeded"), clientPath: first(str(r, "localFilename"), str(r, "localFilePath"))}, nil
			}
		}
	}
	return transfer{}, bad("Transfert non retrouvé. Vérifiez le client avant de réessayer.")
}
