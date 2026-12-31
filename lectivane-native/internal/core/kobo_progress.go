package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// These coordinates are shared only for the selected copy. They never contain
// the user's notes, bookmarks, account details or a download URL.
type epubLocator struct {
	Percent float64  `json:"percent"`
	Source  string   `json:"source,omitempty"`
	Chapter *float64 `json:"chapter,omitempty"`
	Span    string   `json:"span,omitempty"`
}

var spanID = regexp.MustCompile(`^kobo\.[0-9]{1,9}\.[0-9]{1,9}$`)

func (p *epubLocator) normalize() {
	// An OPF-relative resource name is inert. Never dereference a device path.
	source, err := url.PathUnescape(p.Source)
	if err != nil || len(p.Source) > 512 || source == "" || strings.HasPrefix(source, "/") ||
		strings.ContainsAny(source, ":\\?#\x00\r\n") || strings.Contains("/"+source+"/", "/../") {
		p.Source, p.Span, p.Chapter = "", "", nil
	}
	if !spanID.MatchString(p.Span) {
		p.Span = ""
	}
	if p.Chapter != nil && (*p.Chapter < 0 || *p.Chapter > 100) {
		p.Chapter = nil
	}
}

func (a *App) canSyncReading(uid int64) bool {
	return obj(a.policy(uid)["rules"])["shelf"] != false
}

// Keep the decimal position for the reader, and reserve 0 and 100 on
// the shelf for the beginning and the end of the book.
func (p epubLocator) displayPercent() int {
	if p.Percent > 0 && p.Percent < 100 {
		return max(1, min(99, int(math.Round(p.Percent))))
	}
	return int(p.Percent)
}

func (a *App) koboProgressEnabled(ctx context.Context, uid int64) (bool, error) {
	var enabled bool
	err := a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM kobo_devices WHERE user_id=? AND progress_enabled=1)", uid).Scan(&enabled)
	return enabled && a.canSyncReading(uid), err
}

// Before migration 052 only local selections can be matched safely without a
// new download: koboSource verifies their checksum against the selection.
func koboCanLocate(row M, ref string) bool {
	return ref != "" && (str(row, "file_ref") == ref || str(row, "file_ref") == "" && str(row, "origin") == "local")
}

type koboPosition struct {
	percent int
	changed int64
	viaKobo bool
	locator epubLocator
}

func (a *App) koboPlace(ctx context.Context, uid int64, row M, ref string) (koboPosition, error) {
	var p koboPosition
	var loc string
	err := a.db.QueryRowContext(ctx, `SELECT progress,place_changed,via_kobo,locator FROM reading_positions
 WHERE user_id=? AND origin=? AND book_id=? AND ref=?`, uid, row["origin"], row["book_id"], ref).Scan(&p.percent, &p.changed, &p.viaKobo, &loc)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	p.locator.Percent = float64(p.percent)
	if loc != "" {
		err = json.Unmarshal([]byte(loc), &p.locator)
	}
	return p, err
}

func koboClock(ms int64) string {
	return time.UnixMilli(ms).UTC().Format(time.RFC3339Nano)
}

func (p koboPosition) state(row M) (M, string) {
	when := max(p.changed, number(row["cleared_at"]))
	version := ""
	if when > 0 {
		version = strconv.FormatInt(when, 36)
	} else {
		when = number(row["created"])
	}
	timestamp := koboClock(when)
	status, starts := "Reading", 1
	switch p.locator.Percent {
	case 0:
		status, starts = "ReadyToRead", 0
	case 100:
		status = "Finished"
	}
	mark := M{"LastModified": timestamp, "ProgressPercent": p.locator.Percent}
	if p.locator.Chapter != nil {
		mark["ContentSourceProgressPercent"] = *p.locator.Chapter
	}
	if p.locator.Span != "" && p.locator.Source != "" {
		mark["Location"] = M{"Type": "KoboSpan", "Source": p.locator.Source, "Value": p.locator.Span}
	}
	return M{"EntitlementId": row["id"], "Created": koboTimestamp(row["created"]), "LastModified": timestamp, "PriorityTimestamp": timestamp,
		"StatusInfo": M{"Status": status, "LastModified": timestamp, "TimesStartedReading": starts},
		"Statistics": M{"LastModified": timestamp}, "CurrentBookmark": mark}, version
}

