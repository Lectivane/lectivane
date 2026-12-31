package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const koboSyncHeader = "X-Kobo-Synctoken"

func (a *App) koboUser(ctx context.Context, key string) (user, error) {
	var u user
	var server string
	err := a.db.QueryRowContext(ctx, `SELECT u.id,u.admin,coalesce(l.provider,''),coalesce(l.server,'')
  FROM kobo_devices d JOIN users u ON u.id=d.user_id
  LEFT JOIN library_accounts l ON l.user_id=u.id
  WHERE d.token_hash=? AND u.enabled AND NOT EXISTS (
   SELECT 1 FROM community_servers s JOIN users m ON m.id=s.manager
   WHERE s.id=l.provider AND (NOT s.approved OR s.retired OR NOT m.enabled))`, key).Scan(&u.ID, &u.Admin, &u.Library, &server)
	if err != nil {
		return user{}, missing
	}
	if u.Library != "" {
		if connector(u.Library) == "plex" {
			var active bool
			if server != plexIssuer || a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1"+activePlex+" AND s.id=?)", u.Library).Scan(&active) != nil || !active {
				return user{}, missing
			}
		} else if c := a.config(u.Library); !libraryProvider(u.Library, c) || loginServer(c) != server {
			return user{}, missing
		}
	}
	return a.role(ctx, u, nil)
}

// Device API. Never redirect a request, relay device credentials, accept a
// browser cookie as a fallback, or construct URLs from the Host header.
func (a *App) koboDevice(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	token := chi.URLParam(r, "token")
	base := a.koboBase()
	if base == "" || !mailLinkToken.MatchString(token) {
		w.WriteHeader(404)
		return
	}
	key := digest(token)
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	u, err := a.koboUser(ctx, key)
	if err != nil {
		w.WriteHeader(404)
		return
	}
	if !a.rate(r, "kobo-device:"+text(u.ID), 240, time.Minute) {
		w.WriteHeader(429)
		return
	}
	path := chi.URLParam(r, "*")
	endpoint := base + token
	switch r.Method + " " + path {
	case "GET v1/initialization":
		w.Header().Set("X-Kobo-Apitoken", "e30=")
		resources := koboResources(endpoint)
		if enabled, err := a.koboProgressEnabled(ctx, u.ID); err == nil && enabled {
			resources["reading_state"] = endpoint + "/v1/library/{Ids}/state"
		}
		send(w, 200, M{"Resources": resources})
	case "POST v1/auth/device", "POST v1/auth/refresh":
		// Only the device needs its UserKey echoed back. Ignore identifiers,
		// account details and client tokens and never persist the body.
		var body struct{ UserKey string }
		raw, e := readLimited(r.Body, 32<<10)
		if e != nil || len(raw) > 0 && json.Unmarshal(raw, &body) != nil || len(body.UserKey) > 1024 {
			w.WriteHeader(400)
			return
		}
		send(w, 200, M{"UserKey": body.UserKey, "AccessToken": random(), "RefreshToken": random(), "TokenType": "Bearer", "TrackingId": uuid.NewString()})
	case "GET v1/library/sync":
		if !a.rate(r, "kobo-sync:"+text(u.ID), 12, time.Minute) {
			w.WriteHeader(429)
			return
		}
		if err := a.koboSync(ctx, w, r, u, key, endpoint); err != nil {
			problem(w, err)
		}
	case "GET v1/user/profile", "GET v1/user/wishlist", "GET v1/library/tags", "GET v1/user/loyalty/benefits":
		send(w, 200, []M{})
	default:
		if ids, ok := strings.CutPrefix(path, "v1/library/"); ok && strings.HasSuffix(ids, "/state") {
			if err := a.koboState(ctx, w, r, u, key, strings.TrimSuffix(ids, "/state")); err != nil {
				problem(w, err)
			}
			return
		}
		if err := a.koboBook(ctx, w, r, u, key, endpoint, path); err != nil {
			if errors.Is(err, slowDown) {
				w.WriteHeader(429)
			} else {
				w.WriteHeader(404)
			}
		}
	}
}

