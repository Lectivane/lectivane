package core

import (
	"context"
	"maps"
	"net/http"
	"sync"
	"time"
)

// This cache is only consulted after checking the current library membership
// and connection. A new endpoint or credential gets a separate cache key.
type libraryCovers struct {
	mu         sync.Mutex
	locks      keyedLocks
	generation uint64
	slots      chan struct{}
	images     map[string]cachedCover
	failures   map[string]coverFailures
	size       int
}
type cachedCover struct {
	data                   []byte
	at                     time.Time
	origin, etag, modified string
}
type coverFailures struct {
	count int
	until time.Time
}

func newLibraryCovers() *libraryCovers {
	return &libraryCovers{locks: newKeyedLocks(), slots: make(chan struct{}, 3), images: make(map[string]cachedCover), failures: make(map[string]coverFailures)}
}

func (c *libraryCovers) lookup(origin, key string) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if img, ok := c.images[key]; ok && now.Sub(img.at) < 48*time.Hour {
		return img.data, nil
	}
	if now.Before(c.failures[origin].until) {
		return nil, fail{503, "La bibliothèque refuse les jaquettes. Réessayez dans 30 secondes."}
	}
	return nil, nil
}

// Revalidate on the next view, never walk the remote catalogue for images.
func (c *libraryCovers) synced(origin string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation++
	delete(c.failures, origin)
	for key, img := range c.images {
		if img.origin == origin {
			img.at = time.Time{}
			c.images[key] = img
		}
	}
}

func (c *libraryCovers) record(origin, key string, image cachedCover, generation uint64, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if generation != c.generation {
		return
	}
	if err != nil {
		if msg := safeError(err); among(msg, "HTTP 401", "HTTP 403", "HTTP 429") {
			f := c.failures[origin]
			f.count++
			if f.count >= 3 || msg == "HTTP 429" {
				f.until = time.Now().Add(30 * time.Second)
			}
			c.failures[origin] = f
		}
		return
	}
	delete(c.failures, origin)
	c.size += len(image.data) - len(c.images[key].data)
	c.images[key] = image
	for c.size > 24<<20 || len(c.images) > 512 {
		var oldest string
		for k, img := range c.images {
			if oldest == "" || img.at.Before(c.images[oldest].at) {
				oldest = k
			}
		}
		c.size -= len(c.images[oldest].data)
		delete(c.images, oldest)
	}
}

func (c *libraryCovers) get(ctx context.Context, client *http.Client, origin, uri string, auth headers) ([]byte, error) {
	return c.load(ctx, client, origin, uri, digest(encoded(auth)), func() (headers, error) { return auth, nil })
}
func (c *libraryCovers) load(ctx context.Context, client *http.Client, origin, uri, identity string, credentials func() (headers, error)) ([]byte, error) {
	key := digest(encoded([]any{origin, uri, identity}))
	unlock, err := c.locks.lock(ctx, key)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if data, err := c.lookup(origin, key); data != nil || err != nil {
		return data, err
	}
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if data, err := c.lookup(origin, key); data != nil || err != nil {
		return data, err
	}
	deadline, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	c.mu.Lock()
	old, generation := c.images[key], c.generation
	c.mu.Unlock()
	auth, err := credentials()
	if err != nil {
		return nil, err
	}
	h := headers{}
	maps.Copy(h, auth)
	if old.etag != "" {
		h["If-None-Match"] = old.etag
	}
	if old.modified != "" {
		h["If-Modified-Since"] = old.modified
	}
	res, err := requestStatus(deadline, client, "GET", uri, h, nil, old.etag != "" || old.modified != "")
	if err != nil {
		c.record(origin, key, cachedCover{}, generation, err)
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotModified {
		old.at = time.Now()
		c.record(origin, key, old, generation, nil)
		return old.data, nil
	}
	data, err := readLimited(res.Body, 4000000)
	if err != nil {
		return nil, err
	}
	if !among(http.DetectContentType(data), "image/jpeg", "image/png", "image/webp", "image/gif") {
		return nil, missing
	}
	c.record(origin, key, cachedCover{data: data, at: time.Now(), origin: origin, etag: res.Header.Get("ETag"), modified: res.Header.Get("Last-Modified")}, generation, nil)
	return data, nil
}