type koboReadingUpdate struct {
	EntitlementId   string
	LastModified    string
	CurrentBookmark struct {
		LastModified                 string
		ProgressPercent              *float64
		ContentSourceProgressPercent *float64
		Location                     struct{ Type, Source, Value string }
	}
	StatusInfo struct{ Status, LastModified string }
}

func (in koboReadingUpdate) position() (epubLocator, int64, error) {
	mark, status := in.CurrentBookmark, in.StatusInfo
	var loc epubLocator
	if mark.ProgressPercent != nil {
		loc.Percent = *mark.ProgressPercent
		if loc.Percent < 0 || loc.Percent > 100 {
			return loc, 0, invalid
		}
	}
	if mark.Location.Type == "KoboSpan" {
		loc.Source, loc.Span, loc.Chapter = mark.Location.Source, mark.Location.Value, mark.ContentSourceProgressPercent
		loc.normalize()
	}
	stamp := mark.LastModified
	switch status.Status {
	case "ReadyToRead", "Finished":
		// A stale status can accompany a newer bookmark, and vice versa.
		st, se := time.Parse(time.RFC3339Nano, status.LastModified)
		mt, me := time.Parse(time.RFC3339Nano, stamp)
		if mark.ProgressPercent == nil || me != nil || se == nil && !st.Before(mt) || status.LastModified == "" && status.Status == "Finished" {
			loc = epubLocator{}
			if status.Status == "Finished" {
				loc.Percent = 100
			}
			stamp = first(status.LastModified, stamp)
		}
	case "Reading", "":
		if mark.ProgressPercent == nil {
			return loc, 0, invalid
		}
	default:
		return loc, 0, invalid
	}
	t, err := time.Parse(time.RFC3339Nano, first(stamp, in.LastModified, status.LastModified))
	if err != nil || t.UnixMilli() <= 0 || t.After(time.Now().Add(2*time.Minute)) {
		return loc, 0, invalid
	}
	return loc, min(now(), t.UnixMilli()), nil
}

// Reading state is scoped to the paired account, selection AND exact file.
// A batch is validated in full before any write. Only shelf progress is writable.
func (a *App) koboState(ctx context.Context, w http.ResponseWriter, r *http.Request, u user, key, ids string) error {
	if r.Method != "GET" && r.Method != "PUT" || len(ids) > 37*koboCapacity {
		return missing
	}
	enabled, err := a.koboProgressEnabled(ctx, u.ID)
	if err != nil {
		return err
	}
	if !enabled {
		return missing
	}
	var raw []byte
	if r.Method == "PUT" {
		raw, err = readLimited(r.Body, 64<<10)
		if err != nil {
			return invalid
		}
		// Recheck account and access after receiving a possibly slow request.
		current, e := a.koboUser(ctx, key)
		if e != nil || current.ID != u.ID {
			return missing
		}
		u = current
	}
	type target struct {
		row   M
		ref   string
		loc   epubLocator
		stamp int64
	}
	var selection []target
	seen := map[string]bool{}
	for id := range strings.SplitSeq(ids, ",") {
		if len(id) != 36 || uuid.Validate(id) != nil || seen[id] || len(selection) >= koboCapacity {
			return missing
		}
		seen[id] = true
		row, err := a.one(ctx, koboRows+" AND id=?", u.ID, id)
		if err != nil {
			return missing
		}
		asset, _, err := a.koboSource(ctx, u, row)
		if err != nil || !koboCanLocate(row, asset.ref) {
			return missing
		}
		selection = append(selection, target{row: row, ref: asset.ref})
	}
	var response []M
	if r.Method == "PUT" {
		var payload struct{ ReadingStates []koboReadingUpdate }
		if json.Unmarshal(raw, &payload) != nil || len(payload.ReadingStates) != len(selection) {
			return invalid
		}
		for i, update := range payload.ReadingStates {
			t := &selection[i]
			if update.EntitlementId != str(t.row, "id") {
				return invalid
			}
			t.loc, t.stamp, err = update.position()
			if err != nil {
				return err
			}
		}
		if !a.canSyncReading(u.ID) {
			return missing
		}
		err = a.write(ctx, func(tx *sql.Tx) error {
			for _, t := range selection {
				stamp, e := saveKoboPlace(ctx, tx, u.ID, key, t.row, t.ref, t.loc, t.stamp)
				if e != nil {
					return e
				}
				ok := M{"Result": "Success"}
				response = append(response, M{"EntitlementId": t.row["id"], "LastModified": koboClock(stamp), "PriorityTimestamp": koboClock(stamp),
					"CurrentBookmarkResult": ok, "StatusInfoResult": ok, "StatisticsResult": ok})
			}
			return nil
		})
		if err != nil {
			return err
		}
		send(w, 200, M{"RequestResult": "Success", "UpdateResults": response})
		return nil
	}
	for _, t := range selection {
		p, err := a.koboPlace(ctx, u.ID, t.row, t.ref)
		if err != nil {
			return err
		}
		state, _ := p.state(t.row)
		response = append(response, state)
	}
	send(w, 200, response)
	return nil
}