func koboResources(base string) M {
	api := base + "/v1"
	return M{
		"device_auth": api + "/auth/device", "device_refresh": api + "/auth/refresh",
		"library_sync": api + "/library/sync", "library_metadata": api + "/library/{Ids}/metadata",
		"user_profile": api + "/user/profile", "user_wishlist": api + "/user/wishlist",
		"image_host": base, "image_url_template": base + "/covers/{ImageId}/{width}/{height}/image.jpg",
		"image_url_quality_template": base + "/covers/{ImageId}/{width}/{height}/{Quality}/image.jpg",
	}
}

func koboTimestamp(value any) string {
	return time.UnixMilli(number(value)).UTC().Format(time.RFC3339)
}

func koboMetadata(base string, row, book M) M {
	id := str(row, "id")
	authors := []string{str(book, "author")}
	download := M{"Platform": "Generic", "DrmType": "None", "Url": base + "/download/" + id + ".epub", "Size": row["size"]}
	metadata := M{
		"RevisionId": id, "CrossRevisionId": id, "EntitlementId": id, "WorkId": id,
		"Title": limit(book["title"], 500), "Contributors": authors, "ContributorRoles": []M{{"Name": authors[0]}},
		"Publisher": M{"Name": limit(book["publisher"], 200)}, "Language": first(str(book, "language"), "fr"),
		"Description": limit(book["description"], 3000), "IsPreOrder": false, "IsInternetArchive": false,
		"CurrentDisplayPrice": M{"CurrencyCode": "EUR", "TotalAmount": 0},
		"DownloadUrls":        []M{combine(download, M{"Format": "EPUB3"}), combine(download, M{"Format": "EPUB"})},
	}
	if yes(row["illustrated"]) {
		metadata["CoverImageId"] = id
	}
	return metadata
}

// The sync cursor contains opaque edition IDs with optional position timestamps.
// It never grants access. Pre-052 cursors contain only IDs.
// A missing cursor (new reader or reset) allows a complete replay. Omission
// does not issue a deletion to the reader when a selection or grant expires.
func (a *App) koboSync(ctx context.Context, w http.ResponseWriter, r *http.Request, u user, key, base string) error {
	rows, err := a.query(ctx, koboRows+" ORDER BY created,id", u.ID)
	if err != nil {
		return err
	}
	progress, err := a.koboProgressEnabled(ctx, u.ID)
	if err != nil {
		return err
	}
	known := map[string]string{}
	if token := r.Header.Get(koboSyncHeader); len(token) <= 4096 {
		if raw, e := base64.StdEncoding.DecodeString(token); e == nil {
			for entry := range strings.SplitSeq(string(raw), ",") {
				id, version, _ := strings.Cut(entry, ".")
				known[id] = version
			}
		}
	}
	ids := []string{}
	changes := []M{}
	for _, row := range rows {
		asset, book, e := a.koboSource(ctx, u, row)
		if errors.Is(e, missing) || errors.Is(e, forbidden) {
			continue
		}
		if e != nil {
			return e
		}
		id := str(row, "id")
		var state M
		version, entry := "", id
		if progress && koboCanLocate(row, asset.ref) {
			place, e := a.koboPlace(ctx, u.ID, row, asset.ref)
			if e != nil {
				return e
			}
			state, version = place.state(row)
			if version != "" {
				entry += "." + version
			}
		}
		ids = append(ids, entry)
		if previous, ok := known[id]; ok {
			if version != "" && previous != version {
				changes = append(changes, M{"ChangedReadingState": M{"ReadingState": state}})
			}
			continue
		}
		stamp := koboTimestamp(row["created"])
		entitlement := M{
			"Id": id, "CrossRevisionId": id, "RevisionId": id, "Accessibility": "Full", "Status": "Active",
			"ActivePeriod": M{"From": stamp}, "Created": stamp, "LastModified": stamp, "OriginCategory": "Imported",
			"IsLocked": false, "IsRemoved": false, "IsHiddenFromArchive": false,
		}
		item := M{"BookEntitlement": entitlement, "BookMetadata": koboMetadata(base, row, book)}
		if state != nil {
			item["ReadingState"] = state
		}
		changes = append(changes, M{"NewEntitlement": item})
	}
	result, e := a.writer.ExecContext(ctx, "UPDATE kobo_devices SET synced=? WHERE user_id=? AND token_hash=? AND (?=0 OR progress_enabled=1)", now(), u.ID, key, progress)
	if e != nil {
		return e
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return missing
	}
	w.Header().Set(koboSyncHeader, base64.StdEncoding.EncodeToString([]byte(strings.Join(ids, ",")+",")))
	send(w, 200, changes)
	return nil
}

