package core

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// References bind the requested edition to one authenticated client and file.
// The browser never supplies a path, torrent hash, index or download URL.
type torrentChoice struct {
	part            torrentPart
	hash, ref, pack string
	exact           bool
}
type torrentSelection struct {
	job, client M
	choices     []torrentChoice
}

func (s *torrentSelection) add(hash string, p torrentPart, pack string, exact bool) {
	r := s.job
	ref := digest(encoded([]any{r["id"], r["book_id"], r["user_id"], r["updated"], r["status"], r["remote"], s.client["url"], hash, *p.Index, p.Size, p.Name}))
	s.choices = append(s.choices, torrentChoice{p, hash, ref, pack, exact})
}

func selectableParts(files []torrentPart) ([]torrentPart, error) {
	var parts []torrentPart
	seen := map[int]bool{}
	for _, p := range files {
		if p.Index == nil || *p.Index < 0 || seen[*p.Index] {
			return nil, bad("Liste des fichiers qBittorrent ambiguë.")
		}
		seen[*p.Index] = true
		ext := extension(p.Name)
		if p.Priority != nil && *p.Priority == 0 || p.Progress != 1 || p.Size <= 0 || p.Size > maxBytes() || ext == "zip" || !compatible("book", ext) {
			continue
		}
		if len(parts) >= 500 {
			return nil, bad("Plus de 500 livres dans ce transfert. Réduisez la sélection dans qBittorrent.")
		}
		parts = append(parts, p)
	}
	return parts, nil
}

func (a *App) selectTorrentParts(ctx context.Context, id int64) (torrentSelection, error) {
	var s torrentSelection
	r, err := a.requestRow(ctx, id)
	if err == nil && (r["status"] == "pending" || r["status"] == "waiting" && r["phase"] != "searching" || r["status"] == "failed" && r["source"] == "torrent" && strings.HasPrefix(str(r, "error"), "Torrent introuvable dans qBittorrent.")) {
		return a.packCandidates(ctx, r)
	}
	if err != nil || r["status"] != "done" || r["source"] != "torrent" || r["format"] != "book" || r["client"] == nil ||
		str(r, "filename") != "" || torrentOwner(r) != "qbittorrent" || !qbTracked(str(r, "remote")) {
		return s, missing
	}
	if requestKind(r) == "review" {
		return s, bad("Vérifiez d’abord le classement de la demande.")
	}
	c := a.transferConfig(r)
	if !a.access(ctx, number(r["user_id"])).on("torrent") || !yes(c["enabled"]) || c["retrieval"] == "folder" {
		return s, bad("La récupération directe nécessite une connexion active à qBittorrent en mode automatique ou API.")
	}
	state, err := a.inspect(ctx, c, M{"source": "torrent"}, str(r, "remote"))
	if err != nil {
		return s, err
	}
	if !state.done || !torrentHashRE.MatchString(state.torrentHash) {
		return s, conflict("Le transfert n’est plus terminé ou son identifiant a changé.")
	}
	files, err := a.torrentInventory(ctx, c, state.torrentHash)
	if err != nil {
		return s, err
	}
	s.job, s.client = r, c
	parts, err := selectableParts(files)
	if err != nil {
		return s, err
	}
	for _, p := range parts {
		s.add(state.torrentHash, p, "", false)
	}
	if len(s.choices) == 0 {
		return s, bad("Aucun livre complet sous la limite de taille dans ce transfert.")
	}
	return s, nil
}

func (a *App) torrentChoices(ctx context.Context, id int64) (M, error) {
	s, err := a.selectTorrentParts(ctx, id)
	if err != nil {
		return nil, err
	}
	files := make([]M, 0, len(s.choices))
	for _, item := range s.choices {
		p := item.part
		files = append(files, M{"ref": item.ref, "name": partName(p.Name), "bytes": p.Size, "pack": partName(item.pack), "exact": item.exact})
	}
	return M{"files": files}, nil
}

func (a *App) keepTorrentFile(ctx context.Context, id int64, ref string) error {
	if ref == "" {
		return bad("Choisissez le fichier à conserver.")
	}
	s, err := a.selectTorrentParts(ctx, id)
	if err != nil {
		return err
	}
	for _, item := range s.choices {
		if item.ref == ref {
			return a.storeTorrentChoice(ctx, s, item, false)
		}
	}
	return conflict("La sélection a changé. Ouvrez à nouveau la liste des fichiers.")
}

