package favicon

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/emvi/logbuch"
	"github.com/pirsch-analytics/faser/pkg/server"
)

const (
	lookupTimeout       = 10 * time.Second
	cacheControl        = "public, max-age=604800"
	cacheControlDefault = "public, max-age=3600"
)

// ServeFavicon looks up a favicon and serves the file in the desired dimensions if possible or the default icon otherwise.
func ServeFavicon(w http.ResponseWriter, r *http.Request) {
	hostname := getHostname(r.URL.Query().Get("url"))
	sizeParam := strings.TrimSpace(r.URL.Query().Get("size"))
	fallback := strings.TrimSpace(r.URL.Query().Get("fallback"))
	setSecurityHeaders(w)

	if hostname == "" {
		serveDefaultFavicon(w, r, fallback)
		return
	}

	var size int

	if sizeParam != "" {
		size, _ = strconv.Atoi(sizeParam)
		size = max(size, 0)
	}

	// don't cancel the lookup if the client disconnects, as the result is cached for other requests
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), lookupTimeout)
	defer cancel()
	filename := faviconCache.find(ctx, hostname, size)

	if filename == "" {
		serveDefaultFavicon(w, r, fallback)
		return
	}

	w.Header().Set("Cache-Control", cacheControl)
	http.ServeFile(w, r, filepath.Join(server.Config().Cache.Dir, hostname, filename))
}

func setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("Permissions-Policy", "interest-cohort=()")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	// icons (especially SVGs) are untrusted content and must not execute scripts when opened directly
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
}

func serveDefaultFavicon(w http.ResponseWriter, r *http.Request, fallback string) {
	dir := server.Config().Cache.DefaultFaviconDir
	path := filepath.Join(dir, server.Config().Cache.DefaultFavicon)

	if fallback != "" {
		fallbackPath := filepath.Join(dir, filepath.Base(fallback))

		if fi, err := os.Stat(fallbackPath); err == nil && fi.Mode().IsRegular() && filepath.Dir(fallbackPath) == filepath.Clean(dir) {
			path = fallbackPath
		}
	}

	logbuch.Debug("Serving fallback icon", logbuch.Fields{"path": path})
	w.Header().Set("Cache-Control", cacheControlDefault)
	http.ServeFile(w, r, path)
}