func (a *App) koboBook(ctx context.Context, w http.ResponseWriter, r *http.Request, u user, key, base, path string) error {
	if r.Method != "GET" && r.Method != "HEAD" {
		return missing
	}
	parts := strings.Split(path, "/")
	var id, kind string
	switch {
	case len(parts) == 2 && parts[0] == "download" && strings.HasSuffix(parts[1], ".epub"):
		id, kind = strings.TrimSuffix(parts[1], ".epub"), "file"
	case (len(parts) == 5 || len(parts) == 6) && parts[0] == "covers" && parts[len(parts)-1] == "image.jpg":
		id, kind = parts[1], "cover"
	case len(parts) == 4 && parts[0] == "v1" && parts[1] == "library" && parts[3] == "metadata":
		id, kind = parts[2], "metadata"
	default:
		return missing
	}
	if len(id) != 36 {
		return missing
	}
	row, err := a.one(ctx, koboRows+" AND id=?", u.ID, id)
	if err != nil {
		return err
	}
	asset, book, err := a.koboSource(ctx, u, row)
	if err != nil {
		return err
	}
	switch kind {
	case "metadata":
		send(w, 200, []M{koboMetadata(base, row, book)})
		return nil
	case "cover":
		var pic []byte
		if e := a.db.QueryRowContext(ctx, "SELECT cover FROM kobo_items WHERE user_id=? AND id=?", u.ID, id).Scan(&pic); e != nil || len(pic) == 0 {
			return missing
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Content-Length", text(len(pic)))
		if r.Method == "GET" {
			_, _ = w.Write(pic)
		}
		return nil
	}
	// A size probe must not transfer a potentially large remote file.
	if r.Method == "HEAD" {
		w.Header().Set("Content-Type", "application/epub+zip")
		w.Header().Set("Content-Length", text(row["size"]))
		w.Header().Set("Accept-Ranges", "bytes")
		w.WriteHeader(http.StatusOK)
		return nil
	}
	return a.koboDownload(ctx, w, r, u, key, row, asset)
}

// Only mark a completed full transfer. HEAD and partial downloads never
// constitute confirmation of a complete file, let alone reading progress.
type koboWriter struct {
	http.ResponseWriter
	code int
	sent int64
}

func (w *koboWriter) WriteHeader(code int) { w.code = code; w.ResponseWriter.WriteHeader(code) }
func (w *koboWriter) Write(p []byte) (int, error) {
	n, e := w.ResponseWriter.Write(p)
	w.sent += int64(n)
	return n, e
}

func (a *App) koboDownload(ctx context.Context, w http.ResponseWriter, r *http.Request, u user, key string, row M, asset libraryAsset) error {
	select {
	case a.fileSlots <- struct{}{}:
		defer func() { <-a.fileSlots }()
	default:
		return slowDown
	}
	size := number(row["size"])
	file, clear, err := a.openAsset(ctx, &asset, min(size, maxBytes(), 128<<20))
	if err != nil {
		return err
	}
	defer clear()
	if asset.ext != "epub" {
		return missing
	}
	hash, err := koboFileHash(file)
	if err != nil || hash != str(row, "file_hash") {
		return missing
	}
	// Access, selection or pairing may have changed during a slow upstream read.
	current, err := a.koboUser(ctx, key)
	if err != nil || current.ID != u.ID {
		return missing
	}
	if _, _, err = a.koboSource(ctx, current, row); err != nil {
		return err
	}
	var selected bool
	if err = a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM kobo_items WHERE user_id=? AND id=?)", u.ID, row["id"]).Scan(&selected); err != nil || !selected {
		return missing
	}
	out := &koboWriter{ResponseWriter: w}
	w.Header().Set("Content-Type", "application/epub+zip")
	http.ServeContent(out, r, str(row, "id")+".epub", time.UnixMilli(number(row["created"])), file)
	if r.Method == "GET" && (out.code == 200 || out.code == 206) && out.sent == size && ctx.Err() == nil {
		_ = a.exec(ctx, `UPDATE kobo_items SET sent=?,file_ref=? WHERE id=? AND user_id=? AND user_id IN (SELECT user_id FROM kobo_devices WHERE token_hash=?)`, now(), asset.ref, row["id"], u.ID, key)
	}
	return nil
}