func (a *App) storeTorrentChoice(ctx context.Context, s torrentSelection, item torrentChoice, auto bool) error {
	select {
	case a.fileSlots <- struct{}{}:
		defer func() { <-a.fileSlots }()
	default:
		return slowDown
	}
	r, part := s.job, item.part
	id := number(r["id"])
	reuse := r["status"] != "done"
	opts := decode(r["options"])
	if reuse {
		opts = M{"source": "torrent", "torrentClient": "qbittorrent", "fromPack": true}
	} else {
		opts["packLabel"] = str(opts, "chosenLabel")
	}
	if str(s.client, "url") != "" {
		opts["clientKey"] = clientIdentity(s.client)
	}
	if number(r["responsible"]) > 0 {
		opts["binding"] = str(r, "responsible") + "/" + str(r, "resource_revision")
		opts["size"] = part.Size
	}
	opts["chosenLabel"] = "qBittorrent · " + partName(part.Name)
	rules := obj(a.policy(number(r["user_id"]))["rules"])
	if kind, _ := transferKind(r, opts, rules, part.Name); kind != requestKind(r) || permission(rules, kind) == "deny" || rules["torrent"] == "deny" {
		return conflict("Vérifiez les droits du demandeur et le classement du fichier avant de le conserver.")
	}
	tmp, err := os.CreateTemp(a.cfg.Downloads, ".lectivane-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	sum := sha256.New()
	if err = a.readTorrentPart(ctx, s.client, item.hash, part, io.MultiWriter(tmp, sum)); err != nil {
		return err
	}
	result, err := a.publishLocal(ctx, r, tmp, extension(part.Name), part.Size, hex.EncodeToString(sum.Sum(nil)))
	if err != nil {
		return err
	}
	err = a.write(ctx, func(tx *sql.Tx) error {
		var current string
		if e := tx.QueryRow("SELECT coalesce(p.rules,'{}') FROM users u LEFT JOIN policies p ON p.user_id=u.id WHERE u.enabled=1 AND u.id=?", r["user_id"]).Scan(&current); e != nil {
			return forbidden
		}
		rules := decode(current)
		if kind, _ := transferKind(r, opts, rules, part.Name); kind != requestKind(r) || permission(rules, kind) == "deny" || rules["torrent"] == "deny" {
			return forbidden
		}
		if reuse {
			if e := allowTransfer(tx, r, opts, auto); e != nil {
				return e
			}
			if config, e := claimTorrent(tx, r); e != nil || str(config, "url") != str(s.client, "url") {
				return conflict("Client modifié. Actualisez la page.")
			}
		}
		res, e := tx.Exec(`UPDATE requests SET filename=?,bytes=?,updated=?,remote=CASE WHEN status='done' THEN remote ELSE NULL END,status='done',source='torrent',options=?,progress=100,error=NULL
    WHERE id=? AND status=? AND coalesce(filename,'')='' AND remote IS ? AND updated=? AND category=?
    AND NOT EXISTS(SELECT 1 FROM imports WHERE request_id=? AND status IN ('queued','running'))`,
			result.filename, result.bytes, now(), encoded(opts), id, r["status"], r["remote"], r["updated"], r["category"], id)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return conflict("La demande a changé ou un import est en cours. Actualisez la page.")
		}
		if reuse {
			if _, e = tx.Exec("DELETE FROM autoselect WHERE request_id=?", id); e != nil {
				return e
			}
			if _, e = tx.Exec("DELETE FROM proposals WHERE request_id=?", id); e != nil {
				return e
			}
		}
		if _, e = tx.Exec("INSERT INTO checksums(request_id,digest) VALUES(?,?)", id, result.checksum); e != nil {
			return e
		}
		_, e = tx.Exec("INSERT OR IGNORE INTO library(origin,book_id,format) VALUES('local',?,?)", r["book_id"], r["format"])
		return e
	})
	if err != nil {
		_ = os.Remove(filepath.Join(a.cfg.Downloads, result.filename))
		return err
	}
	// A new volume follows its own delivery preferences. Repairing a finished
	// transfer never replays e-mail or failed imports without an explicit action.
	if reuse {
		a.event(ctx, id, "done")
		err = a.enqueueAutomatic(ctx, id)
		a.wake()
	}
	a.notify("refresh")
	return err
}