func saveKoboPlace(ctx context.Context, tx *sql.Tx, uid int64, key string, row M, ref string, loc epubLocator, stamp int64) (int64, error) {
	var changed, cleared, revision int64
	var percent int
	var prev string
	err := tx.QueryRowContext(ctx, `SELECT i.cleared_at,coalesce(p.place_changed,0),coalesce(p.revision,0),coalesce(p.progress,0),coalesce(p.locator,'')
 FROM kobo_items i JOIN kobo_devices d ON d.user_id=i.user_id JOIN users u ON u.id=d.user_id
 LEFT JOIN reading_positions p ON p.user_id=i.user_id AND p.origin=i.origin AND p.book_id=i.book_id AND p.ref=?
 WHERE i.user_id=? AND i.id=? AND d.token_hash=? AND d.progress_enabled=1 AND u.enabled=1 AND (i.file_ref=? OR (i.origin='local' AND i.file_ref=''))`, ref, uid, row["id"], key, ref).Scan(&cleared, &changed, &revision, &percent, &prev)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, missing
	}
	if err != nil {
		return 0, err
	}
	previous := epubLocator{Percent: float64(percent)}
	if prev != "" {
		if err = json.Unmarshal([]byte(prev), &previous); err != nil {
			return 0, err
		}
	}
	// A retry or an echo of our own update must not erase a precise web
	// position, invalidate an open tab, or resurrect a removed reading.
	if stamp <= cleared || stamp < changed || stamp == changed && loc.Percent <= previous.Percent ||
		loc.Percent == previous.Percent && (loc.Span == "" || encoded(previous) == encoded(loc)) {
		if changed == 0 && cleared == 0 {
			return number(row["created"]), nil
		}
		return max(cleared, changed), nil
	}
	percent = loc.displayPercent()
	revision = max(revision+1, time.Now().UnixMicro())
	_, err = tx.ExecContext(ctx, `INSERT INTO reading_positions(user_id,origin,book_id,ref,revision,progress,position,place_changed,via_kobo,locator)
 VALUES(?,?,?,?,?,?,'{"loc":0,"marks":[],"quotes":[]}',?,1,?)
 ON CONFLICT(user_id,origin,book_id,ref) DO UPDATE SET revision=excluded.revision,progress=excluded.progress,
 place_changed=excluded.place_changed,via_kobo=1,locator=excluded.locator`, uid, row["origin"], row["book_id"], ref, revision, percent, stamp, encoded(loc))
	return stamp, err
}
