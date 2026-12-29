package core

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
)

// All maps below are read-only after construction. In particular we never
// cache requestCopies: it is filtered by the current reader's permissions.
type volumeProjection struct {
	list   map[string]*shelfSeries
	groups []volumeGroup
}

// Keep just the last shared generation per store, independently of the
// inventory byte cache. A concurrent cold start elects one builder.
type volumeCache struct {
	mu       sync.Mutex
	key      string
	current  *volumeProjection
	building chan struct{}
}

func (c *volumeCache) load(ctx context.Context, key string, build func() (*volumeProjection, error)) (*volumeProjection, error) {
	for {
		c.mu.Lock()
		if c.current != nil && c.key == key {
			result := c.current
			c.mu.Unlock()
			return result, nil
		}
		wait := c.building
		if wait == nil {
			c.building = make(chan struct{})
			c.mu.Unlock()
			break
		}
		c.mu.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	defer func() {
		c.mu.Lock()
		close(c.building)
		c.building = nil
		c.mu.Unlock()
	}()
	projection, err := build()
	if err == nil {
		c.mu.Lock()
		c.current, c.key = projection, key
		c.mu.Unlock()
	}
	return projection, err
}

// A favourite duplicates evidence already considered by assignVolumes only
// when we have the original edition in the shared library. A correction can
// change that evidence. Err on the side of individual resolution in that case.
// Check the counters in this read transaction, since the inventory may have
// been read just before a concurrent import.
func (a *App) projectVolumes(ctx context.Context, tx *sql.Tx, uid int64, version, inputs string, manual map[string]M) (*volumeProjection, error) {
	var shared, own int64
	var personal bool
	err := tx.QueryRowContext(ctx, `SELECT
 coalesce(sum(CASE WHEN origin NOT LIKE 'personal:%' THEN revision ELSE 0 END),0),
 coalesce(sum(CASE WHEN origin=?1 THEN revision ELSE 0 END),0),
 EXISTS(SELECT 1 FROM library WHERE origin=?1) OR EXISTS(
  SELECT 1 FROM favorites f WHERE user_id=?2 AND (
   NOT EXISTS(SELECT 1 FROM library l WHERE l.book_id=f.book_id AND l.origin NOT LIKE 'personal:%')
   OR EXISTS(SELECT 1 FROM library_editions d WHERE d.book_id=f.book_id AND d.origin NOT LIKE 'personal:%')))
 FROM library_versions`, "personal:"+text(uid), uid).Scan(&shared, &own, &personal)
	if err != nil {
		return nil, err
	}
	build := func(common bool) (*volumeProjection, error) {
		list, err := resolveShelfScope(ctx, tx, uid, "", common)
		if err != nil {
			return nil, err
		}
		return &volumeProjection{list, volumeGroups(list, manual)}, nil
	}
	if personal || version != "" && version != digest(fmt.Sprintf("%s:%d:%d:%d", a.instance, uid, shared, own)) {
		return build(false)
	}
	key := digest(text(shared) + "|" + inputs + "|" + encoded(manual))
	a.volumes.mu.Lock()
	recent, hit := a.volumes.current, a.volumes.key == key
	a.volumes.mu.Unlock()
	if hit && recent != nil {
		return recent, nil
	}
	// Bound retention even for very large libraries. Do not retain decoded
	// descriptions, artwork references and metadata beyond this input budget.
	var oversized bool
	err = tx.QueryRowContext(ctx, `WITH records AS (
  SELECT book_id FROM library WHERE origin NOT LIKE 'personal:%'
  UNION ALL SELECT book_id FROM requests WHERE status IN ('pending','waiting','queued','running','failed')
  UNION ALL SELECT book_id FROM series_links
 ) SELECT count(*)>8000 OR coalesce(sum(length(CAST(b.data AS BLOB))),0)
 +coalesce((SELECT sum(length(CAST(data AS BLOB))) FROM series_metadata),0)
 +coalesce((SELECT sum(length(CAST(data AS BLOB))) FROM library_editions WHERE origin NOT LIKE 'personal:%'),0)>8388608
 FROM records r JOIN books b ON b.id=r.book_id`).Scan(&oversized)
	if err != nil {
		return nil, err
	}
	if oversized || len(inputs) > 2<<20 {
		return build(false)
	}
	return a.volumes.load(ctx, key, func() (*volumeProjection, error) { return build(true) })
}
