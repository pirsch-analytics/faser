package favicon

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/emvi/logbuch"
	"github.com/pirsch-analytics/faser/pkg/server"
)

// failedMaxAge is the time a failed lookup is cached before trying again.
const failedMaxAge = time.Hour

type cacheEntry struct {
	filename string
	created  time.Time
}

type cache struct {
	favicons map[string]map[int]cacheEntry
	maxSize  int
	maxAge   time.Duration
	m        sync.RWMutex
	hostLock sync.Map // hostname -> *sync.Mutex, prevents concurrent downloads of the same favicon
}

func newCache(maxSize int, maxAge time.Duration) *cache {
	c := &cache{
		favicons: make(map[string]map[int]cacheEntry),
		maxSize:  maxSize,
		maxAge:   maxAge,
	}
	c.clear()
	return c
}

func (c *cache) find(ctx context.Context, hostname string, size int) string {
	if c.size() > c.maxSize {
		c.clear()
	}

	filename, found := c.get(hostname, size)

	if found {
		return filename
	}

	lock, _ := c.hostLock.LoadOrStore(hostname, new(sync.Mutex))
	lock.(*sync.Mutex).Lock()
	defer lock.(*sync.Mutex).Unlock()

	// another request might have downloaded the favicon in the meantime
	if filename, found = c.get(hostname, size); found {
		return filename
	}

	filename = downloadFavicon(ctx, hostname)

	if filename != "" && size != 0 && scalableType(filepath.Ext(filename)) {
		if scaled := scale(ctx, hostname, filename, size); scaled != "" {
			filename = scaled
		}
	}

	c.set(hostname, size, filename)
	return filename
}

// needs to return if the entry was found, because it might be empty (file couldn't be downloaded)
func (c *cache) get(hostname string, size int) (string, bool) {
	c.m.RLock()
	defer c.m.RUnlock()
	sizes, found := c.favicons[hostname]

	if !found {
		return "", false
	}

	favicon, found := sizes[size]

	if !found {
		return "", false
	}

	maxAge := c.maxAge

	if favicon.filename == "" {
		maxAge = min(maxAge, failedMaxAge)
	}

	if favicon.created.Before(time.Now().Add(-maxAge)) {
		return "", false
	}

	return favicon.filename, true
}

func (c *cache) set(hostname string, size int, filename string) {
	c.m.Lock()
	defer c.m.Unlock()
	favicon, found := c.favicons[hostname]

	if !found {
		c.favicons[hostname] = map[int]cacheEntry{size: {filename, time.Now()}}
	} else {
		favicon[size] = cacheEntry{filename, time.Now()}
	}
}

func (c *cache) size() int {
	c.m.RLock()
	defer c.m.RUnlock()
	return len(c.favicons)
}

func (c *cache) clear() {
	c.m.Lock()
	defer c.m.Unlock()
	c.favicons = make(map[string]map[int]cacheEntry)
	c.hostLock.Clear()

	if err := os.RemoveAll(server.Config().Cache.Dir); err != nil {
		logbuch.Error("Error deleting cache directory", logbuch.Fields{"err": err})
	}

	if err := os.MkdirAll(server.Config().Cache.Dir, cacheDirPerm); err != nil {
		logbuch.Fatal("Error creating cache directory", logbuch.Fields{"err": err})
	}
}
