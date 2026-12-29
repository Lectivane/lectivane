package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

var opdsTypes = map[string]string{
	"application/epub+zip": "epub", "application/pdf": "pdf", "application/x-mobipocket-ebook": "mobi",
	"application/vnd.amazon.mobi8-ebook": "azw3", "application/x-fictionbook+xml": "fb2", "text/plain": "txt",
	"application/vnd.comicbook+zip": "cbz", "application/x-cbz": "cbz", "application/vnd.comicbook-rar": "cbr", "application/x-cbr": "cbr",
	"audio/mpeg": "mp3", "audio/mp3": "mp3", "audio/mp4": "m4b", "audio/x-m4b": "m4b", "audio/x-m4a": "m4a",
	"audio/flac": "flac", "audio/ogg": "ogg", "audio/opus": "opus", "audio/wav": "wav",
}

// A local library mark may be manual or point to a remote client. The
// Lectivane badge is reserved for a file actually stored in Downloads.
// Check size here and leave the full digest check to verified on access.
func (a *App) localCopies(ctx context.Context) (map[string]bool, error) {
	files := map[string]bool{}
	if a.cfg.Downloads == "" {
		return files, nil
	}
	root, err := os.OpenRoot(a.cfg.Downloads)
	if err != nil {
		return files, nil
	}
	defer root.Close()
	rows, err := a.db.QueryContext(ctx, `SELECT r.book_id,r.format,r.filename,r.bytes
		FROM checksums c JOIN requests r ON r.id=c.request_id
		JOIN library l ON l.origin='local' AND l.book_id=r.book_id AND l.format=r.format
		WHERE r.status='done' AND r.filename<>'' AND r.bytes>0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, format, name string
		var size int64
		if err := rows.Scan(&id, &format, &name, &size); err != nil {
			return nil, err
		}
		if !filepath.IsLocal(name) || filepath.Base(name) != name || !compatible(format, extension(name)) {
			continue
		}
		if info, e := root.Lstat(name); e == nil && info.Mode().IsRegular() && info.Size() == size {
			files[format+":"+id] = true
		}
	}
	return files, rows.Err()
}

func acquisition(l link, href string) M {
	rel := strings.TrimPrefix(strings.TrimPrefix(l.Rel, "https://"), "http://")
	if !among(rel, "opds-spec.org/acquisition", "opds-spec.org/acquisition/open-access") {
		return nil
	}
	uri, err := webURL(href)
	if err != nil || len(href) > 4096 {
		return nil
	}
	typ, _, _ := mime.ParseMediaType(l.Type)
	ext := opdsTypes[typ]
	if ext == "" && among(typ, "", "application/octet-stream") {
		ext = extension(uri.Path)
		if ext == "" {
			ext = strings.ToLower(uri.Path[strings.LastIndex(uri.Path, "/")+1:])
		}
	}
	format := "book"
	if compatible("audio", ext) {
		format = "audio"
	}
	if ext == "zip" || !compatible(format, ext) {
		return nil
	}
	return M{"url": href, "format": format, "ext": ext, "bytes": max(0, number(l.Length))}
}

// API libraries can hide the original filename in their metadata. Resolve
// the extension from the authenticated file response in that case.
func attachBookFile(book M, uri, ext string) {
	if !compatible("book", ext) || ext == "zip" {
		ext = "original"
	}
	book["opdsFiles"] = []M{{"url": uri, "format": "book", "ext": ext}}
}

// A selection is bound to the exact holding and acquisition link shown on
// the form. Readers never supply a URL, a filesystem path or a request owner.
type libraryAsset struct {
	row, config    M
	ref, ext, uri  string
	expectedDigest string
}

func (a *App) availableFiles(ctx context.Context, u user, origin, id, format string) ([]libraryAsset, error) {
	rules := obj(a.policy(u.ID)["rules"])
	if u.ID == 0 || !among(format, "book", "audio") || id == "" || len(id) > 500 || format == "audio" && permission(rules, "audio") == "deny" || format == "book" && !anyPrintAllowed(rules) {
		return nil, forbidden
	}
	var files []libraryAsset
	if origin == "local" {
		rows, e := a.query(ctx, requestSQL+` JOIN library x ON x.book_id=r.book_id AND x.format=r.format AND x.origin='local'
  WHERE r.book_id=? AND r.format=? AND r.status='done' AND r.filename<>'' AND (?=1 OR r.user_id=?) AND EXISTS(SELECT 1 FROM checksums WHERE request_id=r.id)
  ORDER BY r.updated DESC`, id, format, u.Admin == 1 || a.ownerID != 0 && yes(a.config("communityLocal")["shareFiles"]), u.ID)
		if e != nil {
			return nil, e
		}
		seen := map[string]bool{}
		for _, row := range rows {
			ext := extension(str(row, "filename"))
			if seen[ext] || !compatible(format, ext) || requestKind(row) == "review" || permission(rules, requestKind(row)) == "deny" {
				continue
			}
			seen[ext] = true
			files = append(files, libraryAsset{row: row, ext: ext, ref: digest("local:" + text(row["id"]) + ":" + text(row["updated"]))})
		}
		return files, nil
	}
	if !libraryID(origin) || !strings.HasPrefix(id, origin+":") {
		return nil, forbidden
	}
	c := a.config(origin)
	if !enabled(c, origin) {
		return nil, nil
	}
	if (u.Admin != 1 || namedServer(origin)) && !yes(c["shareFiles"]) {
		if !namedServer(origin) || !yes(c["askFiles"]) || a.fileGrant(ctx, u.ID, origin, id, format) != "allowed" {
			return nil, nil
		}
	}
	return a.remoteCandidates(ctx, origin, id, format, c, rules)
}

// Only used after an access check or to test for an eligible file when
// offering an access request. Candidate URLs and references stay private.
func (a *App) remoteCandidates(ctx context.Context, origin, id, format string, c, rules M) ([]libraryAsset, error) {
	var files []libraryAsset
	rows, e := a.query(ctx, `SELECT b.data,f.extension,f.url,f.bytes FROM library_files f JOIN library l USING(origin,book_id,format)
 JOIN books b ON b.id=l.book_id WHERE f.origin=? AND f.book_id=? AND f.format=? ORDER BY f.extension!='epub', f.extension`, origin, id, format)
	if e != nil {
		return nil, e
	}
	settings := a.config("classification")
	for _, row := range rows {
		uri := sameOrigin(str(c, "url"), str(row, "url"))
		ext := str(row, "extension")
		if !allowLibraryFile(rules, settings, format, row, ext) {
			continue
		}
		original := ext == "original" && format == "book" && among(connector(origin), "komga", "kavita")
		if uri == "" || !original && !compatible(format, ext) || ext == "zip" {
			continue
		}
		asset := libraryAsset{row: row, config: c, ext: ext, uri: uri, ref: digest(encoded([]string{origin, id, format, ext, uri}))}
		if connector(origin) == "lectivane" {
			asset.expectedDigest = strings.TrimPrefix(id, origin+":")
			if !peerRef.MatchString(asset.expectedDigest) || uri != str(c, "url")+peerPath+"file/"+asset.expectedDigest {
				continue
			}
		}
		files = append(files, asset)
	}
	return files, nil
}
func (a *App) libraryOptions(ctx context.Context, u user, origin, id, format string, destinations []copyDestination) (M, error) {
	files, err := a.availableFiles(ctx, u, origin, id, format)
	if err != nil {
		return nil, err
	}
	items := []M{}
	for _, f := range files {
		book := a.displayEdition(ctx, decode(f.row["data"]), origin, id, format)
		targets, setup := a.copyTargets(ctx, u, origin, id, format, f, destinations)
		item := M{"importTargets": targets, "mailAllowed": !namedServer(origin) || yes(f.config["shareMail"]), "ref": f.ref, "ext": f.ext, "title": book["title"], "author": book["author"], "isbn": book["isbn"], "language": book["language"], "bytes": number(f.row["bytes"])}
		if len(setup) != 0 {
			item["importSetup"] = setup
		}
		items = append(items, item)
	}
	m := M{"files": items}
	if len(items) == 0 && namedServer(origin) {
		c := a.config(origin)
		if enabled(c, origin) && yes(c["askFiles"]) {
			if found, err := a.remoteCandidates(ctx, origin, id, format, c, obj(a.policy(u.ID)["rules"])); err == nil && len(found) > 0 {
				m["access"] = first(a.fileGrant(ctx, u.ID, origin, id, format), "ask")
			}
		}
	}
	return m, nil
}
func (a *App) resolveLibraryFile(ctx context.Context, u user, b M) (libraryAsset, error) {
	items, err := a.availableFiles(ctx, u, str(b, "origin"), str(b, "id"), str(b, "format"))
	if err != nil {
		return libraryAsset{}, err
	}
	for _, item := range items {
		if item.ref == str(b, "ref") {
			return item, nil
		}
	}
	return libraryAsset{}, fail{404, "Fichier indisponible. Vérifiez la bibliothèque et vos droits d’accès."}
}

// Probe just the selected file. Servers which do not support HEAD return an
// unknown size, never a speculative download or a positive delivery promise.
func (a *App) libraryFileSize(ctx context.Context, u user, b M) (M, error) {
	file, err := a.resolveLibraryFile(ctx, u, b)
	if err != nil {
		return nil, err
	}
	if n := number(file.row["bytes"]); n > 0 || file.uri == "" {
		return M{"bytes": max(0, n)}, nil
	}
	select {
	case a.fileSlots <- struct{}{}:
		defer func() { <-a.fileSlots }()
	default:
		return nil, slowDown
	}
	ctx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
	defer cancel()
	client := &http.Client{Transport: a.client.Transport, CheckRedirect: noRedirect}
	h, err := a.assetHeaders(ctx, file.config, true)
	if err != nil {
		return nil, err
	}
	h["Accept-Encoding"] = "identity"
	res, err := httpRequest(ctx, client, http.MethodHead, file.uri, h, nil)
	if err != nil {
		return M{}, nil
	}
	defer res.Body.Close()
	typ, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if res.StatusCode != http.StatusOK || res.ContentLength <= 0 || strings.Contains(typ, "html") || strings.Contains(typ, "json") || typ == "application/atom+xml" {
		return M{}, nil
	}
	return M{"bytes": res.ContentLength}, nil
}

var errAssetLimit = bad("Le fichier dépasse la taille maximale autorisée pour cette opération.")

func (a *App) openAsset(ctx context.Context, asset *libraryAsset, limit int64) (*os.File, func(), error) {
	tooBig := errAssetLimit
	if number(asset.row["bytes"]) > limit {
		return nil, nil, tooBig
	}
	if asset.uri == "" {
		f, err := a.verified(ctx, asset.row)
		if err != nil {
			return nil, nil, err
		}
		return f, func() { _ = f.Close() }, nil
	}
	// No redirects, even to another endpoint on the same host. Never expose the
	// OPDS service credentials to the browser or a location from a remote feed.
	cl := &http.Client{Transport: a.client.Transport, CheckRedirect: noRedirect}
	h, err := a.assetHeaders(ctx, asset.config, true)
	if err != nil {
		return nil, nil, err
	}
	res, err := httpRequest(ctx, cl, http.MethodGet, asset.uri, h, nil)
	if err != nil {
		switch safeError(err) {
		case "HTTP 400", "HTTP 401", "HTTP 403":
			return nil, nil, fail{502, "Téléchargement refusé par la bibliothèque. Vérifiez les droits de téléchargement du compte de lecture."}
		case "HTTP 404":
			return nil, nil, fail{502, "Le fichier a disparu de la bibliothèque. Relancez sa synchronisation."}
		}
		return nil, nil, fail{502, "La bibliothèque ne peut pas fournir ce fichier pour le moment."}
	}
	defer res.Body.Close()
	typ, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if res.StatusCode != http.StatusOK || strings.Contains(typ, "html") || strings.Contains(typ, "json") || typ == "application/atom+xml" {
		return nil, nil, bad("La bibliothèque n’a pas retourné le fichier demandé.")
	}
	if res.ContentLength > limit {
		asset.row["bytes"] = res.ContentLength
		return nil, nil, tooBig
	}
	f, err := os.CreateTemp(a.cfg.Downloads, ".lecture-*")
	if err != nil {
		return nil, nil, err
	}
	clear := func() { _ = f.Close(); _ = os.Remove(f.Name()) }
	success := false
	defer func() {
		if !success {
			clear()
		}
	}()
	var out io.Writer = f
	var sum hash.Hash
	if asset.expectedDigest != "" {
		sum = sha256.New()
		out = io.MultiWriter(f, sum)
	}
	n, err := io.Copy(out, io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, nil, bad("La récupération du fichier a été interrompue.")
	}
	if n > limit {
		return nil, nil, tooBig
	}
	if sum != nil && (n != number(asset.row["bytes"]) || asset.expectedDigest != hex.EncodeToString(sum.Sum(nil))) {
		return nil, nil, conflict("Fichier modifié depuis son téléchargement.")
	}
	var head [512]byte
	count, err := f.ReadAt(head[:], 0)
	if err != nil && err != io.EOF {
		return nil, nil, err
	}
	if asset.ext == "original" {
		_, params, _ := mime.ParseMediaType(res.Header.Get("Content-Disposition"))
		ext := first(extension(params["filename"]), opdsTypes[typ])
		if ext == "" && strings.HasPrefix(string(head[:count]), "%PDF-") {
			ext = "pdf"
		}
		if ext == "" && typ == "application/zip" {
			ext = "zip"
		}
		if !compatible("book", ext) {
			return nil, nil, bad("Le format reçu de la bibliothèque n’est pas reconnu.")
		}
		asset.ext = ext
	}
	if err = validateFile(asset.ext, head[:count]); err != nil {
		return nil, nil, err
	}
	if _, err = f.Seek(0, 0); err != nil {
		return nil, nil, err
	}
	success = true
	return f, clear, nil
}

func (a *App) librarySMTP(u user, b M) (M, error) {
	c := combine(a.config("smtp"), a.recipient(u.ID))
	if yes(b["sendToDevice"]) {
		if b["format"] != "book" {
			return nil, bad("La liseuse reçoit uniquement les livres numériques.")
		}
		c["deviceDelivery"] = true
		c["address"] = c["device"]
	}
	if !yes(c["enabled"]) || !slices.Contains(stringsOf(c["formats"]), str(b, "format")) || !email(str(c, "address")) {
		return nil, bad("Vérifiez votre adresse dans Mon profil et les formats autorisés pour l’envoi.")
	}
	if str(c, "address") != str(b, "mailAddress") {
		return nil, conflict("Votre adresse a changé. Rouvrez la fiche pour la confirmer.")
	}
	return c, nil
}

func (a *App) sendLibraryFile(ctx context.Context, w http.ResponseWriter, r *http.Request, u user, b M, mail bool) (bool, error) {
	select {
	case a.fileSlots <- struct{}{}:
		defer func() { <-a.fileSlots }()
	default:
		return false, slowDown
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	file, err := a.resolveLibraryFile(ctx, u, b)
	if err != nil {
		return false, err
	}
	limit := maxBytes()
	if mail {
		if namedServer(str(b, "origin")) && !yes(file.config["shareMail"]) {
			return false, forbidden
		}
		c, e := a.librarySMTP(u, b)
		if e != nil {
			return false, e
		}
		limit = min(limit, number(c["maxMB"])<<20)
		if yes(c["deviceDelivery"]) && kindleAddress(str(c, "address")) {
			limit = min(limit, kindleLimit)
			if file.ext != "original" {
				if e := checkDevice(str(c, "address"), file.ext, number(file.row["bytes"])); e != nil {
					return false, e
				}
			}
		}
		key := "library-mail:" + text(u.ID) + ":" + file.ref
		if _, busy := a.synchronizing.LoadOrStore(key, true); busy {
			return false, conflict("Envoi déjà en cours.")
		}
		defer a.synchronizing.Delete(key)
	}
	f, clear, err := a.openAsset(ctx, &file, limit)
	link := mail && err == errAssetLimit && limit < maxBytes() && number(file.row["bytes"]) <= maxBytes()
	if err != nil && !link {
		return false, err
	}
	if clear != nil {
		defer clear()
	}
	// A long download must not outlive a permission change or a removed copy.
	current, err := a.resolveLibraryFile(ctx, u, b)
	if err != nil {
		return false, err
	}
	if mail && namedServer(str(b, "origin")) && !yes(current.config["shareMail"]) {
		return false, forbidden
	}
	var active, admin int
	if err = a.db.QueryRowContext(ctx, "SELECT enabled,admin FROM users WHERE id=?", u.ID).Scan(&active, &admin); err != nil || active != 1 || admin != u.Admin {
		return false, forbidden
	}
	if !allowLibraryFile(obj(a.policy(u.ID)["rules"]), a.config("classification"), str(b, "format"), file.row, file.ext) {
		return false, forbidden
	}
	book := a.displayEdition(ctx, decode(file.row["data"]), str(b, "origin"), str(b, "id"), str(b, "format"))
	name := fileStem(str(book, "author")+" - "+str(book, "title")) + "." + file.ext
	if !mail {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, name, time.Time{}, f)
		return false, nil
	}
	c, err := a.librarySMTP(u, b)
	if err != nil {
		return false, err
	}
	p, err := a.preferences(ctx, u)
	if err != nil {
		return false, err
	}
	message := mailBook{Reader: first(p.Display, u.Name), Title: str(book, "title"), Author: str(book, "author"), Ext: file.ext, Audio: b["format"] == "audio", Size: number(file.row["bytes"])}
	if link {
		if !allowMailLink(c) || number(c["maxMB"])<<20 != limit {
			return false, bad("La pièce jointe dépasse la limite de " + text(limit>>20) + " Mio. Utilisez le téléchargement direct.")
		}
		ref := M{"origin": b["origin"], "id": b["id"], "format": b["format"], "ref": file.ref}
		return true, a.sendMailLink(ctx, c, u.ID, message, nil, ref)
	}
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	message.Size = info.Size()
	content, err := renderMail(a.config("mailTemplate"), message)
	if err != nil {
		return false, err
	}
	return false, smtpDelivery(ctx, c, str(c, "address"), f, name, content)
}
